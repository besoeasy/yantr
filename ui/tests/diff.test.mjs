import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  compactDiff,
  diffEnv,
  diffLines,
  diffSummary,
  envRowsToMap,
  previewStackDiff,
} from '../src/lib/diff.js'

test('diffLines marks unchanged, added and removed lines in order', () => {
  const rows = diffLines('a\nb\nc\n', 'a\nB\nc\nd\n')
  assert.deepEqual(
    rows.map((r) => [r.type, r.text]),
    [
      ['same', 'a'],
      ['remove', 'b'],
      ['add', 'B'],
      ['same', 'c'],
      ['add', 'd'],
      ['same', ''],
    ],
  )
  assert.equal(rows.find((r) => r.type === 'remove').oldLine, 2)
  assert.equal(rows.find((r) => r.type === 'add' && r.text === 'B').newLine, 2)
})

test('diffLines handles identical and empty inputs', () => {
  assert.equal(diffLines('', '').length, 0)
  const same = diffLines('x\ny', 'x\ny')
  assert.equal(same.length, 2)
  assert.ok(same.every((r) => r.type === 'same'))
  const added = diffLines('', 'one\ntwo')
  assert.deepEqual(
    added.map((r) => r.type),
    ['add', 'add'],
  )
})

test('diffEnv reports added, removed and changed keys sorted by name', () => {
  const rows = diffEnv(
    { B: 'old', C: 'gone', SAME: 'x' },
    { A: 'new', B: 'new', SAME: 'x' },
  )
  assert.deepEqual(rows, [
    { key: 'A', before: '', after: 'new', status: 'added' },
    { key: 'B', before: 'old', after: 'new', status: 'changed' },
    { key: 'C', before: 'gone', after: '', status: 'removed' },
  ])
})

test('previewStackDiff summarizes compose and env changes', () => {
  const rows = [
    { key: 'B', value: '2' },
    { key: '', value: '' },
  ]
  assert.deepEqual(envRowsToMap(rows), { B: '2' })
  const diff = previewStackDiff({
    baseCompose: 'services:\n  web:\n    image: nginx:1',
    compose: 'services:\n  web:\n    image: nginx:2',
    baseEnv: { A: '1' },
    env: { A: '1', B: '2' },
  })
  assert.equal(diff.hasChanges, true)
  assert.equal(diff.composeAdded, 1)
  assert.equal(diff.composeRemoved, 1)
  assert.equal(diff.env.length, 1)
  assert.equal(diffSummary(diff), 'compose +1 -1 · 1 env change')

  const clean = previewStackDiff({
    baseCompose: 'services: {}',
    compose: 'services: {}',
    baseEnv: { A: '1' },
    env: { A: '1' },
  })
  assert.equal(clean.hasChanges, false)
  assert.equal(diffSummary(clean), 'No changes')
})

test('compactDiff keeps changes with context and inserts gap markers', () => {
  const rows = diffLines(
    Array.from({ length: 20 }, (_, i) => `line ${i}`).join('\n'),
    Array.from({ length: 20 }, (_, i) => (i === 10 ? 'changed' : `line ${i}`)).join('\n'),
  )
  const compact = compactDiff(rows, 2)
  assert.equal(compact[0].type, 'gap')
  assert.ok(compact.some((r) => r.type === 'remove' && r.text === 'line 10'))
  assert.ok(compact.some((r) => r.type === 'add' && r.text === 'changed'))
  assert.equal(compact[compact.length - 1].type, 'gap')
  assert.ok(!compact.some((r) => r.type === 'same' && r.text === 'line 0'))
})
