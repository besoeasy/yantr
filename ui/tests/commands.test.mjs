import { test } from 'node:test'
import assert from 'node:assert/strict'
import { buildCommands, filterCommands } from '../src/lib/commands.js'

const machines = [
  { id: 'abc12345', name: 'meth' },
  { id: 'def67890', name: 'studio' },
]

test('buildCommands always offers navigation and the theme action', () => {
  const commands = buildCommands({ theme: 'light' })
  const ids = commands.map((c) => c.id)
  assert.deepEqual(ids, ['go-nodes', 'go-add-node', 'go-settings', 'theme'])
  assert.equal(commands.find((c) => c.id === 'go-add-node').to, '/nodes/add')
  assert.equal(commands.find((c) => c.id === 'theme').label, 'Switch to dark theme')
  assert.equal(
    buildCommands({ theme: 'dark' }).find((c) => c.id === 'theme').label,
    'Switch to light theme',
  )
})

test('buildCommands uses translations when t is provided', () => {
  const t = (key) =>
    ({
      'app.nodes': 'Nodos',
      'app.installNode': 'Instalar un nodo',
      'app.switchToDark': 'Cambiar al tema oscuro',
      'palette.groups.goTo': 'Ir a',
      'nodePage.tabStorage': 'Almacenamiento',
    })[key] || key
  const commands = buildCommands({ machines, theme: 'light', t })
  const add = commands.find((c) => c.id === 'go-add-node')
  assert.equal(add.label, 'Instalar un nodo')
  assert.equal(add.group, 'Ir a')
  const storage = commands.find((c) => c.id === 'node-abc12345-storage')
  assert.equal(storage.label, 'meth · Almacenamiento')
})

test('buildCommands adds node pages per machine', () => {
  const commands = buildCommands({ machines, theme: 'light' })
  const node = commands.find((c) => c.id === 'node-abc12345-storage')
  assert.equal(node.to, '/nodes/abc12345/storage')
  assert.equal(node.group, 'Nodes')
  assert.equal(commands.filter((c) => c.group === 'Templates').length, 0)

  const cpu = commands.find((c) => c.id === 'node-abc12345-metric-cpu')
  assert.equal(cpu.to, '/nodes/abc12345/metrics/cpu')
  assert.equal(cpu.group, 'Nodes')
  const host = commands.find((c) => c.id === 'node-def67890-metric-host')
  assert.equal(host.to, '/nodes/def67890/metrics/host')

  const stacks = commands.find((c) => c.id === 'node-abc12345-stacks')
  assert.equal(stacks.to, '/nodes/abc12345/stacks')
  const containers = commands.find((c) => c.id === 'node-abc12345-containers')
  assert.equal(containers.to, '/nodes/abc12345/containers')

  // 4 global + per-node: overview/stacks/containers/storage/sharing/deploy + 10 metric pages.
  assert.equal(commands.length, 4 + machines.length * 16)
})

test('filterCommands ranks label prefix matches before hints', () => {
  const commands = buildCommands({ machines })
  assert.equal(filterCommands(commands, '').length, commands.length)
  const results = filterCommands(commands, 'meth')
  assert.equal(results[0].id, 'node-abc12345')
  const byHint = filterCommands(commands, 'backups')
  assert.deepEqual(byHint.map((c) => c.id), ['node-abc12345-storage', 'node-def67890-storage'])
  assert.deepEqual(filterCommands(commands, 'nothing-here'), [])
  assert.equal(filterCommands(commands, '  ').length, commands.length)
})
