// Opt-in performance diagnostics for tracking UI CPU usage.
// Enable with ?diag=1 in the URL or window.__YANTR_DIAG__ = true before load.
// Logs a rolling 5-second summary of measured operations plus long tasks.
const isBrowser = typeof window !== 'undefined' && typeof document !== 'undefined'
const queryValue = (() => {
  if (!isBrowser || typeof location === 'undefined') return null
  const match = /[?&]diag(?:=([^&]*))?(?:&|$)/.exec(location.search)
  return match ? (match[1] ?? '') : null
})()

function enabled() {
  if (!isBrowser) return false
  if (queryValue === '0') return false
  if (queryValue === '' || queryValue === '1') return true
  return window.__YANTR_DIAG__ === true
}

const stats = new Map()
const counters = new Map()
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

export function recordCount(label, value = 1) {
  if (!enabled()) return
  const amount = Number(value)
  if (!Number.isFinite(amount)) return
  let entry = counters.get(label)
  if (!entry) {
    entry = { count: 0, total: 0, max: 0 }
    counters.set(label, entry)
  }
  entry.count += 1
  entry.total += amount
  if (amount > entry.max) entry.max = amount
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

function activeAnimationSummary() {
  if (!enabled() || typeof document.getAnimations !== 'function') return ''
  try {
    const running = document.getAnimations().filter((animation) => animation.playState === 'running')
    if (!running.length) return ' animations=0'
    const counts = {}
    for (const animation of running) {
      const name =
        animation.animationName ||
        (animation.transitionProperty ? `transition:${animation.transitionProperty}` : 'animation')
      counts[name] = (counts[name] || 0) + 1
    }
    const detail = Object.entries(counts)
      .map(([name, count]) => `${name}:${count}`)
      .join(',')
    return ` animations=${running.length}(${detail})`
  } catch {
    return ''
  }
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
  const counterEntries = [...counters.entries()].map(([label, entry]) => ({
    label,
    count: entry.count,
    total: entry.total,
    max: entry.max,
  }))
  counters.clear()
  const long = longTasks
  longTasks = { count: 0, totalMs: 0, maxMs: 0 }
  const memory = globalThis.performance?.memory
  const heap = memory?.usedJSHeapSize ? (memory.usedJSHeapSize / 1048576).toFixed(1) : 'n/a'
  const now = Date.now()
  const header =
    `[yantr:perf ${new Date(now).toISOString()}] ` +
    `${Math.round(intervalMs / 1000)}s heap=${heap}MB visible=${document.visibilityState} ` +
    `longtasks=${long.count}` +
    (long.count ? `(max=${fmt(long.maxMs)} total=${fmt(long.totalMs)})` : '') +
    activeAnimationSummary()
  const lines = entries
    .sort((a, b) => b.total - a.total)
    .map(
      (entry) =>
        `  ${entry.label.padEnd(22)} n=${String(entry.count).padStart(3)} ` +
        `avg=${fmt(entry.avg).padStart(7)} max=${fmt(entry.max).padStart(7)} ` +
        `total=${fmt(entry.total).padStart(8)}`,
    )
  const counterLines = counterEntries
    .sort((a, b) => b.total - a.total)
    .map(
      (entry) =>
        `  #${entry.label.padEnd(21)} n=${String(entry.count).padStart(3)} ` +
        `total=${String(Math.round(entry.total)).padStart(9)} max=${String(Math.round(entry.max)).padStart(8)}`,
    )
  const out = [header, ...lines, ...counterLines].join('\n')
  console.log(out)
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
    snapshot: () => ({
      perf: Object.fromEntries(
        [...stats].map(([label, entry]) => [label, { ...entry }]),
      ),
      counters: Object.fromEntries(
        [...counters].map(([label, entry]) => [label, { ...entry }]),
      ),
    }),
    flush: logSummary,
    stop: () => {
      if (timer) clearInterval(timer)
      timer = null
    },
  }
}
