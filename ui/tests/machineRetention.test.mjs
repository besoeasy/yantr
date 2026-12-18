import test from 'node:test'
import assert from 'node:assert/strict'
import {
  isExpired,
  lastActivityAt,
  OFFLINE_RETENTION_MS,
} from '../src/lib/machineRetention.js'

const now = 1_800_000_000_000
const day = 24 * 60 * 60 * 1000

test('a node seen inside the window stays on the list', () => {
  assert.equal(isExpired({ lastSeen: now - 29 * day }, now), false)
})

test('a node quiet past the window is expired', () => {
  assert.equal(isExpired({ lastSeen: now - OFFLINE_RETENTION_MS - 1 }, now), true)
})

test('the boundary itself is not expired', () => {
  assert.equal(isExpired({ lastSeen: now - OFFLINE_RETENTION_MS }, now), false)
})

test('a node that never checked in expires from its add time', () => {
  assert.equal(isExpired({ addedAt: now - 31 * day, lastSeen: 0 }, now), true)
  assert.equal(isExpired({ addedAt: now - day, lastSeen: 0 }, now), false)
})

test('a persisted summary keeps a node alive between polls', () => {
  const machine = { lastSeen: 0, addedAt: now - 60 * day, summary: { at: now - day } }
  assert.equal(lastActivityAt(machine), now - day)
  assert.equal(isExpired(machine, now), false)
})

test('an entry with no timestamps is never expired', () => {
  assert.equal(isExpired({}, now), false)
  assert.equal(isExpired(null, now), false)
})

test('the retention window is 30 days', () => {
  assert.equal(OFFLINE_RETENTION_MS, 30 * day)
})
