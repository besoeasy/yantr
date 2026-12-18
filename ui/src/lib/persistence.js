// Upper bound for any browser-persisted disposable state. Nothing stored on
// the panel side should live forever; durable settings (identity, theme,
// locale, node list metadata) are kept, but per-item data expires after 7 days.
export const MAX_PERSISTED_AGE_MS = 7 * 24 * 60 * 60 * 1000

export function isStale(at, now = Date.now(), maxAgeMs = MAX_PERSISTED_AGE_MS) {
  const value = Number(at) || 0
  return value > 0 && now - value > maxAgeMs
}

// Values stored with a timestamp envelope: { savedAt, value }. Expired entries
// are removed on read so storage shrinks instead of growing forever.
export function readTimedValue(storage, key, now = Date.now(), maxAgeMs = MAX_PERSISTED_AGE_MS) {
  try {
    const raw = storage?.getItem?.(key)
    if (!raw) return ''
    let parsed
    try {
      parsed = JSON.parse(raw)
    } catch {
      storage?.removeItem?.(key)
      return ''
    }
    if (!parsed || typeof parsed !== 'object' || typeof parsed.value !== 'string') {
      storage?.removeItem?.(key)
      return ''
    }
    if (isStale(parsed.savedAt, now, maxAgeMs)) {
      storage?.removeItem?.(key)
      return ''
    }
    return parsed.value
  } catch {
    return ''
  }
}

// Drops expired timestamped entries under a key prefix, including entries for
// machines that no longer exist. Keeps localStorage bounded.
export function pruneTimedStorage(
  storage,
  prefix,
  now = Date.now(),
  maxAgeMs = MAX_PERSISTED_AGE_MS,
) {
  try {
    const keys = []
    for (let i = 0; i < storage.length; i++) {
      const key = storage.key(i)
      if (key && key.startsWith(prefix)) keys.push(key)
    }
    for (const key of keys) readTimedValue(storage, key, now, maxAgeMs)
  } catch {
    // Storage may be unavailable; nothing to prune.
  }
}

export function writeTimedValue(storage, key, value, now = Date.now()) {
  try {
    if (value) {
      storage?.setItem?.(key, JSON.stringify({ savedAt: now, value: String(value) }))
    } else {
      storage?.removeItem?.(key)
    }
  } catch {
    // Storage can be unavailable (private mode, quota); callers degrade.
  }
}
