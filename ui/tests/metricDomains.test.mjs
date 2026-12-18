import test from 'node:test'
import assert from 'node:assert/strict'
import { METRIC_DOMAINS, METRIC_DOMAIN_IDS, metricDomain } from '../src/lib/metricDomains.js'
import { metricFacts } from '../src/lib/metricFacts.js'

test('metric domains are unique and resolvable', () => {
  assert.equal(new Set(METRIC_DOMAIN_IDS).size, METRIC_DOMAINS.length)
  for (const domain of METRIC_DOMAINS) {
    assert.equal(metricDomain(domain.id)?.id, domain.id)
    assert.ok(domain.title)
    assert.ok(domain.icon)
  }
  assert.equal(metricDomain('nope'), null)
})

test('metric facts summarize a snapshot and stay empty without data', () => {
  const t = (key) => key
  const snapshot = {
    host: {
      mem_total_kb: 16 * 1024 * 1024,
      mem_available_kb: 8 * 1024 * 1024,
      cached_kb: 2 * 1024 * 1024,
      swap_total_kb: 4 * 1024 * 1024,
      swap_used_kb: 1024 * 1024,
    },
  }
  const memory = metricFacts('memory', { snapshot, samples: [], t })
  assert.deepEqual(memory.map((fact) => fact.key), ['used', 'available', 'cached', 'swap'])
  assert.ok(memory[0].value.endsWith('%'))
  assert.ok(memory[0].note.includes('/'))
  assert.deepEqual(metricFacts('pressure', { snapshot, samples: [], t }), [])
})
