import { test } from 'node:test'
import assert from 'node:assert/strict'
import { DEFAULT_RELAY, effectiveRelay } from '../src/lib/relay.js'

test('effectiveRelay falls back to the hosted relay', () => {
  assert.equal(effectiveRelay(null, ''), DEFAULT_RELAY)
  assert.equal(effectiveRelay(null, '  '), DEFAULT_RELAY)
})

test('effectiveRelay prefers VITE_RABTA over the default', () => {
  assert.equal(effectiveRelay(null, ' https://relay.example '), 'https://relay.example')
})

test('effectiveRelay honors a saved relay, including an explicit clear', () => {
  assert.equal(effectiveRelay('https://my.relay', ''), 'https://my.relay')
  assert.equal(effectiveRelay('', 'https://relay.example'), '')
})
