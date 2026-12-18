import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  deployDestination,
  envDraftKey,
  envToText,
  generateEnv,
  generateSecret,
  loadEnvDraft,
  mergeEnvText,
  parseEnv,
  peekEnv,
  saveEnvDraft,
  secretEntropyBits,
  secretStrength,
} from '../src/lib/deploy.js'

test('parses KEY=VALUE env lines and ignores comments and blanks', () => {
  const env = parseEnv(`
    # comment
    TZ=UTC

    GREETING=hello=world
    EMPTY=
  `)
  assert.deepEqual(env, { TZ: 'UTC', GREETING: 'hello=world', EMPTY: '' })
})

test('rejects malformed env lines', () => {
  assert.throws(() => parseEnv('NO_EQUALS'), /Invalid env line: NO_EQUALS/)
  assert.throws(() => parseEnv('=value'), /Invalid env line: =value/)
})

test('peekEnv previews valid lines and skips malformed ones', () => {
  assert.deepEqual(peekEnv('A=1\nNOT A LINE\n# c\nB=x=y\n'), { A: '1', B: 'x=y' })
  assert.deepEqual(peekEnv(''), {})
})

test('generates secrets using the requested length and charset', () => {
  const alnum = generateSecret({ length: 20, charset: 'alnum' })
  assert.match(alnum, /^[A-Za-z0-9]{20}$/)
  const hex = generateSecret({ length: 32, charset: 'hex' })
  assert.match(hex, /^[0-9a-f]{32}$/)
  assert.notEqual(generateSecret({ length: 20, charset: 'alnum' }), alnum)
})

test('generates env values and formats KEY=VALUE lines', () => {
  const env = generateEnv({
    DUFS_PASSWORD: { length: 20, charset: 'alnum' },
    TOKEN: { length: 8, charset: 'numeric' },
  })
  assert.match(env.DUFS_PASSWORD, /^[A-Za-z0-9]{20}$/)
  assert.match(env.TOKEN, /^[0-9]{8}$/)
  const text = envToText(env)
  assert.deepEqual(parseEnv(text), env)
})

test('regenerating env keeps custom lines and replaces generated keys in place', () => {
  const text = mergeEnvText('# mine\nTZ=UTC\nDUFS_PASSWORD=old\n\n', {
    DUFS_PASSWORD: 'new-password',
  })
  assert.equal(text, '# mine\nTZ=UTC\nDUFS_PASSWORD=new-password')
  assert.equal(mergeEnvText('', {}), '')
  // Missing keys are appended after the existing lines.
  assert.equal(mergeEnvText('TZ=UTC', { API_KEY: 'abc' }), 'TZ=UTC\n\nAPI_KEY=abc')
})

test('generated secrets never collide and report their strength', () => {
  const generators = {
    A: { length: 20, charset: 'alnum' },
    B: { length: 20, charset: 'alnum' },
    C: { length: 20, charset: 'alnum' },
  }
  for (let run = 0; run < 5; run++) {
    const env = generateEnv(generators)
    assert.equal(new Set(Object.values(env)).size, 3)
  }
  assert.ok(secretEntropyBits({ length: 32, charset: 'hex' }) >= 128)
  assert.equal(secretStrength({ length: 32, charset: 'hex' }), 'strong')
  assert.equal(secretStrength({ length: 8, charset: 'numeric' }), 'weak')
  assert.equal(secretStrength({ length: 12, charset: 'alnum' }), 'fair')
})

test('env drafts round-trip through storage and clear when empty', () => {
  const store = new Map()
  const storage = {
    getItem: (key) => store.get(key) ?? null,
    setItem: (key, value) => store.set(key, value),
    removeItem: (key) => store.delete(key),
  }
  const now = 1_800_000_000_000
  const key = envDraftKey('machine-1', 'grafana')
  assert.equal(key, 'yantr.env.machine-1.grafana')
  assert.equal(loadEnvDraft(storage, key), '')
  saveEnvDraft(storage, key, 'GF_SECURITY_ADMIN_PASSWORD=secret')
  assert.equal(loadEnvDraft(storage, key), 'GF_SECURITY_ADMIN_PASSWORD=secret')
  saveEnvDraft(storage, key, '')
  assert.equal(loadEnvDraft(storage, key), '')
  // Drafts expire after 7 days.
  const day = 24 * 60 * 60 * 1000
  saveEnvDraft(storage, key, 'X=1', now)
  assert.equal(loadEnvDraft(storage, key, now + 7 * day), 'X=1')
  assert.equal(loadEnvDraft(storage, key, now + 7 * day + 1), '')
  assert.equal(storage.getItem(key), null)
  // A storage that throws (private mode) degrades to no draft.
  const broken = {
    getItem: () => {
      throw new Error('blocked')
    },
    setItem: () => {
      throw new Error('blocked')
    },
    removeItem: () => {
      throw new Error('blocked')
    },
  }
  assert.equal(loadEnvDraft(broken, key), '')
  assert.doesNotThrow(() => saveEnvDraft(broken, key, 'X=1'))
})

test('lands on the new stack page after a successful deploy', () => {
  assert.equal(
    deployDestination('machine-1', { id: 'nginx' }),
    '/stacks/nginx?deployed=1',
  )
  assert.equal(deployDestination('machine-1', null), '/nodes/machine-1')
  assert.equal(deployDestination('', { id: 'nginx' }), '/nodes')
})

import { lintEnvEntries, lintEnvText } from '../src/lib/deploy.js'

test('lintEnvEntries flags duplicate, invalid and lowercase keys', () => {
  const result = lintEnvEntries([
    { key: 'TZ', value: 'UTC' },
    { key: 'TZ', value: 'GMT' },
    { key: 'bad key', value: '1' },
    { key: 'lower', value: '1' },
    { key: ' ', value: ' ' },
    { key: 'EMPTY', value: '' },
  ])
  const messages = result.issues.map((i) => `${i.severity}:${i.message}`)
  assert.ok(messages.some((m) => m.startsWith('error:') && /Duplicate variable “TZ”/.test(m)))
  assert.ok(messages.some((m) => m.startsWith('error:') && /not a valid variable name/.test(m)))
  assert.ok(messages.some((m) => m.startsWith('warning:') && /usually uppercase: LOWER/.test(m)))
  assert.equal(result.ok, false)
  assert.ok(result.issues.every((i) => i.line >= 1))
})

test('lintEnvText reports malformed lines and missing generated secrets', () => {
  const result = lintEnvText('# comment\nTZ=UTC\nNOT A LINE\nFOO=bar', {
    generators: { FOO: { length: 8, charset: 'alnum' }, API_KEY: { length: 8, charset: 'alnum' } },
  })
  const messages = result.issues.map((i) => `${i.line}:${i.severity}:${i.message}`)
  assert.ok(messages.some((m) => m.startsWith('3:error:') && /Expected KEY=VALUE/.test(m)))
  assert.ok(messages.some((m) => m.includes('warning:Generated variable API_KEY is not set.')))
  assert.equal(result.errors, 1)

  const emptySecret = lintEnvText('API_KEY=', { generators: { API_KEY: { length: 8, charset: 'alnum' } } })
  assert.ok(emptySecret.issues.some((i) => i.severity === 'warning' && /API_KEY is empty/.test(i.message)))
})
