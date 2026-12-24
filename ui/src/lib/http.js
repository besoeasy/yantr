// Retrying JSON fetch used by all panel HTTP requests.
//
// Network failures ("Failed to fetch"), timeouts, and transient relay errors
// (408, 429, 5xx) are retried with exponential backoff and jitter. Permanent
// client errors and caller aborts fail immediately.

import { perfNow, recordCount, recordPerf } from './diag.js'

export const DEFAULT_RETRY = {
  retries: 3,
  baseDelayMs: 400,
  multiplier: 2,
  maxDelayMs: 5000,
  jitter: 0.2,
  timeoutMs: 10000,
}

export class HttpError extends Error {
  constructor(message, { status = 0, body = '', retryable = false, retryAfterMs = 0 } = {}) {
    super(message)
    this.name = 'HttpError'
    this.status = status
    this.body = body
    this.retryable = retryable
    this.retryAfterMs = retryAfterMs
  }
}

export function isRetryableStatus(status) {
  return status === 408 || status === 429 || status >= 500
}

export function isRetryableError(err) {
  if (err instanceof HttpError) return err.retryable
  if (err?.name === 'AbortError') return false
  return true
}

export function backoffDelay(attempt, options = {}) {
  const baseDelayMs = options.baseDelayMs ?? DEFAULT_RETRY.baseDelayMs
  const multiplier = options.multiplier ?? DEFAULT_RETRY.multiplier
  const maxDelayMs = options.maxDelayMs ?? DEFAULT_RETRY.maxDelayMs
  const jitter = Math.min(1, Math.max(0, options.jitter ?? DEFAULT_RETRY.jitter))
  const random = options.random ?? Math.random
  const base = Math.min(maxDelayMs, baseDelayMs * multiplier ** Math.max(0, attempt))
  const spread = base * jitter
  const delay = base - spread + random() * spread * 2
  return Math.max(0, Math.min(maxDelayMs, Math.round(delay)))
}

function abortError(reason) {
  const err = new Error('Request aborted', reason ? { cause: reason } : undefined)
  err.name = 'AbortError'
  return err
}

function parseRetryAfter(value) {
  if (!value) return 0
  const seconds = Number(value)
  if (Number.isFinite(seconds)) return Math.max(0, seconds * 1000)
  const at = Date.parse(value)
  if (Number.isFinite(at)) return Math.max(0, at - Date.now())
  return 0
}

function defaultSleep(ms, signal) {
  if (ms <= 0) return Promise.resolve()
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(abortError(signal.reason))
      return
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener?.('abort', onAbort)
      resolve()
    }, ms)
    const onAbort = () => {
      clearTimeout(timer)
      reject(abortError(signal.reason))
    }
    signal?.addEventListener?.('abort', onAbort, { once: true })
  })
}

async function readJsonBody(res) {
  if (typeof res?.text === 'function') {
    const bodyStarted = perfNow()
    const text = await res.text()
    recordPerf('http.body', perfNow() - bodyStarted)
    recordCount('http.responseBytes', text?.length || 0)
    const parseStarted = perfNow()
    try {
      return JSON.parse(text)
    } finally {
      recordPerf('http.jsonParse', perfNow() - parseStarted)
    }
  }
  const started = perfNow()
  try {
    return await res.json()
  } finally {
    recordPerf('http.json', perfNow() - started)
  }
}

async function fetchOnce(url, options, timeoutMs, fetchImpl, allowNotModified = false) {
  const externalSignal = options.signal
  if (externalSignal?.aborted) throw abortError(externalSignal.reason)

  const controller = new AbortController()
  let timedOut = false
  const onExternalAbort = () => controller.abort(externalSignal.reason)
  externalSignal?.addEventListener?.('abort', onExternalAbort, { once: true })
  const timer = setTimeout(() => {
    timedOut = true
    controller.abort()
  }, timeoutMs)

  try {
    const fetchStarted = perfNow()
    let res
    try {
      res = await fetchImpl(url, { ...options, signal: controller.signal })
    } finally {
      recordPerf('http.fetchHeaders', perfNow() - fetchStarted)
    }
    if (allowNotModified) {
      const etag = res.headers?.get?.('etag') || ''
      if (res.status === 304) {
        recordCount('http.notModified', 1)
        return { notModified: true, etag }
      }
      if (!res.ok) {
        recordCount('http.errors', 1)
        const body = await res.text().catch(() => '')
        throw new HttpError(
          `HTTP ${res.status}: ${body.slice(0, 200) || res.statusText || 'Request failed'}`,
          {
            status: res.status,
            body,
            retryable: isRetryableStatus(res.status),
            retryAfterMs: parseRetryAfter(res.headers?.get?.('retry-after')),
          },
        )
      }
      recordCount('http.ok', 1)
      return { notModified: false, etag, data: await readJsonBody(res) }
    }
    if (!res.ok) {
      recordCount('http.errors', 1)
      const body = await res.text().catch(() => '')
      throw new HttpError(
        `HTTP ${res.status}: ${body.slice(0, 200) || res.statusText || 'Request failed'}`,
        {
          status: res.status,
          body,
          retryable: isRetryableStatus(res.status),
          retryAfterMs: parseRetryAfter(res.headers?.get?.('retry-after')),
        },
      )
    }
    recordCount('http.ok', 1)
    return await readJsonBody(res)
  } catch (err) {
    if (externalSignal?.aborted && !(err instanceof HttpError)) {
      throw abortError(externalSignal.reason)
    }
    if (timedOut && !(err instanceof HttpError)) {
      const timeoutErr = new Error(`Request timed out after ${timeoutMs}ms`, { cause: err })
      timeoutErr.name = 'TimeoutError'
      timeoutErr.retryable = true
      throw timeoutErr
    }
    throw err
  } finally {
    clearTimeout(timer)
    externalSignal?.removeEventListener?.('abort', onExternalAbort)
  }
}

async function fetchJsonMode(url, options, config, allowNotModified) {
  const settings = { ...DEFAULT_RETRY, ...config }
  const fetchImpl = settings.fetchImpl || globalThis.fetch
  const sleepImpl = settings.sleepImpl || defaultSleep
  const retries = Math.max(0, Math.floor(settings.retries))

  let attempt = 0
  for (;;) {
    try {
      return await fetchOnce(url, options, settings.timeoutMs, fetchImpl, allowNotModified)
    } catch (err) {
      if (attempt >= retries || !isRetryableError(err)) throw err
      const jittered = backoffDelay(attempt, { ...settings, random: config.random })
      const retryAfter = err instanceof HttpError ? err.retryAfterMs : 0
      const delay = Math.min(settings.maxDelayMs, Math.max(jittered, retryAfter))
      recordCount('http.retry', 1)
      recordCount('http.retryDelayMs', delay)
      await sleepImpl(delay, options.signal)
      attempt++
    }
  }
}

export async function fetchJson(url, options = {}, config = {}) {
  return fetchJsonMode(url, options, config, false)
}

// Like fetchJson, but sends conditional requests and resolves 304 responses
// as { notModified: true, etag } instead of throwing. Successful responses
// resolve as { notModified: false, etag, data }.
export async function fetchJsonConditional(url, options = {}, config = {}) {
  return fetchJsonMode(url, options, config, true)
}
