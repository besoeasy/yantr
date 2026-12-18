// Temporary-install lifetimes. Mirrors the node's expiry range: 1 hour to
// 30 days. The node stamps expires_at at deploy time and its reaper tears the
// stack down once that timestamp passes.
import { activeLocale, translate } from '../i18n/translate.js'
import { compactDuration } from './time.js'

export const EXPIRY_TIERS = [
  { hours: 1, label: '1 hour', short: '1h' },
  { hours: 6, label: '6 hours', short: '6h' },
  { hours: 12, label: '12 hours', short: '12h' },
  { hours: 24, label: '24 hours', short: '24h' },
  { hours: 72, label: '3 days', short: '3d' },
  { hours: 168, label: '7 days', short: '7d' },
  { hours: 336, label: '14 days', short: '14d' },
  { hours: 720, label: '30 days', short: '30d' },
]

export const DEFAULT_EXPIRY_HOURS = 24
export const MAX_EXPIRY_HOURS = 720

export function expiryTier(hours) {
  const value = Number(hours)
  return EXPIRY_TIERS.find((tier) => tier.hours === value) || null
}

const TIER_KEYS = {
  1: 'expiry.tier.1h',
  6: 'expiry.tier.6h',
  12: 'expiry.tier.12h',
  24: 'expiry.tier.24h',
  72: 'expiry.tier.3d',
  168: 'expiry.tier.7d',
  336: 'expiry.tier.14d',
  720: 'expiry.tier.30d',
}

export function expiryTierLabel(hours) {
  const tier = expiryTier(hours)
  if (tier) return translate(TIER_KEYS[tier.hours]) || tier.label
  const value = Number(hours)
  return Number.isFinite(value) && value > 0 ? `${value} hours` : ''
}

// Expiry preview for the deploy form: returns the unix timestamp the node will
// stamp when deployed now, plus a readable date.
export function expiryPreview(hours, nowMs = Date.now()) {
  const h = Math.max(1, Math.min(MAX_EXPIRY_HOURS, Number(hours) || DEFAULT_EXPIRY_HOURS))
  const expiresAt = Math.floor(nowMs / 1000) + h * 3600
  return {
    expiresAt,
    hours: h,
    date: formatExpiryDate(expiresAt),
    relative: formatDuration(expiresAt * 1000 - nowMs),
  }
}

export function formatExpiryDate(expiresAtSec) {
  const ms = Number(expiresAtSec) * 1000
  if (!Number.isFinite(ms) || ms <= 0) return ''
  return new Date(ms).toLocaleString(activeLocale(), {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function formatDuration(ms) {
  return compactDuration(ms)
}

export function expiryRemainingMs(expiresAtSec, nowMs = Date.now()) {
  const at = Number(expiresAtSec)
  if (!Number.isFinite(at) || at <= 0) return 0
  return Math.max(0, at * 1000 - nowMs)
}

export function expiryLabel(expiresAtSec, nowMs = Date.now()) {
  const at = Number(expiresAtSec)
  if (!Number.isFinite(at) || at <= 0) return ''
  const remaining = at * 1000 - nowMs
  if (remaining <= 0) return translate('expiry.expired') || 'Expired'
  const duration = formatDuration(remaining)
  return translate('expiry.left', { duration }) || `${duration} left`
}

// Remaining-life progress and urgency for one stack. The baseline is the
// stack's creation time so the bar drains as the expiry approaches.
export function expiryProgress(stack, nowMs = Date.now()) {
  const expiresAt = Number(stack?.expires_at)
  if (!Number.isFinite(expiresAt) || expiresAt <= 0) return null
  const expiresMs = expiresAt * 1000
  const remainingMs = Math.max(0, expiresMs - nowMs)
  const createdMs = Number(stack?.created_at) * 1000
  const totalMs = createdMs > 0 && expiresMs > createdMs ? expiresMs - createdMs : Math.max(remainingMs, 1)
  const pct = Math.max(0, Math.min(100, (remainingMs / totalMs) * 100))
  const expired = remainingMs <= 0
  const tone = expired
    ? 'expired'
    : remainingMs <= 60 * 60 * 1000
      ? 'critical'
      : remainingMs <= 6 * 60 * 60 * 1000
        ? 'soon'
        : 'normal'
  return {
    expiresAt,
    remainingMs,
    totalMs,
    pct,
    expired,
    tone,
    label: expiryLabel(expiresAt, nowMs),
    duration: formatDuration(remainingMs),
    date: formatExpiryDate(expiresAt),
  }
}

// Every temporary stack on a snapshot, soonest expiry first.
export function expiringStacks(stacks, nowMs = Date.now()) {
  return (stacks || [])
    .map((stack) => ({ stack, info: expiryProgress(stack, nowMs) }))
    .filter((entry) => entry.info)
    .sort((a, b) => a.info.expiresAt - b.info.expiresAt)
}

export function stackIsTemporary(stack) {
  return Number(stack?.expires_at) > 0
}
