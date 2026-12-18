import { test } from 'node:test'
import assert from 'node:assert/strict'
import { queryAllEvents, queryEvents, stateQueryFilter } from '../src/lib/rabta.js'

function response({ status = 200, etag = '', value = { events: [], next_cursor: null } } = {}) {
  return {
    ok: status >= 200 && status < 300,
    status,
    statusText: status === 200 ? 'OK' : 'Not Modified',
    headers: new Headers(etag ? { etag } : {}),
    json: async () => value,
    text: async () => JSON.stringify(value),
  }
}

test('queryEvents caches ETags and sends If-None-Match on later polls', async () => {
  const originalFetch = globalThis.fetch
  const calls = []
  let count = 0
  globalThis.fetch = async (url, options = {}) => {
    calls.push({ url, headers: { ...(options.headers || {}) } })
    count++
    if (count === 1) {
      return response({
        etag: '"abc"',
        value: { events: [{ id: 'evt-1' }], next_cursor: null },
      })
    }
    return response({ status: 304, etag: '"abc"' })
  }
  try {
    const cache = new Map()
    const filter = { collection: 'yantr/state', labels: ['v1'] }
    const first = await queryEvents(['https://relay.test'], filter, { etagCache: cache })
    assert.equal(first.length, 1)
    assert.equal(calls[0].headers['if-none-match'], undefined)
    assert.equal(cache.size, 1)

    const second = await queryEvents(['https://relay.test'], filter, { etagCache: cache })
    assert.deepEqual(second, [])
    assert.equal(calls[1].headers['if-none-match'], '"abc"')
    assert.equal(cache.size, 1)
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('queryEvents replaces the cached ETag when a new response arrives', async () => {
  const originalFetch = globalThis.fetch
  const calls = []
  let etag = '"one"'
  globalThis.fetch = async (url, options = {}) => {
    calls.push({ ...(options.headers || {}) })
    return response({ etag, value: { events: [], next_cursor: null } })
  }
  try {
    const cache = new Map()
    const filter = { collection: 'yantr/state' }
    await queryEvents(['https://relay.test'], filter, { etagCache: cache })
    etag = '"two"'
    await queryEvents(['https://relay.test'], filter, { etagCache: cache })
    assert.equal(calls[0]['if-none-match'], undefined)
    assert.equal(calls[1]['if-none-match'], '"one"')
    assert.equal([...cache.values()][0], '"two"')
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('queryAllEvents caches ETags and short-circuits on 304', async () => {
  const originalFetch = globalThis.fetch
  const calls = []
  let count = 0
  globalThis.fetch = async (url, options = {}) => {
    calls.push({ url, headers: { ...(options.headers || {}) } })
    count++
    if (count === 1) {
      return response({
        etag: '"hist-1"',
        value: { events: [{ id: 's-1' }], next_cursor: null },
      })
    }
    return response({ status: 304, etag: '"hist-1"' })
  }
  try {
    const cache = new Map()
    const filter = { collection: 'yantr/state', since: 100 }
    const first = await queryAllEvents(['https://relay.test'], filter, { etagCache: cache })
    assert.equal(first.length, 1)
    assert.equal(calls[0].headers['if-none-match'], undefined)

    const second = await queryAllEvents(['https://relay.test'], filter, { etagCache: cache })
    assert.deepEqual(second, [])
    assert.equal(calls[1].headers['if-none-match'], '"hist-1"')
  } finally {
    globalThis.fetch = originalFetch
  }
})

test('stateQueryFilter buckets cold-boot windows and uses overlap cursor once synced', () => {
  const admin = 'a'.repeat(64)
  const nowSec = 1_700_000_047 // 47s past a minute boundary

  const step0 = stateQueryFilter(admin, { nowSec, coldStep: 0 })
  assert.equal(step0.collection, 'yantr/state')
  assert.deepEqual(step0.labels, ['v1', `admin:${admin}`])
  assert.equal(step0.limit, 50)
  assert.equal(step0.since % 60, 0)
  assert.equal(step0.since, Math.floor((nowSec - 600) / 60) * 60)

  const step1 = stateQueryFilter(admin, { nowSec, coldStep: 1 })
  assert.equal(step1.limit, 50)
  assert.equal(step1.since, Math.floor((nowSec - 1800) / 60) * 60)

  const step2 = stateQueryFilter(admin, { nowSec, coldStep: 2 })
  assert.equal(step2.limit, 10)
  assert.equal(step2.since, undefined)

  const synced = stateQueryFilter(admin, { lastCreatedAt: 1_700_000_000, overlapSec: 120, nowSec })
  assert.equal(synced.limit, 50)
  assert.equal(synced.since, 1_700_000_000 - 120)
})
