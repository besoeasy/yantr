import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { parse } from 'yaml'
import { stackAppearance } from '../src/lib/stackAppearance.js'

const catalog = [
  { slug: 'actual-budget', name: 'Actual Budget' },
  { slug: 'nginx', name: 'Nginx' },
]

test('matches bundled templates by stack id prefix or display name', () => {
  const byId = stackAppearance({ id: 'actual-budget-k2m9', metadata: { name: 'Budget' } }, catalog)
  assert.equal(byId.matched, true)

  const byName = stackAppearance({ id: 'custom-1234', metadata: { name: 'nginx' } }, catalog)
  assert.equal(byName.matched, true)
})

test('keeps a stable hue for custom stacks', () => {
  const a = stackAppearance({ id: 'notes-abc1', metadata: { name: 'Notes' } }, catalog)
  const sameName = stackAppearance({ id: 'notes-xyz9', metadata: { name: 'Notes' } }, catalog)
  const other = stackAppearance({ id: 'photos-abc1', metadata: { name: 'Photos' } }, catalog)
  // Same name keeps the same color even when the id suffix changes.
  assert.equal(a.matched, false)
  assert.equal(sameName.hue, a.hue)
  assert.notEqual(other.hue, a.hue)
  assert.ok(a.hue >= 0 && a.hue <= 360)
  assert.doesNotThrow(() => stackAppearance(null))
})

test('matches the bundled catalog for template-deployed stacks', () => {
  const files = JSON.parse(
    readFileSync(new URL('../public/templates/index.json', import.meta.url), 'utf8'),
  )
  const bundled = files.map((file) => {
    const doc = parse(readFileSync(new URL(`../public/templates/${file}`, import.meta.url), 'utf8'))
    return { slug: file.replace(/\.yml$/, ''), name: doc['x-yantr']?.name || '' }
  })
  const cases = [
    { id: 'actual-budget-x1', metadata: { name: 'Actual Budget' } },
    { id: 'uptime-kuma-k9', metadata: { name: 'Uptime Kuma' } },
    { id: 'nginx-k2m9', metadata: { name: 'Nginx' } },
    { id: 'immich-a1', metadata: { name: 'Immich' } },
    { id: 'custom-9x', metadata: { name: 'Paperless-ngx' } },
  ]
  for (const stack of cases) {
    const result = stackAppearance(stack, bundled)
    assert.equal(result.matched, true, stack.id)
  }
})
