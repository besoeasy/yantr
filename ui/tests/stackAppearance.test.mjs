import test from 'node:test'
import assert from 'node:assert/strict'
import { stackAppearance } from '../src/lib/stackAppearance.js'

const catalog = [
  { slug: 'actual-budget', name: 'Actual Budget', icon: 'gauge' },
  { slug: 'nginx', name: 'Nginx', icon: 'globe' },
]

test('matches bundled templates by stack id prefix or display name', () => {
  const byId = stackAppearance({ id: 'actual-budget-k2m9', metadata: { name: 'Budget' } }, catalog)
  assert.equal(byId.icon, 'gauge')
  assert.equal(byId.matched, true)

  const byName = stackAppearance({ id: 'custom-1234', metadata: { name: 'nginx' } }, catalog)
  assert.equal(byName.icon, 'globe')
  assert.equal(byName.matched, true)
})

test('keeps a stable hue for custom stacks and falls back to no icon', () => {
  const a = stackAppearance({ id: 'notes-abc1', metadata: { name: 'Notes' } }, catalog)
  const sameName = stackAppearance({ id: 'notes-xyz9', metadata: { name: 'Notes' } }, catalog)
  const other = stackAppearance({ id: 'photos-abc1', metadata: { name: 'Photos' } }, catalog)
  // Same name keeps the same color even when the id suffix changes.
  assert.equal(a.icon, '')
  assert.equal(a.matched, false)
  assert.equal(sameName.hue, a.hue)
  assert.notEqual(other.hue, a.hue)
  assert.ok(a.hue >= 0 && a.hue <= 360)
  assert.doesNotThrow(() => stackAppearance(null))
})
