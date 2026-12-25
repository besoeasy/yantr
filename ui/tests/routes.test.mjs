import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  containerPath,
  nodeBrowsersPath,
  nodeContainersPath,
  nodeDeployPath,
  nodeMetricPath,
  nodePath,
  nodeSharingPath,
  nodeStoragePath,
  nodesPath,
  stackFilesPath,
  stackPath,
  templatesPath,
} from '../src/lib/routes.js'

test('node route builders encode ids and fall back to /nodes', () => {
  assert.equal(nodesPath(), '/nodes')
  assert.equal(nodePath('m1'), '/nodes/m1')
  assert.equal(nodePath('node 1'), '/nodes/node%201')
  assert.equal(nodePath(''), '/nodes')
  assert.equal(nodeContainersPath('m1'), '/nodes/m1/containers')
  assert.equal(nodeBrowsersPath('m1'), '/nodes/m1/browsers')
  assert.equal(nodeDeployPath('m1'), '/nodes/m1/deploy')
  assert.equal(nodeDeployPath('m1', 'actual budget'), '/nodes/m1/deploy/actual%20budget')
  assert.equal(nodeMetricPath('m1', 'cpu'), '/nodes/m1/metrics/cpu')
  assert.equal(nodeMetricPath('m1', ''), '/nodes/m1')
})

test('templates route builder returns the global catalog path', () => {
  assert.equal(templatesPath(), '/templates')
})

test('nodeStoragePath and nodeSharingPath attach valid query params', () => {
  assert.equal(nodeStoragePath('m1'), '/nodes/m1/storage')
  assert.deepEqual(nodeStoragePath('m1', 'volumes'), {
    path: '/nodes/m1/storage',
    query: { tab: 'volumes' },
  })
  assert.equal(nodeStoragePath('m1', 'other'), '/nodes/m1/storage')
  assert.equal(nodeSharingPath('m1'), '/nodes/m1/sharing')
  assert.deepEqual(nodeSharingPath('m1', 'app-1'), {
    path: '/nodes/m1/sharing',
    query: { stack: 'app-1' },
  })
})

test('stack and container builders encode ids and optional tab', () => {
  assert.equal(stackPath('m1', 'dufs'), '/nodes/m1/stacks/dufs')
  assert.equal(stackPath('node 1', 'my stack'), '/nodes/node%201/stacks/my%20stack')
  assert.equal(stackPath('m1', ''), '/nodes/m1')
  assert.equal(stackPath('', 'dufs'), '/nodes')
  assert.equal(stackFilesPath('m1', 'dufs'), '/nodes/m1/stacks/dufs/files')
  assert.equal(stackFilesPath('m1', ''), '/nodes/m1')

  assert.equal(containerPath('m1', 'abc123'), '/nodes/m1/containers/abc123')
  assert.equal(containerPath('node 1', 'id/with space'), '/nodes/node%201/containers/id%2Fwith%20space')
  assert.deepEqual(containerPath('m1', 'abc123', 'logs'), {
    path: '/nodes/m1/containers/abc123',
    query: { tab: 'logs' },
  })
  assert.equal(containerPath('m1', 'abc123', 'unknown'), '/nodes/m1/containers/abc123')
  assert.equal(containerPath('m1', ''), '/nodes/m1/containers')
  assert.equal(containerPath('', 'abc123'), '/nodes')
})
