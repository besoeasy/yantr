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
  assert.deepEqual(ids, ['go-nodes', 'go-settings', 'theme'])
  assert.equal(commands.find((c) => c.id === 'theme').label, 'Switch to dark theme')
  assert.equal(
    buildCommands({ theme: 'dark' }).find((c) => c.id === 'theme').label,
    'Switch to light theme',
  )
})

test('buildCommands adds node pages per machine', () => {
  const commands = buildCommands({ machines, theme: 'light' })
  const node = commands.find((c) => c.id === 'node-abc12345-storage')
  assert.equal(node.to, '/nodes/abc12345/storage')
  assert.equal(node.group, 'Nodes')
  assert.equal(commands.filter((c) => c.group === 'Templates').length, 0)
  assert.equal(commands.length, 3 + machines.length * 5)
})

test('filterCommands ranks label prefix matches before hints', () => {
  const commands = buildCommands({ machines })
  assert.equal(filterCommands(commands, '').length, commands.length)
  const results = filterCommands(commands, 'CON')
  assert.equal(results[0].label, 'meth · Containers')
  const byHint = filterCommands(commands, 'backups')
  assert.deepEqual(byHint.map((c) => c.id), ['node-abc12345-storage', 'node-def67890-storage'])
  assert.deepEqual(filterCommands(commands, 'nothing-here'), [])
  assert.equal(filterCommands(commands, '  ').length, commands.length)
})
