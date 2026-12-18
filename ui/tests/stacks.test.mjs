import { test } from 'node:test'
import assert from 'node:assert/strict'
import { findMachineForStack, stackPath } from '../src/lib/stacks.js'

test('stackPath builds a top-level route and encodes the id', () => {
  assert.equal(stackPath('dufs'), '/stacks/dufs')
  assert.equal(stackPath('my stack'), '/stacks/my%20stack')
  assert.equal(stackPath(''), '/nodes')
  assert.equal(stackPath(null), '/nodes')
})

test('findMachineForStack resolves the node reporting the stack', () => {
  const machines = [
    { id: 'm1', publicKey: 'k1' },
    { id: 'm2', publicKey: 'k2' },
  ]
  const snapshots = {
    k1: { stacks: [{ id: 'nginx' }] },
    k2: { stacks: [{ id: 'dufs' }, { id: 'nginx' }] },
  }
  assert.equal(findMachineForStack(machines, snapshots, 'dufs').id, 'm2')
  // Duplicate slug: the currently selected node wins.
  assert.equal(findMachineForStack(machines, snapshots, 'nginx', 'm1').id, 'm1')
  assert.equal(findMachineForStack(machines, snapshots, 'nginx', 'm2').id, 'm2')
  assert.equal(findMachineForStack(machines, snapshots, 'missing'), null)
  assert.equal(findMachineForStack([], snapshots, 'dufs'), null)
})
