/**
 * useJobs.test.js — a 404 job must not burn the whole polling budget.
 *
 * fetchJob reports null for a 404 and for a network error alike, and the
 * poller treated both as "still running" for up to 900 attempts (~30min).
 * A job that 404s has been evicted or lost in a core restart and will never
 * come back, so the poller now gives up after 5 consecutive misses, while
 * transient failures keep the long budget. fetchJob's own job-or-null
 * contract is unchanged.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useJobs } from './useJobs.js'

const fetchMock = vi.fn()

beforeEach(() => {
  fetchMock.mockReset()
  // useApiUrl reads window.VITE_API_URL; there is no window in Node.
  vi.stubGlobal('window', { VITE_API_URL: '' })
  vi.stubGlobal('fetch', fetchMock)
  vi.spyOn(console, 'warn').mockImplementation(() => {})
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

function notFound() {
  return { ok: false, status: 404, json: async () => ({ success: false }) }
}

function jobResponse(job) {
  return { ok: true, status: 200, json: async () => ({ success: true, job }) }
}

describe('pollJobUntilDone', () => {
  it('stops after 5 consecutive 404s instead of burning ~30 minutes', async () => {
    vi.useFakeTimers()
    fetchMock.mockResolvedValue(notFound())
    const { pollJobUntilDone } = useJobs()

    const pending = pollJobUntilDone('job_gone')
    await vi.advanceTimersByTimeAsync(60_000)
    const result = await pending

    expect(result.success).toBe(false)
    expect(result.error).toMatch(/not found/i)
    expect(fetchMock).toHaveBeenCalledTimes(5)
  })

  it('keeps the long budget through transient network errors', async () => {
    vi.useFakeTimers()
    fetchMock
      .mockRejectedValueOnce(new Error('connection refused'))
      .mockRejectedValueOnce(new Error('connection refused'))
      .mockResolvedValueOnce(jobResponse({ id: 'job_1', status: 'completed' }))
    const { pollJobUntilDone } = useJobs()

    const pending = pollJobUntilDone('job_1')
    await vi.advanceTimersByTimeAsync(60_000)
    const result = await pending

    expect(result.success).toBe(true)
    expect(result.job?.status).toBe('completed')
  })

  it('still reports a failed job as failed', async () => {
    fetchMock.mockResolvedValue(jobResponse({ id: 'job_2', status: 'failed', error: 'boom' }))
    const { pollJobUntilDone } = useJobs()

    await expect(pollJobUntilDone('job_2')).resolves.toMatchObject({
      success: false,
      error: 'boom',
    })
  })
})

describe('fetchJob contract', () => {
  it('still returns null (not a sentinel) for a 404', async () => {
    fetchMock.mockResolvedValue(notFound())
    const { fetchJob } = useJobs()

    await expect(fetchJob('job_gone')).resolves.toBeNull()
  })
})
