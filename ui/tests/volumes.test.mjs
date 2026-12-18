import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  browserAuthLabel,
  backupRetentionPreview,
  backupScheduleSummary,
  browserUrl,
  validateBackupSchedule,
  validateBrowserAuth,
  validateVolumeBackup,
  volumeInUseLabel,
} from '../src/lib/volumes.js'
import { hostFor } from '../src/lib/stackPorts.js'

test('validateBrowserAuth allows open access when both fields are blank', () => {
  assert.deepEqual(validateBrowserAuth('', ''), { ok: true, error: '' })
  assert.deepEqual(validateBrowserAuth('  ', ''), { ok: true, error: '' })
  assert.deepEqual(validateBrowserAuth(undefined, undefined), { ok: true, error: '' })
})

test('validateBrowserAuth requires both fields together', () => {
  assert.equal(validateBrowserAuth('alice', '').ok, false)
  assert.equal(validateBrowserAuth('', 'secret').ok, false)
  assert.match(validateBrowserAuth('alice', '').error, /both/i)
})

test('validateBrowserAuth accepts safe credentials', () => {
  assert.deepEqual(validateBrowserAuth(' alice ', 's3cret-Pass'), { ok: true, error: '' })
  assert.deepEqual(validateBrowserAuth('a.b_c-1', 'p!ss'), {
    ok: true,
    error: '',
  })
})

test('validateBrowserAuth rejects unsafe usernames and passwords', () => {
  assert.equal(validateBrowserAuth('bad user', 'secret').ok, false)
  assert.equal(validateBrowserAuth('alice', 'has space').ok, false)
  assert.equal(validateBrowserAuth('alice', 'has@sign').ok, false)
  assert.equal(validateBrowserAuth('alice', 'has:colon').ok, false)
  assert.equal(validateBrowserAuth('alice', 'has|pipe').ok, false)
  assert.equal(validateBrowserAuth('alice', 'has,comma').ok, false)
  assert.equal(validateBrowserAuth('alice', 'x'.repeat(129)).ok, false)
})

test('browserUrl builds an http link from node host and port', () => {
  assert.equal(browserUrl('meth', 18080), 'http://meth:18080')
  assert.equal(browserUrl('fd00::1', 8080), 'http://[fd00::1]:8080')
  assert.equal(browserUrl('meth', 0), '')
  assert.equal(browserUrl('meth', 'nope'), '')
})

test('hostFor falls back to the window hostname and brackets IPv6', () => {
  assert.equal(hostFor({ host: { hostname: 'meth' } }), 'meth')
  assert.equal(hostFor({ host: { hostname: 'fd00::1' } }), '[fd00::1]')
  assert.equal(hostFor(null), 'localhost')
})

test('browserAuthLabel and volumeInUseLabel describe state', () => {
  assert.equal(browserAuthLabel({ auth: true, username: 'alice' }), 'Sign-in · alice')
  assert.equal(browserAuthLabel({ auth: false }), 'No sign-in')
  assert.equal(browserAuthLabel(null), '')

  assert.equal(volumeInUseLabel({ in_use: true, used_by: ['web', 'db'] }), 'web, db')
  assert.equal(volumeInUseLabel({ in_use: true, used_by: [] }), 'In use')
  assert.equal(volumeInUseLabel({ in_use: false }), 'Unused')
})

test('validateVolumeBackup checks names and backup paths', () => {
  assert.deepEqual(
    validateVolumeBackup({ volume: 'app_data', path: '/data/backups/volumes/app.tar.gz' }),
    { ok: true, error: '' },
  )
  assert.equal(validateVolumeBackup({ volume: '', path: '/tmp/a.tar.gz' }).ok, false)
  assert.equal(validateVolumeBackup({ volume: '../evil', path: '/tmp/a.tar.gz' }).ok, false)
  assert.equal(validateVolumeBackup({ volume: 'app_data', path: '  ' }).ok, false)
})

test('validateBackupSchedule bounds interval and retention', () => {
  assert.deepEqual(validateBackupSchedule({ interval_hours: 24, retention: 5 }), {
    ok: true,
    error: '',
  })
  assert.equal(validateBackupSchedule({ interval_hours: 0, retention: 5 }).ok, false)
  assert.equal(validateBackupSchedule({ interval_hours: 1.5, retention: 5 }).ok, false)
  assert.equal(validateBackupSchedule({ interval_hours: 24, retention: 0 }).ok, false)
  assert.equal(validateBackupSchedule({ interval_hours: 24, retention: 101 }).ok, false)
})

test('backupScheduleSummary describes enabled schedules', () => {
  assert.equal(backupScheduleSummary({ enabled: true, interval_hours: 12, retention: 3 }), 'Every 12h · keep 3')
  assert.equal(backupScheduleSummary({ enabled: false, interval_hours: 12, retention: 3 }), '')
  assert.equal(backupScheduleSummary(null), '')
})

test('backupRetentionPreview reports kept and pruned archive counts', () => {
  const backups = [{ file: 'a' }, { file: 'b' }, { file: 'c' }, { file: 'd' }]
  assert.deepEqual(backupRetentionPreview(backups, 2), { existing: 4, keep: 2, prune: 2 })
  assert.deepEqual(backupRetentionPreview(backups, 10), { existing: 4, keep: 4, prune: 0 })
  assert.deepEqual(backupRetentionPreview([], 5), { existing: 0, keep: 0, prune: 0 })
  assert.deepEqual(backupRetentionPreview(null, 0), { existing: 0, keep: 0, prune: 0 })
  assert.deepEqual(backupRetentionPreview(backups, 0), { existing: 4, keep: 1, prune: 3 })
})
