import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  CMD_TTL_SECONDS,
  STACK_CMD_TTL_SECONDS,
  STATE_TTL_SECONDS,
  commandTTLSeconds,
  isReadOnlyCommand,
} from '../src/lib/rabta.js'

test('rabta TTLs stay safely above the 60s protocol minimum and match command windows', () => {
  assert.ok(CMD_TTL_SECONDS > 60)
  assert.ok(STACK_CMD_TTL_SECONDS > 10 * 60)
  assert.ok(STATE_TTL_SECONDS > 15 * 60)
  assert.equal(STATE_TTL_SECONDS, 30 * 60)
  assert.equal(commandTTLSeconds('ping'), CMD_TTL_SECONDS)
  assert.equal(commandTTLSeconds('state.get'), CMD_TTL_SECONDS)
  assert.equal(commandTTLSeconds('stack.deploy'), STACK_CMD_TTL_SECONDS)
  assert.equal(commandTTLSeconds('stack.restart'), STACK_CMD_TTL_SECONDS)
})

test('isReadOnlyCommand matches agent read-only classification', () => {
  for (const cmd of ['ping', 'state.get', 'history.get', 'container.logs', 'volumes.list', 'ports.suggest']) {
    assert.equal(isReadOnlyCommand(cmd), true, cmd)
  }
  for (const cmd of ['container.start', 'stack.deploy', 'proxy.set', 'relay.set', 'volumes.purge']) {
    assert.equal(isReadOnlyCommand(cmd), false, cmd)
  }
})
