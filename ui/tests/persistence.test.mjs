import test from 'node:test'
import assert from 'node:assert/strict'
import {
  MAX_PERSISTED_AGE_MS,
  isStale,
} from '../src/lib/persistence.js'
import {
  ALLOWED_LOCAL_STORAGE_KEYS,
  enforceLocalStorageAllowlist,
  kvDelete,
  kvGet,
  kvSet,
  migrateLegacyStorage,
  pruneExpiredKv,
  resetPanelMemoryStore,
} from '../src/lib/idb.js'

test('stale checks cap disposable data at 7 days', () => {
  const now = 1_800_000_000_000
  assert.equal(MAX_PERSISTED_AGE_MS, 7 * 24 * 60 * 60 * 1000)
  assert.equal(isStale(now, now), false)
  assert.equal(isStale(now, now + MAX_PERSISTED_AGE_MS), false)
  assert.equal(isStale(now, now + MAX_PERSISTED_AGE_MS + 1), true)
  assert.equal(isStale(0, now), false)
})

test('IndexedDB kv records expire after their TTL and prune removes them', async () => {
  resetPanelMemoryStore()
  const now = 1_800_000_000_000
  await kvSet('timed', 'value', { now, ttlMs: MAX_PERSISTED_AGE_MS })
  assert.equal(await kvGet('timed', now + MAX_PERSISTED_AGE_MS - 1), 'value')
  assert.equal(await kvGet('timed', now + MAX_PERSISTED_AGE_MS + 1), null)
  await kvSet('old', 'x', { now, ttlMs: MAX_PERSISTED_AGE_MS })
  await kvSet('fresh', 'y', { now })
  await pruneExpiredKv(now + MAX_PERSISTED_AGE_MS + 1)
  assert.equal(await kvGet('old', now + MAX_PERSISTED_AGE_MS + 1), null)
  assert.equal(await kvGet('fresh', now + MAX_PERSISTED_AGE_MS + 1), 'y')
  await kvDelete('fresh')
  assert.equal(await kvGet('fresh', now), null)
})

test('TTL requests longer than 7 days are clamped', async () => {
  resetPanelMemoryStore()
  const now = 1_800_000_000_000
  await kvSet('long', 'value', { now, ttlMs: 365 * 24 * 60 * 60 * 1000 })
  assert.equal(await kvGet('long', now + MAX_PERSISTED_AGE_MS + 1), null)
})

test('localStorage allowlist keeps only identity and relay keys', () => {
  const saved = globalThis.localStorage
  const store = new Map([
    ['yantr-identity', '{"key":1}'],
    ['yantr-relay', 'https://relay.example'],
    ['yantr-machines', '[]'],
    ['yantr-theme', 'dark'],
    ['other-key', 'keep'],
  ])
  globalThis.localStorage = {
    get length() {
      return store.size
    },
    key: (i) => [...store.keys()][i] ?? null,
    getItem: (key) => store.get(key) ?? null,
    removeItem: (key) => store.delete(key),
    setItem: (key, value) => store.set(key, value),
  }
  try {
    enforceLocalStorageAllowlist()
    assert.deepEqual([...store.keys()].sort(), [...ALLOWED_LOCAL_STORAGE_KEYS, 'other-key'].sort())
  } finally {
    globalThis.localStorage = saved
  }
})

test('legacy localStorage data migrates into IndexedDB before removal', async () => {
  resetPanelMemoryStore()
  const savedLocal = globalThis.localStorage
  const savedSession = globalThis.sessionStorage
  const local = new Map([
    ['yantr-identity', '{"key":1}'],
    ['yantr-relay', 'https://relay.example'],
    ['yantr-machines', JSON.stringify([{ id: 'm1' }])],
    ['yantr-theme', 'dark'],
    ['yantr-access-email:m1', 'user@example.com'],
  ])
  const session = new Map([['yantr.env.m1.grafana', 'A=1']])
  const makeStorage = (map) => ({
    get length() {
      return map.size
    },
    key: (i) => [...map.keys()][i] ?? null,
    getItem: (key) => map.get(key) ?? null,
    setItem: (key, value) => map.set(key, value),
    removeItem: (key) => map.delete(key),
    clear: () => map.clear(),
  })
  globalThis.localStorage = makeStorage(local)
  globalThis.sessionStorage = makeStorage(session)
  const now = 1_800_000_000_000
  try {
    await migrateLegacyStorage(now)
    assert.deepEqual([...local.keys()].sort(), ['yantr-identity', 'yantr-relay'])
    assert.equal(session.size, 0)
    assert.deepEqual(await kvGet('yantr-machines', now), [{ id: 'm1' }])
    assert.equal(await kvGet('yantr-theme', now), 'dark')
    assert.equal(await kvGet('yantr-access-email:m1', now), 'user@example.com')
    assert.equal(await kvGet('yantr.env.m1.grafana', now), 'A=1')
  } finally {
    globalThis.localStorage = savedLocal
    globalThis.sessionStorage = savedSession
  }
})
