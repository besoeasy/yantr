// Rolling average for relay round-trip times. A short window keeps the rail
// number responsive without letting a single slow poll dominate it.
export const LATENCY_WINDOW = 20

export function appendLatencySample(samples, ms, window = LATENCY_WINDOW) {
  const value = Number(ms)
  if (!Number.isFinite(value) || value < 0) return samples
  const size = Math.max(1, Math.floor(window) || LATENCY_WINDOW)
  const next = [...samples, value]
  return next.length > size ? next.slice(next.length - size) : next
}

export function averageLatency(samples) {
  if (!Array.isArray(samples) || !samples.length) return null
  const valid = samples.filter((ms) => Number.isFinite(ms) && ms >= 0)
  if (!valid.length) return null
  return valid.reduce((sum, ms) => sum + ms, 0) / valid.length
}

export function formatLatency(ms) {
  if (!Number.isFinite(ms) || ms < 0) return '—'
  if (ms < 1) return '<1ms'
  if (ms < 1000) return `${Math.round(ms)}ms`
  const seconds = ms / 1000
  return `${seconds < 10 ? seconds.toFixed(1) : Math.round(seconds)}s`
}

export const LATENCY_WARN_MS = 500
export const LATENCY_SLOW_MS = 1000

export function latencyTone(ms) {
  if (!Number.isFinite(ms) || ms < 0) return 'none'
  if (ms >= LATENCY_SLOW_MS) return 'err'
  if (ms >= LATENCY_WARN_MS) return 'warn'
  return 'ok'
}
