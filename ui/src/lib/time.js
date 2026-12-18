// Human-friendly age and compact durations. The wording and unit suffixes
// follow the selected locale; without a mounted i18n instance (Node tests)
// these helpers keep their English form.
import { activeLocale, translate } from '../i18n/translate.js'

export function compactUnit(unit, count) {
  const fallback = unit === 'second' ? 's' : unit === 'minute' ? 'm' : unit === 'hour' ? 'h' : 'd'
  return translate(`time.unit.${unit}`, { count }) || `${count}${fallback}`
}

// Compact duration: 45m, 2h 10m, 3d 4h.
export function compactDuration(ms) {
  const remaining = Math.max(0, Number(ms) || 0)
  if (remaining <= 0) return compactUnit('minute', 0)
  const totalMinutes = Math.max(1, Math.ceil(remaining / 60000))
  if (totalMinutes < 60) return compactUnit('minute', totalMinutes)
  const totalHours = Math.floor(totalMinutes / 60)
  const mins = totalMinutes % 60
  if (totalHours < 24) {
    return mins
      ? `${compactUnit('hour', totalHours)} ${compactUnit('minute', mins)}`
      : compactUnit('hour', totalHours)
  }
  const days = Math.floor(totalHours / 24)
  const hours = totalHours % 24
  return hours
    ? `${compactUnit('day', days)} ${compactUnit('hour', hours)}`
    : compactUnit('day', days)
}

// Human-friendly age for a timestamp in milliseconds.
export function timeAgo(ts, now = Date.now()) {
  if (!ts) return translate('time.never') || 'never'
  const seconds = Math.max(0, Math.floor((now - ts) / 1000))
  if (seconds < 5) return translate('time.justNow') || 'just now'
  if (seconds < 60) return translate('time.secondsAgo', { seconds }) || `${seconds}s ago`
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return translate('time.minutesAgo', { minutes }) || `${minutes}m ago`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return translate('time.hoursAgo', { hours }) || `${hours}h ago`
  const days = Math.floor(hours / 24)
  if (days < 30) return translate('time.daysAgo', { days }) || `${days}d ago`
  return new Date(ts).toLocaleDateString(activeLocale())
}
