import test from 'node:test'
import assert from 'node:assert/strict'
import { createRelayClient } from '../src/lib/relayClient.js'
import { MAX_EVENT_BYTES } from '../src/lib/rabta.js'
import { createRelayTracker, relayScore } from '../src/lib/relayScoring.js'

function jsonResponse(value, { status = 200, headers = {} } = {}) {
  return new Response(JSON.stringify(value), {
    status,
    headers: { 'content-type': 'application/json', ...headers },
  })
}

test('queryEvents reads every relay, dedupes events and caches ETags per relay', async () => {
  const relays = ['https://a.relay', 'https://b.relay']
  const calls = []
  const originalFetch = globalThis.fetch
  globalThis.fetch = async (url, options = {}) => {
    const parsed = new URL(url)
    const host = parsed.origin
    calls.push({ url, host, headers: options.headers || {} })
    const etag = host === 'https://a.relay' ? '"a-etag"' : '"b-etag"'
    if (options.headers?.['if-none-match'] === etag) {
      return new Response(null, { status: 304, headers: { etag } })
    }
    const events =
      host === 'https://a.relay'
        ? [{ id: 'shared' }, { id: 'a-only' }]
        : [{ id: 'shared' }, { id: 'b-only' }]
    return jsonResponse({ events, next_cursor: null }, { headers: { etag } })
  }
  try {
    const client = createRelayClient({ getRelays: () => relays.join(',') })
    const etags = new Map()
    const first = await client.queryEvents(
      { collection: 'yantr/state-tip', limit: 100 },
      { etagCache: etags },
    )
    assert.deepEqual(
      first.events.map((ev) => ev.id),
      ['shared', 'a-only', 'b-only'],
    )
    assert.equal(first.events[0].sourceRelay, 'https://a.relay')
    assert.equal(first.events[2].sourceRelay, 'https://b.relay')
    assert.equal(calls.length, 2)
    assert.ok(calls.some((c) => c.host === 'https://a.relay'))
    assert.ok(calls.some((c) => c.host === 'https://b.relay'))
    const second = await client.queryEvents(
      { collection: 'yantr/state-tip', limit: 100 },
      { etagCache: etags },
    )
    assert.equal(second.notModified, true)
    assert.equal(second.events.length, 0)
    assert.equal(calls.length, 4)
    assert.equal(calls[2].headers['if-none-match'], '"a-etag"')
    assert.equal(calls[3].headers['if-none-match'], '"b-etag"')
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('publishEvent replicates to all relays and the outbox retries failed relays', async () => {
  const relays = ['https://a.relay', 'https://b.relay']
  const originalFetch = globalThis.fetch
  let bHealthy = false
  const posts = new Map()
  globalThis.fetch = async (url, options = {}) => {
    const parsed = new URL(url)
    const host = parsed.origin
    if (parsed.pathname === '/api/v1/health') return jsonResponse({ status: 'ok' })
    assert.equal(options.method, 'POST')
    posts.set(host, (posts.get(host) || 0) + 1)
    if (host === 'https://b.relay' && !bHealthy) throw new TypeError('Failed to fetch')
    return jsonResponse({ id: 'evt' }, { status: 201 })
  }
  try {
    const client = createRelayClient({ getRelays: () => relays.join(',') })
    await client.publishEvent({ id: 'evt', expires_at: Math.floor(Date.now() / 1000) + 600 })
    assert.equal(posts.get('https://a.relay'), 1)
    assert.equal(posts.get('https://b.relay'), 1)
    bHealthy = true
    await client.flushOutbox()
    assert.equal(posts.get('https://a.relay'), 1)
    assert.equal(posts.get('https://b.relay'), 2)
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('outbox delivers retained events to newly added relays without reposting delivered ones', async () => {
  const relays = ['https://a.relay']
  const originalFetch = globalThis.fetch
  const posts = new Map()
  globalThis.fetch = async (url, options = {}) => {
    const host = new URL(url).origin
    if (new URL(url).pathname === '/api/v1/health') return jsonResponse({ status: 'ok' })
    if (options.method === 'POST') posts.set(host, (posts.get(host) || 0) + 1)
    return jsonResponse({ id: 'evt' }, { status: 201 })
  }
  try {
    const client = createRelayClient({ getRelays: () => relays.join(',') })
    await client.publishEvent({ id: 'evt', expires_at: Math.floor(Date.now() / 1000) + 600 })
    relays.push('https://c.relay')
    await client.flushOutbox()
    assert.equal(posts.get('https://a.relay'), 1)
    assert.equal(posts.get('https://c.relay'), 1)
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('relay breaker opens after failures, skips the relay and probes recovery', async () => {
  const relays = ['https://a.relay', 'https://b.relay']
  const originalFetch = globalThis.fetch
  let now = 10_000
  let aHealthy = false
  let aGets = 0
  let healthHits = 0
  globalThis.fetch = async (url) => {
    const parsed = new URL(url)
    const host = parsed.origin
    if (parsed.pathname === '/api/v1/health') {
      healthHits++
      return jsonResponse({ status: 'ok' })
    }
    if (host === 'https://a.relay') {
      aGets++
      if (!aHealthy) throw new TypeError('Failed to fetch')
    }
    return jsonResponse({ events: [], next_cursor: null })
  }
  try {
    const client = createRelayClient({
      getRelays: () => relays.join(','),
      now: () => now,
      random: () => 0.5,
    })
    for (let i = 0; i < 3; i++) {
      await client.queryEvents({ collection: 'yantr/state-tip' })
    }
    assert.equal(aGets, 3)
    await client.queryEvents({ collection: 'yantr/state-tip' })
    assert.equal(aGets, 3, 'open breaker must skip the failed relay')
    now += 60_000
    aHealthy = true
    await client.queryEvents({ collection: 'yantr/state-tip' })
    assert.equal(healthHits, 1, 'half-open relay must be health probed')
    assert.equal(aGets, 4)
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('relay scoring prefers faster healthy relays and penalizes failures', () => {
  const tracker = createRelayTracker({ now: () => 1000, random: () => 0.5 })
  tracker.recordSuccess('https://fast.relay', 'read', 20)
  tracker.recordSuccess('https://slow.relay', 'read', 300)
  assert.equal(tracker.activeRelay(['https://slow.relay', 'https://fast.relay']), 'https://fast.relay')
  tracker.recordFailure('https://fast.relay', 'read', new Error('down'))
  assert.ok(relayScore(tracker.stat('https://fast.relay'), 'read') > 20)
  assert.equal(tracker.isOpen('https://fast.relay', 'read', 1000), false)
  assert.equal(tracker.stat('https://fast.relay').readStreak, 1)
  assert.equal(tracker.stat('https://fast.relay').writeStreak, 0)
})

test('relay client rejects oversized events before hitting a relay', async () => {
  const originalFetch = globalThis.fetch
  let calls = 0
  globalThis.fetch = async () => {
    calls++
    return jsonResponse({ id: 'big' }, { status: 201 })
  }
  try {
    const client = createRelayClient({ getRelays: () => ['https://relay.test'] })
    await assert.rejects(
      () =>
        client.publishEvent({
          id: 'big',
          data: { ciphertext: 'x'.repeat(MAX_EVENT_BYTES) },
        }),
      /limit/,
    )
    assert.equal(calls, 0)
  } finally {
    globalThis.fetch = originalFetch
  }
})


test('publishEvent exposes queued failures so callers can keep waiting for the outbox', async () => {
  const originalFetch = globalThis.fetch
  let healthy = false
  let posts = 0
  globalThis.fetch = async (url, options = {}) => {
    const parsed = new URL(url)
    if (parsed.pathname === '/api/v1/health') return jsonResponse({ status: 'ok' })
    assert.equal(options.method, 'POST')
    posts++
    if (!healthy) throw new TypeError('Failed to fetch')
    return jsonResponse({ id: 'evt' }, { status: 201 })
  }
  try {
    const client = createRelayClient({ getRelays: () => 'https://a.relay' })
    await assert.rejects(
      () => client.publishEvent({ id: 'evt', expires_at: Math.floor(Date.now() / 1000) + 600 }),
      (err) => err?.queued === true,
    )
    assert.equal(posts, 1)
    healthy = true
    await client.flushOutbox()
    assert.equal(posts, 2)
  } finally {
    globalThis.fetch = originalFetch
  }
})
