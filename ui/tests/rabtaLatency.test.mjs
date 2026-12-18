import { test } from 'node:test'
import assert from 'node:assert/strict'
import { queryEvents } from '../src/lib/rabta.js'

function jsonResponse(value, status = 200) {
  return {
    ok: status >= 200 && status < 300,
    status,
    statusText: status === 200 ? 'OK' : 'Error',
    headers: new Headers(),
    json: async () => value,
    text: async () => JSON.stringify(value),
  }
}

test('queryEvents reports latency for each successful relay request', async () => {
  const originalFetch = globalThis.fetch
  const samples = []
  globalThis.fetch = async () => jsonResponse({ events: [], next_cursor: null })
  try {
    const events = await queryEvents(
      ['https://relay.test'],
      { collection: 'yantr/state' },
      { onLatency: (ms) => samples.push(ms) },
    )
    assert.deepEqual(events, [])
    assert.equal(samples.length, 1)
    assert.ok(samples[0] >= 0)
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('queryEvents reports latency and relay URL per successful request', async () => {
  const originalFetch = globalThis.fetch
  const samples = []
  globalThis.fetch = async () => jsonResponse({ events: [], next_cursor: null })
  try {
    const events = await queryEvents(
      ['https://a.test', 'https://b.test'],
      { collection: 'yantr/state' },
      { onLatency: (ms, relay) => samples.push({ ms, relay }) },
    )
    assert.deepEqual(events, [])
    assert.equal(samples.length, 2)
    assert.deepEqual(
      samples.map((s) => s.relay).sort(),
      ['https://a.test', 'https://b.test'],
    )
    assert.ok(samples.every((s) => s.ms >= 0))
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('queryEvents does not report latency for failed requests or break on callback errors', async () => {
  const originalFetch = globalThis.fetch
  const samples = []
  globalThis.fetch = async () => jsonResponse({ error: 'bad' }, 400)
  try {
    await assert.rejects(
      () =>
        queryEvents(
          ['https://relay.test'],
          { collection: 'yantr/state' },
          { onLatency: (ms) => samples.push(ms) },
        ),
      /HTTP 400/,
    )
    assert.deepEqual(samples, [])

    globalThis.fetch = async () => jsonResponse({ events: [], next_cursor: null })
    const events = await queryEvents(
      ['https://relay.test'],
      { collection: 'yantr/state' },
      {
        onLatency: () => {
          throw new Error('telemetry failed')
        },
      },
    )
    assert.deepEqual(events, [])
  } finally {
    globalThis.fetch = originalFetch
  }
})
