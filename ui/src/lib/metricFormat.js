// Pure helpers behind the machine page charts, vitals, activity and filtering.
// History is rebuilt from the node's six-hour vitals ring (falling back to retained relay state).
import { activeLocale } from '../i18n/translate.js'
import { compactUnit } from './time.js'

export const HISTORY_WINDOW_MS = 6 * 60 * 60 * 1000
export const HISTORY_MAX_WINDOW_MS = 7 * 24 * 60 * 60 * 1000
export const MAX_HISTORY_POINTS = 900
export const HISTORY_MAX_POINTS = 12000
// Range views share one cache; each uses the coarsest step that still fits a
// readable chart, so the daemon returns only the resolution the UI needs.
export const HISTORY_RANGES = Object.freeze([
  Object.freeze({ key: '6h', windowMs: 6 * 60 * 60 * 1000, stepSec: 60 }),
  Object.freeze({ key: '24h', windowMs: 24 * 60 * 60 * 1000, stepSec: 300 }),
  Object.freeze({ key: '7d', windowMs: 7 * 24 * 60 * 60 * 1000, stepSec: 900 }),
])

export function historyRange(key) {
  return HISTORY_RANGES.find((range) => range.key === key) || HISTORY_RANGES[0]
}

export function num(v) {
  const n = Number(v)
  return Number.isFinite(n) ? n : 0
}

export function clamp(v, lo, hi) {
  return Math.min(hi, Math.max(lo, v))
}

export function formatBytes(n, digits) {
  const value = num(n)
  if (!value) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  const sign = value < 0 ? '-' : ''
  let v = Math.abs(value)
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  const places = digits ?? (i === 0 ? 0 : 1)
  return `${sign}${v.toFixed(places)} ${units[i]}`
}

export function formatKb(kb, digits) {
  return formatBytes(num(kb) * 1024, digits)
}

export function formatRate(bytesPerSec) {
  if (bytesPerSec == null || !Number.isFinite(Number(bytesPerSec))) return '—'
  return `${formatBytes(Math.max(0, Number(bytesPerSec)))}/s`
}

export function formatUptime(sec) {
  const total = Math.max(0, Math.floor(num(sec)))
  if (!total) return '—'
  const d = Math.floor(total / 86400)
  const h = Math.floor((total % 86400) / 3600)
  const m = Math.floor((total % 3600) / 60)
  if (d) return `${compactUnit('day', d)} ${compactUnit('hour', h)}`
  if (h) return `${compactUnit('hour', h)} ${compactUnit('minute', m)}`
  return compactUnit('minute', m)
}

export function formatPercent(value, digits = 0) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  return `${Number(value).toFixed(digits)}%`
}

export function formatLoad(value) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  return Number(value).toFixed(2)
}

export function formatTemperature(value, digits = 1) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  return `${Number(value).toFixed(digits)}°C`
}

export function formatRpm(value) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  return `${Math.round(Number(value))} RPM`
}

export function formatWatts(value) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  const n = Number(value)
  return n < 10 ? `${n.toFixed(1)} W` : `${Math.round(n)} W`
}

export function formatClock(ts, withSeconds = false) {
  try {
    return new Date(ts).toLocaleTimeString(
      activeLocale(),
      withSeconds
        ? { hour: '2-digit', minute: '2-digit', second: '2-digit' }
        : { hour: '2-digit', minute: '2-digit' },
    )
  } catch {
    return ''
  }
}
