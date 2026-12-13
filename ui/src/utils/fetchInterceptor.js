const PUBLIC_PATHS = new Set([
  '/api/health',
  '/api/version',
  '/api/setup/status',
  '/api/setup/admin',
  '/api/auth/login',
])

export const DEFAULT_FETCH_TIMEOUT_MS = 30_000

export let nativeFetch = null
let fetchInstalled = false

function isRequest(input) {
  return typeof Request !== 'undefined' && input instanceof Request
}

function getRequestUrl(input) {
  const source = typeof input === 'string' ? input : input?.url || '/'
  return new URL(source, window.location.origin)
}

function isYantrRequest(url) {
  const configured = window.VITE_API_URL
    ? new URL(window.VITE_API_URL, window.location.origin).origin
    : window.location.origin
  return url.origin === window.location.origin || url.origin === configured
}

function shouldAttachAuth(url) {
  if (!isYantrRequest(url)) return false
  const pathname = url.pathname || '/'
  if (!pathname.startsWith('/api/')) return false
  return !PUBLIC_PATHS.has(pathname)
}

// `timeout` is a Yantr extension on the fetch init, not a native member:
// a number of milliseconds, or `false` for no timeout. It is stripped here
// so the real fetch never sees it. Absent (or unusable) means the default.
// The timeout runs on its own AbortController, combined with any
// caller-supplied signal so either side can abort the request. A timeout
// therefore rejects with that controller's AbortError, which existing
// `err.name === 'AbortError'` handling already recognises.
function resolveTimeoutMs(init) {
  if (!init || !Object.prototype.hasOwnProperty.call(init, 'timeout')) {
    return DEFAULT_FETCH_TIMEOUT_MS
  }
  const timeout = init.timeout
  if (timeout === false) return false
  if (typeof timeout === 'number' && Number.isFinite(timeout) && timeout >= 0) return timeout
  return DEFAULT_FETCH_TIMEOUT_MS
}

function prepareFetch(input, init) {
  const cleanInit = { ...(init || {}) }
  const timeoutMs = resolveTimeoutMs(init)
  delete cleanInit.timeout

  if (timeoutMs === false || typeof AbortController === 'undefined') {
    return { init: cleanInit, cleanup: () => {} }
  }

  const callerSignal = cleanInit.signal || (isRequest(input) ? input.signal : undefined)
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), timeoutMs)

  if (!callerSignal) {
    cleanInit.signal = controller.signal
    return { init: cleanInit, cleanup: () => clearTimeout(timer) }
  }

  if (typeof AbortSignal !== 'undefined' && typeof AbortSignal.any === 'function') {
    cleanInit.signal = AbortSignal.any([callerSignal, controller.signal])
    return { init: cleanInit, cleanup: () => clearTimeout(timer) }
  }

  // No AbortSignal.any (older browsers): wire the caller signal into a
  // combined controller by hand, and unwire both listeners on cleanup so a
  // long-lived caller signal does not accumulate dead listeners per fetch.
  const combined = new AbortController()
  const onCallerAbort = () => combined.abort(callerSignal.reason)
  const onTimeoutAbort = () => combined.abort(controller.signal.reason)
  if (callerSignal.aborted) {
    combined.abort(callerSignal.reason)
  } else if (typeof callerSignal.addEventListener === 'function') {
    callerSignal.addEventListener('abort', onCallerAbort, { once: true })
  }
  controller.signal.addEventListener('abort', onTimeoutAbort, { once: true })
  cleanInit.signal = combined.signal
  return {
    init: cleanInit,
    cleanup: () => {
      clearTimeout(timer)
      if (typeof callerSignal.removeEventListener === 'function') {
        callerSignal.removeEventListener('abort', onCallerAbort)
      }
      controller.signal.removeEventListener('abort', onTimeoutAbort)
    },
  }
}

export function installYantrFetchAuth({ getToken, onUnauthorized }) {
  if (fetchInstalled || typeof window === 'undefined') return

  nativeFetch = window.fetch.bind(window)
  window.fetch = async (input, init = undefined) => {
    // Every fetch through this wrapper — authed or not — is bounded. The
    // timer is cleared once the real fetch settles (headers in hand); the
    // caller's own signal, when present, is combined with the timeout's.
    const prepared = prepareFetch(input, init)
    try {
      const url = getRequestUrl(input)
      if (!shouldAttachAuth(url)) {
        return await nativeFetch(input, prepared.init)
      }

      const token = await getToken()
      if (!token) {
        return await nativeFetch(input, prepared.init)
      }

      const headers = new Headers(
        prepared.init?.headers
          || (isRequest(input) ? input.headers : undefined)
          || undefined
      )
      headers.set('Authorization', `Bearer ${token}`)

      const response = isRequest(input)
        ? await nativeFetch(new Request(input, { headers }), prepared.init)
        : await nativeFetch(input, { ...prepared.init, headers })

      if (response.status === 401 || response.status === 503) {
        onUnauthorized(response.status)
      }

      return response
    } finally {
      prepared.cleanup()
    }
  }

  fetchInstalled = true
}
