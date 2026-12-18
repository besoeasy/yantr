import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { setI18nBridge } from '../src/i18n/translate.js'
import { compactDuration, timeAgo } from '../src/lib/time.js'
import { expiryLabel, expiryTierLabel } from '../src/lib/expiry.js'
import { remainingLabel, retryLabel } from '../src/lib/access.js'
import { formatUptime } from '../src/lib/machineMetrics.js'

function flatten(object, prefix = '', out = {}) {
  for (const [key, value] of Object.entries(object || {})) {
    const path = prefix ? `${prefix}.${key}` : key
    if (value && typeof value === 'object' && !Array.isArray(value)) flatten(value, path, out)
    else out[path] = value
  }
  return out
}

function useCatalog(locale) {
  const raw = readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8')
  const catalog = flatten(JSON.parse(raw))
  setI18nBridge({
    t: (key, params = {}) =>
      String(catalog[key] ?? key).replace(/\{(\w+)\}/g, (_, name) => String(params[name] ?? '')),
    locale: () => locale,
  })
}

const NOW = 1_800_000_000_000

test('relative times and compact durations follow the active locale', () => {
  try {
    useCatalog('de')
    assert.equal(timeAgo(NOW - 2000, NOW), 'gerade eben')
    assert.equal(timeAgo(NOW - 42_000, NOW), 'vor 42s')
    assert.equal(timeAgo(NOW - 5 * 60_000, NOW), 'vor 5m')
    assert.equal(timeAgo(NOW - 3 * 3600_000, NOW), 'vor 3h')
    assert.equal(timeAgo(NOW - 4 * 86400_000, NOW), 'vor 4d')
    assert.equal(timeAgo(0, NOW), 'nie')
    assert.equal(compactDuration(45 * 60_000), '45m')
    assert.equal(compactDuration((2 * 60 + 10) * 60_000), '2h 10m')

    useCatalog('zh')
    assert.equal(timeAgo(NOW - 3 * 86400_000, NOW), '3天前')
    assert.equal(compactDuration(45 * 60_000), '45分')
    assert.equal(compactDuration((2 * 60 + 10) * 60_000), '2小时 10分')
    assert.equal(compactDuration(0), '0分')

    useCatalog('ja')
    assert.equal(timeAgo(NOW - 5 * 60_000, NOW), '5分前')
    assert.equal(compactDuration(3 * 86400_000), '3日')
    assert.equal(formatUptime(90061), '1日 1時間')
  } finally {
    setI18nBridge(null)
  }
})

test('formatted helper output returns to English once the bridge is gone', () => {
  assert.equal(timeAgo(NOW - 3 * 86400_000, NOW), '3d ago')
  assert.equal(compactDuration((3 * 24 + 4) * 3_600_000), '3d 4h')
  assert.equal(formatUptime(90061), '1d 1h')
})

test('expiry, remaining and retry labels follow the active locale', () => {
  try {
    useCatalog('de')
    assert.equal(expiryLabel(NOW / 1000 + 7200, NOW), 'noch 2h')
    assert.equal(expiryLabel(NOW / 1000 - 1, NOW), 'Abgelaufen')
    assert.equal(expiryTierLabel(6), '6 Stunden')
    assert.equal(retryLabel({ retry_at: NOW / 1000 + 90 }, NOW), '1m 30s')

    useCatalog('es')
    assert.equal(expiryTierLabel(72), '3 días')
    const proxy = { expires_at: Math.floor(NOW / 1000) + 5 * 3600, status: 'active' }
    assert.equal(remainingLabel(proxy, NOW), 'quedan 5h')
    const expires = { expires_at: Math.floor(NOW / 1000) + 90 * 60, status: 'active' }
    assert.equal(remainingLabel(expires, NOW), 'quedan 1h 30m')
    assert.equal(
      remainingLabel({ expires_at: Math.floor(NOW / 1000) - 5 }, NOW),
      'Venció',
    )

    useCatalog('ja')
    assert.equal(retryLabel({ retry_at: NOW / 1000 + 45 }, NOW), '45秒')
    assert.equal(
      remainingLabel({ expires_at: Math.floor(NOW / 1000) + 12 * 60, status: 'active' }, NOW),
      '残り 12分',
    )
  } finally {
    setI18nBridge(null)
  }
})
