/**
 * fetchInterceptor.test.js — the bounded fetch.
 *
 * The wrapper used to forward every call unbounded, so one hung request
 * latched every poller waiting on it. Now each fetch gets a timeout
 * controller (30s by default, `timeout` in the init to override, `false`
 * to opt out), combined with any caller-supplied signal so either side can
 * abort. The custom `timeout` property is stripped before the real fetch
 * sees the init.
 *
 * The native fetch is stubbed: it records the init it was handed and hangs
 * until the signal it was given aborts, which is the part under test.
 */
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { installYantrFetchAuth } from './fetchInterceptor.js'

const nativeFetch = vi.fn()
const handedInits = []

function hangingNativeFetch(_input, init) {
  handedInits.push(init)
  return new Promise((resolve, reject) => {
    const signal = init?.signal
    if (!signal) {
      resolve(new Response('{}', { status: 200 }))
      return
    }
    if (signal.aborted) {
      reject(signal.reason)
      return
    }
    signal.addEventListener(
      'abort',
      () => reject(signal.reason || new Error('aborted')),
      { once: true }
    )
  })
}

beforeAll(() => {
  nativeFetch.mockImplementation(hangingNativeFetch)
  vi.stubGlobal('window', {
    location: { origin: 'http://localhost:5173' },
    fetch: nativeFetch,
  })
  installYantrFetchAuth({
    getToken: async () => 'test-token',
    onUnauthorized: () => {},
  })
})

afterAll(() => {
  vi.unstubAllGlobals()
})

describe('fetch timeout', () => {
  it('aborts a hung fetch at the per-call timeout and strips `timeout` from the init', async () => {
    await expect(window.fetch('/api/containers', { timeout: 25 })).rejects.toMatchObject({
      name: 'AbortError',
    })
    expect(handedInits.at(-1)).not.toHaveProperty('timeout')
    expect(handedInits.at(-1).signal).toBeInstanceOf(AbortSignal)
  })

  it('still attaches auth while bounding the request', async () => {
    const caller = new AbortController()
    const callsBefore = handedInits.length
    const pending = window.fetch('/api/containers', {
      signal: caller.signal,
      timeout: 60_000,
    })
    const assertion = expect(pending).rejects.toMatchObject({ name: 'AbortError' })

    // Let the wrapper reach the native fetch, then abort from the caller
    // side: the combined signal handed down must honour it long before
    // the 60s timeout would fire.
    await vi.waitFor(() => {
      expect(handedInits.length).toBeGreaterThan(callsBefore)
    })
    const handed = handedInits.at(-1)
    expect(new Headers(handed.headers).get('Authorization')).toBe('Bearer test-token')
    expect(handed.signal).not.toBe(caller.signal)

    caller.abort()
    await assertion
  })

  it('bounds public paths too, which skip auth', async () => {
    await expect(window.fetch('/api/health', { timeout: 25 })).rejects.toMatchObject({
      name: 'AbortError',
    })
  })

  it('honours timeout: false (no bound) and resolves when the fetch does', async () => {
    nativeFetch.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          setTimeout(() => resolve(new Response('{}', { status: 200 })), 40)
        })
    )
    const response = await window.fetch('/api/containers', { timeout: false })
    expect(response.status).toBe(200)
  })
})
