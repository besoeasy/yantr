import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  MAX_TTL_HOURS,
  clampTTL,
  effectiveTunnelStatus,
  isValidEmail,
  portKey,
  remainingLabel,
  retryLabel,
  loadAccessEmail,
  saveAccessEmail,
  shareablePorts,
} from '../src/lib/access.js'

const NOW = 1_800_000_000_000 // ms

function proxy(overrides = {}) {
  return {
    stack_id: 'demo',
    service: 'web',
    container_port: 3000,
    upstream_port: 20000,
    public_url: 'https://demo-tunnel.trycloudflare.com',
    status: 'active',
    error: '',
    enabled_at: Math.floor(NOW / 1000) - 3600,
    expires_at: Math.floor(NOW / 1000) + 5 * 3600,
    ...overrides,
  }
}

test('validates emails for the tunnel PIN', () => {
  assert.equal(isValidEmail('user@example.com'), true)
  assert.equal(isValidEmail('  user@example.com  '), true)
  assert.equal(isValidEmail('not-an-email'), false)
  assert.equal(isValidEmail('user@'), false)
  assert.equal(isValidEmail(''), false)
  assert.equal(isValidEmail(null), false)
})

test('clamps TTL to the 6h maximum', () => {
  assert.equal(MAX_TTL_HOURS, 6)
  assert.equal(clampTTL(1), 1)
  assert.equal(clampTTL(3), 3)
  assert.equal(clampTTL(6), 6)
  assert.equal(clampTTL(24), 6)
  assert.equal(clampTTL(0), 1)
  assert.equal(clampTTL('x'), 1)
})

test('effective status derives expiry from the clock', () => {
  assert.equal(effectiveTunnelStatus(proxy(), NOW), 'active')
  assert.equal(effectiveTunnelStatus(proxy({ status: 'starting' }), NOW), 'starting')
  const past = proxy({ expires_at: Math.floor(NOW / 1000) - 1 })
  assert.equal(effectiveTunnelStatus(past, NOW), 'expired')
  assert.equal(effectiveTunnelStatus(null, NOW), '')
})

test('formats remaining time', () => {
  assert.equal(remainingLabel(proxy(), NOW), '5h left')
  assert.equal(
    remainingLabel(proxy({ expires_at: Math.floor(NOW / 1000) + 90 * 60 }), NOW),
    '1h 30m left',
  )
  assert.equal(
    remainingLabel(proxy({ expires_at: Math.floor(NOW / 1000) + 12 * 60 }), NOW),
    '12m left',
  )
  assert.equal(
    remainingLabel(proxy({ expires_at: Math.floor(NOW / 1000) - 5 }), NOW),
    'Expired',
  )
})

test('only metadata web ports are shareable', () => {
  const ports = [
    { source: 'metadata', protocol: 'HTTP', service: 'web', containerPort: 3000 },
    { source: 'metadata', protocol: 'HTTPS', service: 'web', containerPort: 443 },
    { source: 'metadata', protocol: 'TCP', service: 'web', containerPort: 9000 },
    { source: 'container', protocol: 'HTTP', service: 'web', containerPort: 8080 },
  ]
  const shareable = shareablePorts(ports)
  assert.equal(shareable.length, 2)
  assert.equal(portKey(shareable[0]), 'web:3000')
})

test('formats the next tunnel retry', () => {
  const in90s = proxy({ status: 'error', retry_at: Math.floor(NOW / 1000) + 90 })
  assert.equal(retryLabel(in90s, NOW), '1m 30s')
  assert.equal(retryLabel(proxy({ retry_at: Math.floor(NOW / 1000) + 45 }), NOW), '45s')
  assert.equal(retryLabel(proxy({ retry_at: Math.floor(NOW / 1000) + 120 }), NOW), '2m')
  assert.equal(retryLabel(proxy({ retry_at: Math.floor(NOW / 1000) - 10 }), NOW), '0s')
  assert.equal(retryLabel(proxy(), NOW), '')
  assert.equal(retryLabel(null, NOW), '')
})

test('remembered tunnel emails expire after 7 days', () => {
  const store = new Map()
  const storage = {
    getItem: (key) => store.get(key) ?? null,
    setItem: (key, value) => store.set(key, value),
    removeItem: (key) => store.delete(key),
  }
  const day = 24 * 60 * 60 * 1000
  saveAccessEmail(storage, 'm1', 'user@example.com', NOW)
  assert.equal(loadAccessEmail(storage, 'm1', NOW + 6 * day), 'user@example.com')
  assert.equal(loadAccessEmail(storage, 'm1', NOW + 7 * day + 1), '')
  assert.equal(store.size, 0)
})
