import test from 'node:test'
import assert from 'node:assert/strict'
import {
  DAY_MS,
  STALE_IMAGE_MS,
  imageStatus,
  parseBuildTimestamp,
} from '../src/lib/buildInfo.js'

test('parseBuildTimestamp understands release, unix and ISO stamps', () => {
  assert.equal(parseBuildTimestamp('20261219021100'), Date.UTC(2026, 11, 19, 2, 11, 0))
  assert.equal(parseBuildTimestamp(1766110260), 1766110260000)
  assert.equal(parseBuildTimestamp('1766110260'), 1766110260000)
  assert.equal(parseBuildTimestamp(1766110260000), 1766110260000)
  assert.equal(parseBuildTimestamp('2026-12-19T02:11:00Z'), Date.UTC(2026, 11, 19, 2, 11, 0))
  assert.equal(parseBuildTimestamp('dev'), 0)
  assert.equal(parseBuildTimestamp(''), 0)
  assert.equal(parseBuildTimestamp(null), 0)
  assert.equal(parseBuildTimestamp(undefined), 0)
})

test('imageStatus flags stale images after two days', () => {
  const built = Date.UTC(2026, 11, 17, 0, 0, 0)
  assert.equal(imageStatus(built / 1000, built + STALE_IMAGE_MS - 1000, 0).level, 'ok')
  const stale = imageStatus(built / 1000, built + STALE_IMAGE_MS + 1000, 0)
  assert.equal(stale.level, 'stale')
  assert.equal(stale.days, 2)
})

test('imageStatus marks a node outdated only when panel drift exceeds two days', () => {
  const built = Date.UTC(2026, 11, 18, 0, 0, 0)
  // Within 2 days of drift: not outdated yet.
  assert.equal(imageStatus(built / 1000, built + DAY_MS, built + 2 * 60 * 60 * 1000).level, 'ok')
  assert.equal(imageStatus(built / 1000, built + DAY_MS, built + 2 * DAY_MS).level, 'ok')
  // Drifted past 2 days: outdated.
  const panel = built + 2 * DAY_MS + 1000
  assert.equal(imageStatus(built / 1000, built + DAY_MS, panel).level, 'outdated')
})

test('imageStatus reports unknown for unstamped builds', () => {
  assert.equal(imageStatus(0, Date.now(), Date.now()).level, 'unknown')
  assert.equal(imageStatus(undefined, Date.now(), Date.now()).level, 'unknown')
})
