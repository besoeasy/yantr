import { test } from 'node:test'
import assert from 'node:assert/strict'
import { containerPath, stackFilesPath, stackPath } from '../src/lib/stacks.js'

test('stackPath builds a node-nested route and encodes both ids', () => {
  assert.equal(stackPath('m1', 'dufs'), '/nodes/m1/stacks/dufs')
  assert.equal(stackPath('node 1', 'my stack'), '/nodes/node%201/stacks/my%20stack')
  assert.equal(stackPath('m1', ''), '/nodes/m1')
  assert.equal(stackPath('', 'dufs'), '/nodes')
  assert.equal(stackPath(null, null), '/nodes')
})

test('stackFilesPath appends /files to a valid stack route', () => {
  assert.equal(stackFilesPath('m1', 'dufs'), '/nodes/m1/stacks/dufs/files')
  assert.equal(stackFilesPath('m1', ''), '/nodes/m1')
  assert.equal(stackFilesPath('', 'dufs'), '/nodes')
})

test('containerPath builds a node-nested container route and encodes both ids', () => {
  assert.equal(containerPath('m1', 'abc123'), '/nodes/m1/containers/abc123')
  assert.equal(containerPath('node 1', 'id/with space'), '/nodes/node%201/containers/id%2Fwith%20space')
  assert.equal(containerPath('m1', ''), '/nodes/m1/containers')
  assert.equal(containerPath('', 'abc123'), '/nodes')
  assert.equal(containerPath(null, null), '/nodes')
})
