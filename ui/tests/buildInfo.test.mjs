import test from 'node:test'
import assert from 'node:assert/strict'
import {
  DAY_MS,
  STALE_IMAGE_MS,
  compareVersions,
  imageStatus,
  parseBuildTimestamp,
  parseVersion,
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

test('parseVersion accepts numeric release versions and rejects dev labels', () => {
  assert.deepEqual(parseVersion('1.2612.300'), [1, 2612, 300])
  assert.deepEqual(parseVersion(' v2.0.1 '), [2, 0, 1])
  assert.deepEqual(parseVersion('1.2'), [1, 2])
  assert.equal(parseVersion('dev'), null)
  assert.equal(parseVersion('1.2612.300-rc1'), null)
  assert.equal(parseVersion(''), null)
  assert.equal(parseVersion(null), null)
})

test('compareVersions orders X.YYMM.Z segments numerically', () => {
  assert.equal(compareVersions('1.2612.300', '1.2612.300'), 0)
  assert.equal(compareVersions('1.2612.300', '1.2612.200'), 1)
  assert.equal(compareVersions('1.2612.200', '1.2612.300'), -1)
  assert.equal(compareVersions('1.2612.300', '1.2613.0'), -1)
  assert.equal(compareVersions('2.0.0', '1.2612.9999'), 1)
  assert.equal(compareVersions('1.2612', '1.2612.0'), 0)
  assert.equal(compareVersions('dev', '1.2612.300'), null)
  assert.equal(compareVersions('1.2612.300', ''), null)
})

test('imageStatus flags stale images after two days', () => {
  const built = Date.UTC(2026, 11, 17, 0, 0, 0)
  const version = '1.2612.100'
  assert.equal(
    imageStatus({
      version,
      buildTime: built / 1000,
      now: built + STALE_IMAGE_MS - 1000,
      panel: version,
    }).level,
    'ok',
  )
  const stale = imageStatus({
    version,
    buildTime: built / 1000,
    now: built + STALE_IMAGE_MS + 1000,
    panel: version,
  })
  assert.equal(stale.level, 'stale')
  assert.equal(stale.days, 2)
})

test('imageStatus marks a node outdated when the panel release is newer', () => {
  const now = Date.UTC(2026, 11, 19, 0, 0, 0)
  const buildTime = now - DAY_MS
  assert.equal(
    imageStatus({ version: '1.2612.300', buildTime, now, panel: '1.2612.300' }).level,
    'ok',
  )
  assert.equal(
    imageStatus({ version: '1.2612.300', buildTime, now, panel: '1.2612.200' }).level,
    'ok',
  )
  const outdated = imageStatus({
    version: '1.2612.200',
    buildTime,
    now,
    panel: '1.2612.300',
  })
  assert.equal(outdated.level, 'outdated')
  assert.equal(outdated.outdated, true)
})

test('imageStatus reports unknown when it has no stamp and no comparable version', () => {
  const now = Date.now()
  assert.equal(imageStatus({ version: '', buildTime: 0, now, panel: '1.2612.300' }).level, 'unknown')
  assert.equal(imageStatus({ version: 'dev', buildTime: 0, now, panel: 'dev' }).level, 'unknown')
  assert.equal(
    imageStatus({ version: undefined, buildTime: undefined, now, panel: '1.2612.300' }).level,
    'unknown',
  )
})
