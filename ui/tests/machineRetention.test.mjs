import test from 'node:test'
import assert from 'node:assert/strict'
import {
  isExpired,
  lastActivityAt,
  OFFLINE_RETENTION_MS,
  pruneIgnoredEntries,
} from '../src/lib/machineRetention.js'
import { MAX_PERSISTED_AGE_MS } from '../src/lib/persistence.js'

const now = 1_800_000_000_000
const day = 24 * 60 * 60 * 1000

test('a node seen inside the window stays on the list', () => {
  assert.equal(isExpired({ lastSeen: now - 6 * day }, now), false)
})

test('a node quiet past the window is expired', () => {
  assert.equal(isExpired({ lastSeen: now - OFFLINE_RETENTION_MS - 1 }, now), true)
})

test('the boundary itself is not expired', () => {
  assert.equal(isExpired({ lastSeen: now - OFFLINE_RETENTION_MS }, now), false)
})

test('a node that never checked in expires from its add time', () => {
  assert.equal(isExpired({ addedAt: now - 8 * day, lastSeen: 0 }, now), true)
  assert.equal(isExpired({ addedAt: now - day, lastSeen: 0 }, now), false)
})

test('a persisted summary keeps a node alive between polls', () => {
  const machine = { lastSeen: 0, addedAt: now - 20 * day, summary: { at: now - day } }
  assert.equal(lastActivityAt(machine), now - day)
  assert.equal(isExpired(machine, now), false)
})

test('an entry with no timestamps is never expired', () => {
  assert.equal(isExpired({}, now), false)
  assert.equal(isExpired(null, now), false)
})

test('the retention window is capped at 7 days', () => {
  assert.equal(OFFLINE_RETENTION_MS, 7 * day)
  assert.equal(MAX_PERSISTED_AGE_MS, 7 * day)
})

test('hidden node records expire after the 7-day cap', () => {
  const entries = [
    { key: 'a', removedAt: now - 6 * day },
    { key: 'b', removedAt: now - 8 * day },
    { key: 'c', removedAt: 0, lastSeen: now - day },
    { key: 'd', removedAt: 0, lastSeen: 0 },
  ]
  assert.deepEqual(
    pruneIgnoredEntries(entries, now).map((entry) => entry.key),
    ['a', 'c'],
  )
})
