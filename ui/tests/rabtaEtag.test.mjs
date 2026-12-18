import { test } from 'node:test'
import assert from 'node:assert/strict'
import { queryEvents } from '../src/lib/rabta.js'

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
