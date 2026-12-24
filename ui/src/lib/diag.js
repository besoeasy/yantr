// Temporary always-on performance diagnostics for tracking UI CPU usage.
// Logs a rolling 5-second summary of measured operations plus long tasks.
const isBrowser = typeof window !== 'undefined' && typeof document !== 'undefined'
const queryDisabled =
  isBrowser && typeof location !== 'undefined' && /[?&]diag=0(?:&|$)/.test(location.search)

function enabled() {
  if (!isBrowser) return false
  if (queryDisabled) return false
  return window.__YANTR_DIAG__ !== false
}

const stats = new Map()
let longTasks = { count: 0, totalMs: 0, maxMs: 0 }
let started = false
let timer = null
let intervalMs = 5000

export function perfNow() {
  return globalThis.performance?.now?.() ?? Date.now()
}

export function recordPerf(label, ms) {
  if (!enabled()) return
  const value = Number(ms)
  if (!Number.isFinite(value) || value < 0) return
  let entry = stats.get(label)
  if (!entry) {
    entry = { count: 0, totalMs: 0, maxMs: 0 }
    stats.set(label, entry)
  }
  entry.count += 1
  entry.totalMs += value
  if (value > entry.maxMs) entry.maxMs = value
}

export function measure(label, fn) {
  if (!enabled()) return fn()
  const startedAt = perfNow()
  try {
    return fn()
  } finally {
    recordPerf(label, perfNow() - startedAt)
  }
}

export async function measureAsync(label, fn) {
  if (!enabled()) return fn()
  const startedAt = perfNow()
  try {
    return await fn()
  } finally {
    recordPerf(label, perfNow() - startedAt)
  }
}

export function logEvent(label, data) {
  if (!enabled()) return
  const prefix = `[yantr:diag ${new Date().toISOString()}] ${label}`
  if (data === undefined) console.log(prefix)
  else console.log(prefix, data)
}

function fmt(ms) {
  return `${ms.toFixed(1)}ms`
}

export function logSummary() {
  if (!enabled()) return
  const entries = [...stats.entries()].map(([label, entry]) => ({
    label,
    count: entry.count,
    avg: entry.totalMs / entry.count,
    max: entry.maxMs,
    total: entry.totalMs,
  }))
  stats.clear()
  const long = longTasks
  longTasks = { count: 0, totalMs: 0, maxMs: 0 }
  const memory = globalThis.performance?.memory
  const heap = memory?.usedJSHeapSize ? (memory.usedJSHeapSize / 1048576).toFixed(1) : 'n/a'
  const now = Date.now()
  const header =
    `[yantr:perf ${new Date(now).toISOString()}] ` +
    `${Math.round(intervalMs / 1000)}s heap=${heap}MB visible=${document.visibilityState} ` +
    `longtasks=${long.count}` +
    (long.count ? `(max=${fmt(long.maxMs)} total=${fmt(long.totalMs)})` : '')
  const lines = entries
    .sort((a, b) => b.total - a.total)
    .map(
      (entry) =>
        `  ${entry.label.padEnd(22)} n=${String(entry.count).padStart(3)} ` +
        `avg=${fmt(entry.avg).padStart(7)} max=${fmt(entry.max).padStart(7)} ` +
        `total=${fmt(entry.total).padStart(8)}`,
    )
  console.log(lines.length ? `${header}\n${lines.join('\n')}` : header)
}

export function startDiagnostics(summaryIntervalMs = 5000) {
  if (!enabled() || started) return
  started = true
  intervalMs = summaryIntervalMs
  logEvent('env', {
    ua: navigator.userAgent,
    cores: navigator.hardwareConcurrency,
    deviceMemory: navigator.deviceMemory,
    dpr: window.devicePixelRatio,
    visibility: document.visibilityState,
    tabSync: typeof BroadcastChannel !== 'undefined' && !!navigator.locks,
  })
  document.addEventListener('visibilitychange', () => {
    logEvent('visibility', { state: document.visibilityState, hidden: document.hidden })
  })
  if (typeof PerformanceObserver !== 'undefined') {
    try {
      const observer = new PerformanceObserver((list) => {
        for (const entry of list.getEntries()) {
          longTasks.count += 1
          longTasks.totalMs += entry.duration
          if (entry.duration > longTasks.maxMs) longTasks.maxMs = entry.duration
        }
      })
      observer.observe({ entryTypes: ['longtask'] })
    } catch {
      // longtask metric is Chromium-only; summaries still work elsewhere.
    }
  }
  timer = setInterval(logSummary, intervalMs)
  window.__yantrDiag = {
    snapshot: () =>
      Object.fromEntries([...stats].map(([label, entry]) => [label, { ...entry }])),
    flush: logSummary,
    stop: () => {
      if (timer) clearInterval(timer)
      timer = null
    },
  }
}
