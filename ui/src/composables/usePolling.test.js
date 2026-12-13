/**
 * usePolling.test.js — the timeout unlatch.
 *
 * The bug behind these tests: the in-flight guard only cleared when the
 * task settled, and callers that ignore their AbortSignal (the common case)
 * settle only when their fetch does. One hung fetch therefore latched every
 * later tick forever. A tick is now raced against a bound (25s by default,
 * injected short here): on timeout the controller is aborted, the tick is
 * counted as failed, and inFlight clears so the next tick can run.
 *
 * These run outside a component instance, so Vue's onUnmounted warns and
 * does nothing; the warn is silenced rather than asserted on.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { usePolling } from './usePolling.js'

let pollers = []

beforeEach(() => {
  pollers = []
  vi.spyOn(console, 'warn').mockImplementation(() => {})
})

afterEach(() => {
  for (const poller of pollers) poller.stop()
  pollers = []
  vi.restoreAllMocks()
})

function makePoller(fn, ms, opts) {
  const poller = usePolling(fn, ms, opts)
  pollers.push(poller)
  return poller
}

describe('usePolling timeout', () => {
  it('aborts and unlatches a tick whose task never settles', async () => {
    const signals = []
    const fn = vi.fn((signal) => {
      signals.push(signal)
      return new Promise(() => {})
    })
    const { start, refresh, inFlight, lastError } = makePoller(fn, 60_000, { timeoutMs: 20 })

    start()
    expect(fn).toHaveBeenCalledTimes(1)
    expect(inFlight.value).toBe(true)

    await vi.waitFor(() => {
      expect(inFlight.value).toBe(false)
    })

    // The hung tick was aborted and recorded as a failure...
    expect(signals[0].aborted).toBe(true)
    expect(lastError.value?.name).toBe('TimeoutError')

    // ...and the guard is clear, so a later tick actually runs again.
    await refresh()
    expect(fn).toHaveBeenCalledTimes(2)
    expect(inFlight.value).toBe(false)
  })

  it('still runs tasks that settle inside the bound', async () => {
    const fn = vi.fn().mockResolvedValue(undefined)
    const { start, inFlight, lastError } = makePoller(fn, 60_000, { timeoutMs: 1_000 })

    start()
    await vi.waitFor(() => {
      expect(fn).toHaveBeenCalledTimes(1)
      expect(inFlight.value).toBe(false)
    })
    expect(lastError.value).toBeNull()
  })

  it('records a rejection that arrives before the bound', async () => {
    const failure = new Error('backend restarting')
    const fn = vi.fn().mockRejectedValue(failure)
    const { start, inFlight, lastError } = makePoller(fn, 60_000, { timeoutMs: 1_000 })

    start()
    await vi.waitFor(() => {
      expect(inFlight.value).toBe(false)
    })
    expect(lastError.value).toBe(failure)
  })
})
