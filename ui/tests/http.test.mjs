import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  HttpError,
  backoffDelay,
  fetchJson,
  isRetryableStatus,
} from '../src/lib/http.js'

function okJson(value) {
  return {
    ok: true,
    status: 200,
    statusText: 'OK',
    headers: new Headers(),
    json: async () => value,
    text: async () => JSON.stringify(value),
  }
}

function errorResponse(status, body = '', headers = {}) {
  return {
    ok: false,
    status,
    statusText: `Status ${status}`,
    headers: new Headers(headers),
    json: async () => ({ error: body }),
    text: async () => body,
  }
}

test('backoffDelay grows exponentially, respects multiplier, cap and jitter', () => {
  const options = { baseDelayMs: 100, multiplier: 2, maxDelayMs: 350, jitter: 0 }
  assert.deepEqual(
    [0, 1, 2, 3].map((attempt) => backoffDelay(attempt, options)),
    [100, 200, 350, 350],
  )
  assert.equal(
    backoffDelay(1, { baseDelayMs: 100, multiplier: 3, maxDelayMs: 1000, jitter: 0 }),
    300,
  )
  const low = backoffDelay(1, { baseDelayMs: 100, jitter: 0.2, random: () => 0 })
  const mid = backoffDelay(1, { baseDelayMs: 100, jitter: 0.2, random: () => 0.5 })
  const high = backoffDelay(1, { baseDelayMs: 100, jitter: 0.2, random: () => 1 })
  assert.equal(low, 160)
  assert.equal(mid, 200)
  assert.equal(high, 240)
})

test('isRetryableStatus retries transient relay status codes only', () => {
  for (const status of [408, 429, 500, 502, 503, 504]) {
    assert.equal(isRetryableStatus(status), true, `status ${status}`)
  }
  for (const status of [400, 401, 403, 404, 409, 422]) {
    assert.equal(isRetryableStatus(status), false, `status ${status}`)
  }
})

test('fetchJson retries network failures with exponential delays then succeeds', async () => {
  const delays = []
  let calls = 0
  const result = await fetchJson(
    'https://relay.test/api/v1/events',
    { method: 'POST' },
    {
      retries: 3,
      baseDelayMs: 100,
      maxDelayMs: 1000,
      jitter: 0,
      fetchImpl: async () => {
        calls++
        if (calls < 3) throw new TypeError('Failed to fetch')
        return okJson({ id: 'evt-1' })
      },
      sleepImpl: async (ms) => {
        delays.push(ms)
      },
    },
  )
  assert.deepEqual(result, { id: 'evt-1' })
  assert.equal(calls, 3)
  assert.deepEqual(delays, [100, 200])
})

test('fetchJson exhausts retries and throws the last network error', async () => {
  const delays = []
  let calls = 0
  await assert.rejects(
    fetchJson(
      'https://relay.test/api/v1/events',
      {},
      {
        retries: 3,
        baseDelayMs: 10,
        maxDelayMs: 25,
        jitter: 0,
        fetchImpl: async () => {
          calls++
          throw new TypeError('Failed to fetch')
        },
        sleepImpl: async (ms) => {
          delays.push(ms)
        },
      },
    ),
    /Failed to fetch/,
  )
  assert.equal(calls, 4)
  assert.deepEqual(delays, [10, 20, 25])
})

test('fetchJson retries 5xx and 429 responses and honors Retry-After', async () => {
  const delays = []
  let calls = 0
  const result = await fetchJson(
    'https://relay.test/api/v1/events',
    {},
    {
      retries: 2,
      baseDelayMs: 50,
      maxDelayMs: 2000,
      jitter: 0,
      fetchImpl: async () => {
        calls++
        if (calls === 1) return errorResponse(503, 'unavailable')
        if (calls === 2) return errorResponse(429, 'slow down', { 'retry-after': '1' })
        return okJson({ events: [] })
      },
      sleepImpl: async (ms) => {
        delays.push(ms)
      },
    },
  )
  assert.deepEqual(result, { events: [] })
  assert.equal(calls, 3)
  assert.deepEqual(delays, [50, 1000])
})

test('fetchJson fails fast on non-retryable HTTP errors', async () => {
  let calls = 0
  const delays = []
  await assert.rejects(
    fetchJson(
      'https://relay.test/api/v1/events',
      {},
      {
        fetchImpl: async () => {
          calls++
          return errorResponse(400, 'bad event')
        },
        sleepImpl: async (ms) => {
          delays.push(ms)
        },
      },
    ),
    (err) => {
      assert.ok(err instanceof HttpError)
      assert.equal(err.status, 400)
      assert.equal(err.retryable, false)
      assert.match(err.message, /HTTP 400: bad event/)
      return true
    },
  )
  assert.equal(calls, 1)
  assert.deepEqual(delays, [])
})

test('fetchJson does not retry caller aborts', async () => {
  const controller = new AbortController()
  controller.abort()
  let calls = 0
  await assert.rejects(
    fetchJson(
      'https://relay.test/api/v1/events',
      { signal: controller.signal },
      {
        fetchImpl: async () => {
          calls++
          return okJson({})
        },
      },
    ),
    (err) => err.name === 'AbortError',
  )
  assert.equal(calls, 0)
})

test('fetchJson retries request timeouts', async () => {
  const delays = []
  let calls = 0
  const result = await fetchJson(
    'https://relay.test/api/v1/events',
    {},
    {
      retries: 1,
      timeoutMs: 15,
      baseDelayMs: 5,
      maxDelayMs: 5,
      jitter: 0,
      fetchImpl: (url, options) => {
        calls++
        if (calls === 1) {
          return new Promise((resolve, reject) => {
            options.signal.addEventListener('abort', () => {
              reject(new DOMException('aborted', 'AbortError'))
            })
          })
        }
        return Promise.resolve(okJson({ ok: true }))
      },
      sleepImpl: async (ms) => {
        delays.push(ms)
      },
    },
  )
  assert.deepEqual(result, { ok: true })
  assert.equal(calls, 2)
  assert.deepEqual(delays, [5])
})
