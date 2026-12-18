// Helpers for internet sharing (Cloudflare Tunnel bindings on stacks).
// The agent enforces a hard maximum TTL; the panel mirrors that cap here.
import { translate } from '../i18n/translate.js'
import { compactUnit } from './time.js'
import { kvDelete, kvGet, kvSet } from './idb.js'
import { MAX_PERSISTED_AGE_MS } from './persistence.js'

export const MAX_TTL_HOURS = 6
export const TTL_OPTIONS = [1, 3, 6]

export function isValidEmail(value) {
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(String(value ?? '').trim())
}

export function emailStorageKey(machineId) {
  return `yantr-access-email:${machineId}`
}

export async function loadAccessEmail(machineId, now = Date.now()) {
  return (await kvGet(emailStorageKey(machineId), now)) || ''
}

export async function saveAccessEmail(machineId, email, now = Date.now()) {
  const key = emailStorageKey(machineId)
  const value = String(email || '').trim()
  if (value) await kvSet(key, value, { now, ttlMs: MAX_PERSISTED_AGE_MS })
  else await kvDelete(key)
}

// The stored status can lag behind the clock (the agent stops the tunnel at
// expiry on its next reconcile), so derive "expired" from expires_at first.
export function effectiveTunnelStatus(proxy, nowMs = Date.now()) {
  if (!proxy) return ''
  const expiresAt = Number(proxy.expires_at) || 0
  if (expiresAt > 0 && expiresAt * 1000 <= nowMs) return 'expired'
  return proxy.status || ''
}

export function remainingMs(proxy, nowMs = Date.now()) {
  if (!proxy) return 0
  const expiresAt = Number(proxy.expires_at) || 0
  return Math.max(0, expiresAt * 1000 - nowMs)
}

export function remainingLabel(proxy, nowMs = Date.now()) {
  if (effectiveTunnelStatus(proxy, nowMs) === 'expired') {
    return translate('access.expired') || 'Expired'
  }
  const ms = remainingMs(proxy, nowMs)
  if (ms <= 0) return ''
  const totalMins = Math.round(ms / 60000)
  if (totalMins < 60) {
    return translate('access.minutesLeft', { count: totalMins }) || `${totalMins}m left`
  }
  const hours = Math.floor(totalMins / 60)
  const mins = totalMins % 60
  return mins
    ? translate('access.hoursMinutesLeft', { hours, mins }) || `${hours}h ${mins}m left`
    : translate('access.hoursLeft', { hours }) || `${hours}h left`
}

// When the tunnel process drops, the agent retries on a backoff and reports
// when the next attempt happens.
export function retryLabel(proxy, nowMs = Date.now()) {
  const retryAt = Number(proxy?.retry_at) || 0
  if (!retryAt) return ''
  const seconds = Math.max(0, Math.ceil((retryAt * 1000 - nowMs) / 1000))
  if (seconds < 60) return compactUnit('second', seconds)
  const mins = Math.floor(seconds / 60)
  const secs = seconds % 60
  return secs
    ? `${compactUnit('minute', mins)} ${compactUnit('second', secs)}`
    : compactUnit('minute', mins)
}

// Only web ports declared in x-yantr metadata can be shared; TCP/UDP ports
// always stay direct.
export function shareablePorts(ports) {
  return (ports || []).filter(
    (p) =>
      p.source === 'metadata' &&
      (String(p.protocol || '').toUpperCase() === 'HTTP' ||
        String(p.protocol || '').toUpperCase() === 'HTTPS'),
  )
}

export function portKey(port) {
  return `${port.service || ''}:${port.containerPort}`
}

export function clampTTL(hours) {
  const n = Number(hours)
  if (!Number.isFinite(n) || n < 1) return 1
  return Math.min(MAX_TTL_HOURS, Math.round(n))
}
