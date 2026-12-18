// Upper bound for any browser-persisted disposable state. Nothing stored on
// the panel side should live forever; durable settings (identity, theme,
// locale, node list metadata) are kept, but per-item data expires after 7 days.
export const MAX_PERSISTED_AGE_MS = 7 * 24 * 60 * 60 * 1000

export function isStale(at, now = Date.now(), maxAgeMs = MAX_PERSISTED_AGE_MS) {
  const value = Number(at) || 0
  return value > 0 && now - value > maxAgeMs
}
