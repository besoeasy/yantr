import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  DEFAULT_EXPIRY_HOURS,
  EXPIRY_TIERS,
  expiryLabel,
  expiryPreview,
  expiryProgress,
  expiringStacks,
  formatDuration,
} from '../src/lib/expiry.js'

test('expiry tiers cover 1 hour through 30 days and default to 24 hours', () => {
  assert.deepEqual(
    EXPIRY_TIERS.map((tier) => tier.hours),
    [1, 6, 12, 24, 72, 168, 336, 720],
  )
  assert.equal(DEFAULT_EXPIRY_HOURS, 24)
})

test('formatDuration reads as a compact countdown', () => {
  assert.equal(formatDuration(0), '0m')
  assert.equal(formatDuration(45 * 60000), '45m')
  assert.equal(formatDuration(60 * 60000), '1h')
  assert.equal(formatDuration((2 * 60 + 10) * 60000), '2h 10m')
  assert.equal(formatDuration((3 * 24 + 4) * 60000 * 60), '3d 4h')
  assert.equal(formatDuration(2 * 24 * 3600000), '2d')
})

test('expiryLabel and expiryPreview describe the deadline', () => {
  const now = Date.UTC(2026, 11, 18, 12, 0, 0)
  assert.equal(expiryLabel(0, now), '')
  assert.equal(expiryLabel(now / 1000 - 1, now), 'Expired')
  assert.equal(expiryLabel(now / 1000 + 7200, now), '2h left')
  const preview = expiryPreview(6, now)
  assert.equal(preview.hours, 6)
  assert.equal(preview.expiresAt, Math.floor(now / 1000) + 6 * 3600)
  assert.equal(preview.relative, '6h')
  assert.ok(preview.date.length > 0)
})

test('expiryProgress marks urgency and drains the bar over the lifetime', () => {
  const now = 1_800_000_000_000
  const base = {
    id: 'demo-abc',
    created_at: now / 1000 - 3600,
  }
  const normal = expiryProgress({ ...base, expires_at: now / 1000 + 24 * 3600 }, now)
  assert.equal(normal.expired, false)
  assert.equal(normal.tone, 'normal')
  assert.ok(normal.pct > 90 && normal.pct <= 100)

  const soon = expiryProgress({ ...base, expires_at: now / 1000 + 4 * 3600 }, now)
  assert.equal(soon.tone, 'soon')

  const critical = expiryProgress({ ...base, expires_at: now / 1000 + 1800 }, now)
  assert.equal(critical.tone, 'critical')
  assert.equal(critical.duration, '30m')

  const expired = expiryProgress({ ...base, expires_at: now / 1000 - 1 }, now)
  assert.equal(expired.expired, true)
  assert.equal(expired.tone, 'expired')
  assert.equal(expired.pct, 0)
  assert.equal(expiryProgress({ id: 'permanent' }, now), null)
})

test('expiringStacks sorts soonest first and skips permanent stacks', () => {
  const now = 1_800_000_000_000
  const stacks = [
    { id: 'later', expires_at: now / 1000 + 86400, created_at: now / 1000 - 60 },
    { id: 'perm' },
    { id: 'sooner', expires_at: now / 1000 + 3600, created_at: now / 1000 - 60 },
  ]
  const entries = expiringStacks(stacks, now)
  assert.deepEqual(
    entries.map((entry) => entry.stack.id),
    ['sooner', 'later'],
  )
})
