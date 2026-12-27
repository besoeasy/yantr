// Build and version awareness: the panel knows its release version, and every
// node reports its release version plus image build time. Version comparison
// flags nodes lagging behind the panel; image age flags stale auto-updates.

export const DAY_MS = 24 * 60 * 60 * 1000

// Past this age a node image is no longer considered "auto-updating": the
// install script sets up podman-auto-update, so a two-day-old image means the
// timer or the registry pull is failing.
export const STALE_IMAGE_MS = 2 * DAY_MS

// The panel's own release version, injected by vite's define.
export function panelVersion() {
  return typeof __PANEL_VERSION__ === 'string' ? __PANEL_VERSION__ : ''
}

// Accepts Unix seconds or milliseconds, the release workflow's
// YYYYMMDDHHMMSS stamp, ISO strings or anything Date.parse understands.
export function parseBuildTimestamp(value) {
  if (value == null || value === '') return 0
  if (typeof value === 'number') return secondsOrMillis(value)
  const raw = String(value).trim()
  if (!raw) return 0
  if (/^\d{14}$/.test(raw)) {
    return Date.UTC(
      Number(raw.slice(0, 4)),
      Number(raw.slice(4, 6)) - 1,
      Number(raw.slice(6, 8)),
      Number(raw.slice(8, 10)),
      Number(raw.slice(10, 12)),
      Number(raw.slice(12, 14)),
    )
  }
  if (/^\d+$/.test(raw)) return secondsOrMillis(Number(raw))
  const parsed = Date.parse(raw)
  return Number.isFinite(parsed) ? parsed : 0
}

function secondsOrMillis(n) {
  if (!Number.isFinite(n) || n <= 0) return 0
  return n > 1e12 ? n : n * 1000
}

// Parses numeric release versions such as X.YYMM.Z into integer segments.
// Returns null for development labels or anything non-numeric.
export function parseVersion(value) {
  if (value == null) return null
  const raw = String(value).trim().replace(/^v/i, '')
  if (!/^\d+(?:\.\d+)*$/.test(raw)) return null
  const parts = raw.split('.').map(Number)
  return parts.every(Number.isSafeInteger) ? parts : null
}

// Compares release versions by numeric segment, padding missing segments with
// zeroes. Returns -1, 0 or 1, or null when either side is not comparable.
export function compareVersions(a, b) {
  const left = parseVersion(a)
  const right = parseVersion(b)
  if (!left || !right) return null
  const length = Math.max(left.length, right.length)
  for (let i = 0; i < length; i++) {
    const x = left[i] ?? 0
    const y = right[i] ?? 0
    if (x !== y) return x < y ? -1 : 1
  }
  return 0
}

// level is one of:
//   unknown  - no build stamp and no comparable versions
//   ok       - node matches or is ahead of the panel, and image is recent
//   outdated - the panel release is newer than the node release
//   stale    - older than STALE_IMAGE_MS: auto-update is probably broken
export function imageStatus({
  version,
  buildTime,
  now = Date.now(),
  panel = panelVersion(),
} = {}) {
  const built = parseBuildTimestamp(buildTime)
  const comparison = compareVersions(panel, version)
  const outdated = comparison != null && comparison > 0
  const ageMs = built ? Math.max(0, Number(now) - built) : 0
  const days = Math.floor(ageMs / DAY_MS)
  if (!built && comparison == null) {
    return { level: 'unknown', ageMs: 0, days: 0, outdated: false }
  }
  if (built && ageMs > STALE_IMAGE_MS) return { level: 'stale', ageMs, days, outdated }
  if (outdated) return { level: 'outdated', ageMs, days, outdated }
  return { level: 'ok', ageMs, days, outdated }
}
