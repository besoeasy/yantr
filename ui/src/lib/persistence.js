// Upper bound for disposable KV entries (nodes metadata, drafts, email, GitHub
// cache). History ranges use their own 30-day TTL in historyCache.js.
export const MAX_PERSISTED_AGE_MS = 7 * 24 * 60 * 60 * 1000

export function isStale(at, now = Date.now(), maxAgeMs = MAX_PERSISTED_AGE_MS) {
  const value = Number(at) || 0
  return value > 0 && now - value > maxAgeMs
}
