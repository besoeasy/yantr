import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  DEFAULT_RELAY,
  DEFAULT_RELAYS,
  buildInstallCommand,
  effectiveRelay,
} from '../src/lib/relay.js'

test('default relay list includes both hosted relays', () => {
  assert.deepEqual(DEFAULT_RELAYS, ['https://rabta.space', 'https://rabta.yantr.org'])
  assert.equal(DEFAULT_RELAY, 'https://rabta.space,https://rabta.yantr.org')
})

test('effectiveRelay falls back to the hosted relay list', () => {
  assert.equal(effectiveRelay(null), DEFAULT_RELAY)
  assert.equal(effectiveRelay(undefined), DEFAULT_RELAY)
})

test('effectiveRelay honors a saved relay list, including an explicit clear', () => {
  assert.equal(effectiveRelay('https://my.relay,https://other.relay'), 'https://my.relay,https://other.relay')
  assert.equal(effectiveRelay(''), '')
})

test('buildInstallCommand passes the relay list as BOOTSTRAP_NODES', () => {
  assert.equal(
    buildInstallCommand('abcd', 'https://rabta.space/,https://rabta.yantr.org'),
    'curl -fsSL https://raw.githubusercontent.com/besoeasy/yantr/main/install.sh | PUBLIC_KEY=abcd BOOTSTRAP_NODES="https://rabta.space,https://rabta.yantr.org" bash',
  )
  assert.equal(
    buildInstallCommand('abcd', ''),
    'curl -fsSL https://raw.githubusercontent.com/besoeasy/yantr/main/install.sh | PUBLIC_KEY=abcd bash',
  )
})
