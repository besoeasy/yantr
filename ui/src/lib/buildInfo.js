// Build awareness: the panel knows when it was built, and every node reports
// when its image was built. Comparing those lets the UI flag nodes whose image
// stopped updating instead of silently running old code.

export const DAY_MS = 24 * 60 * 60 * 1000

// Past this age a node image is no longer considered "auto-updating": the
// install script sets up podman-auto-update, so a two-day-old image means the
// timer or the registry pull is failing.
export const STALE_IMAGE_MS = 2 * DAY_MS

// Only flag a node as outdated once the UI and node builds have drifted by more than 2 days.
const UPDATE_GRACE_MS = 2 * DAY_MS

// The panel's own build stamp, injected by vite's define.
export function panelBuildTime() {
  return parseBuildTimestamp(typeof __BUILD_TIME__ === 'string' ? __BUILD_TIME__ : '')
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

// level is one of:
//   unknown  - development build without a stamp
//   ok       - recent image, nothing to do
//   outdated - the panel is newer than the node image by more than 2 days
//   stale    - older than STALE_IMAGE_MS: auto-update is probably broken
export function imageStatus(buildTime, now = Date.now(), panelTime = panelBuildTime()) {
  const built = parseBuildTimestamp(buildTime)
  if (!built) return { level: 'unknown', ageMs: 0, days: 0, outdated: false }
  const ageMs = Math.max(0, Number(now) - built)
  const days = Math.floor(ageMs / DAY_MS)
  const outdated = panelTime > 0 && built + UPDATE_GRACE_MS < panelTime
  if (ageMs > STALE_IMAGE_MS) return { level: 'stale', ageMs, days, outdated }
  if (outdated) return { level: 'outdated', ageMs, days, outdated }
  return { level: 'ok', ageMs, days, outdated }
}
