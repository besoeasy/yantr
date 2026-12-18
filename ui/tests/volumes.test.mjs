import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  browserAuthLabel,
  browserUrl,
  validateBrowserAuth,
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
