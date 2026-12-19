import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  deployDestination,
  ensureEnvPlaceholders,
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
import { resetPanelMemoryStore } from '../src/lib/idb.js'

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
  const sym = generateSecret({ length: 64, charset: 'alnum_symbols' })
  assert.doesNotMatch(sym, /[$#@:?=&%/[\]{}\s'"]/)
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

test('env drafts round-trip through IndexedDB and expire after 7 days', async () => {
  resetPanelMemoryStore()
  const now = 1_800_000_000_000
  const key = envDraftKey('machine-1', 'grafana')
  assert.equal(key, 'yantr.env.machine-1.grafana')
  assert.equal(await loadEnvDraft(key, now), '')
  await saveEnvDraft(key, 'GF_SECURITY_ADMIN_PASSWORD=secret', now)
  assert.equal(await loadEnvDraft(key, now), 'GF_SECURITY_ADMIN_PASSWORD=secret')
  await saveEnvDraft(key, '', now)
  assert.equal(await loadEnvDraft(key, now), '')
  const day = 24 * 60 * 60 * 1000
  await saveEnvDraft(key, 'X=1', now)
  assert.equal(await loadEnvDraft(key, now + 7 * day - 1), 'X=1')
  assert.equal(await loadEnvDraft(key, now + 7 * day + 1), '')
  assert.equal(await loadEnvDraft(key, now + 7 * day + 1), '')
})

test('lands on the new stack page after a successful deploy', () => {
  assert.equal(
    deployDestination('machine-1', { id: 'nginx' }),
    '/nodes/machine-1/stacks/nginx?deployed=1',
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

test('ensureEnvPlaceholders appends missing required keys without overwriting existing values', () => {
  assert.equal(ensureEnvPlaceholders('', ['TUNNEL_TOKEN', 'TUNNEL_TOKEN']), 'TUNNEL_TOKEN=')
  assert.equal(
    ensureEnvPlaceholders('# comment\nTUNNEL_TOKEN=abc123\n', ['TUNNEL_TOKEN', 'KAESO_PUBLIC_URL']),
    '# comment\nTUNNEL_TOKEN=abc123\n\nKAESO_PUBLIC_URL=',
  )
  assert.equal(ensureEnvPlaceholders('A=1', []), 'A=1')
})

test('lintEnvText warns when required manual variables are missing or empty', () => {
  const missing = lintEnvText('TZ=UTC', { required: ['TUNNEL_TOKEN'] })
  assert.ok(missing.issues.some((i) => i.severity === 'warning' && /Required variable TUNNEL_TOKEN is not set/.test(i.message)))

  const empty = lintEnvText('TUNNEL_TOKEN=', { required: ['TUNNEL_TOKEN'] })
  assert.ok(empty.issues.some((i) => i.line === 1 && i.severity === 'warning' && /TUNNEL_TOKEN is empty/.test(i.message)))

  const both = lintEnvText('', {
    generators: { API_KEY: { length: 8, charset: 'alnum' } },
    required: ['API_KEY', 'TUNNEL_TOKEN'],
  })
  assert.equal(both.issues.filter((i) => i.key === 'API_KEY').length, 1)
  assert.equal(both.issues.filter((i) => i.key === 'TUNNEL_TOKEN').length, 1)

  const ok = lintEnvText('TUNNEL_TOKEN=secret', { required: ['TUNNEL_TOKEN'] })
  assert.equal(ok.warnings, 0)
  assert.equal(ok.errors, 0)
})
