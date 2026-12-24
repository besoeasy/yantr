import test from 'node:test'
import assert from 'node:assert/strict'
import { createRelayClient, deterministicRelayOrder } from '../src/lib/relayClient.js'
import { MAX_EVENT_BYTES } from '../src/lib/rabta.js'

function jsonResponse(value, { status = 200, headers = {} } = {}) {
  return new Response(JSON.stringify(value), {
    status,
    headers: { 'content-type': 'application/json', ...headers },
  })
}

test('relay client uses stable query URL and If-None-Match', async () => {
  const relays = ['https://a.relay', 'https://b.relay']
  const key = '11'.repeat(32)
  const active = deterministicRelayOrder(key, relays)[0]
  const calls = []
  const originalFetch = globalThis.fetch
  globalThis.fetch = async (url, options = {}) => {
    calls.push({ url, headers: options.headers || {} })
    if (options.headers?.['if-none-match'] === '"etag-1"') {
      return new Response(null, { status: 304, headers: { etag: '"etag-1"' } })
    }
    return jsonResponse(
      { events: [{ id: 'evt-1' }], next_cursor: null },
      { headers: { etag: '"etag-1"' } },
    )
  }
  try {
    const client = createRelayClient({
      getRelays: () => relays.join(','),
      getKey: () => key,
    })
    const etags = new Map()
    const first = await client.queryEvents(
      {
        collection: 'yantr/state-tip',
        labels: ['v2', `admin:${key}`],
        limit: 100,
      },
      { etagCache: etags },
    )
    assert.equal(first.events.length, 1)
    assert.ok(calls[0].url.startsWith(active))
    assert.ok(calls[0].url.includes('collection=yantr%2Fstate-tip'))
    assert.equal(calls[0].headers['if-none-match'], undefined)
    const second = await client.queryEvents(
      {
        collection: 'yantr/state-tip',
        labels: ['v2', `admin:${key}`],
        limit: 100,
      },
      { etagCache: etags },
    )
    assert.equal(second.notModified, true)
    assert.equal(calls[1].url, calls[0].url)
    assert.equal(calls[1].headers['if-none-match'], '"etag-1"')
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('relay client fails over after consecutive failures and probes health', async () => {
  const relays = ['https://a.relay', 'https://b.relay']
  const key = '22'.repeat(32)
  const order = deterministicRelayOrder(key, relays)
  const originalFetch = globalThis.fetch
  const attempts = new Map()
  globalThis.fetch = async (url) => {
    const host = new URL(url).origin
    attempts.set(host, (attempts.get(host) || 0) + 1)
    if (url.endsWith('/api/v1/health')) return jsonResponse({ status: 'ok' })
    if (host === order[0]) throw new TypeError('Failed to fetch')
    return jsonResponse({ events: [], next_cursor: null })
  }
  try {
    const client = createRelayClient({
      getRelays: () => relays.join(','),
      getKey: () => key,
    })
    let error = null
    for (let i = 0; i < 3; i++) {
      try {
        await client.queryEvents({ collection: 'yantr/state-tip', limit: 100 })
      } catch (err) {
        error = err
      }
    }
    assert.ok(error, 'first two failures propagate before breaker opens')
    const ok = await client.queryEvents({ collection: 'yantr/state-tip', limit: 100 })
    assert.equal(ok.events.length, 0)
    assert.equal(client.activeRelay(), order[1])
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('relay client rejects oversized events before hitting a relay', async () => {
  const originalFetch = globalThis.fetch
  let calls = 0
  globalThis.fetch = async () => {
    calls++
    return jsonResponse({ id: 'big' }, { status: 201 })
  }
  try {
    const client = createRelayClient({
      getRelays: () => ['https://relay.test'],
      getKey: () => '11'.repeat(32),
    })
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
