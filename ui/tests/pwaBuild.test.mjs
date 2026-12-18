import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  BUILD_ID_TOKEN,
  deriveBuildId,
  renderServiceWorker,
} from '../pwa-build.js'
import {
  isYantrCacheName,
  isYantrDatabaseName,
  purgeCachedAppState,
} from '../src/lib/appReset.js'

const swSource = readFileSync(new URL('../src/sw.js', import.meta.url), 'utf8')

test('deriveBuildId is a stable 16-char hex stamp over all inputs', () => {
  const inputs = { swSource: 'const x = 1', version: '0.0.0', buildTime: '2026-01-01T00:00:00.000Z' }
  const first = deriveBuildId(inputs)
  assert.match(first, /^[0-9a-f]{16}$/)
  assert.equal(deriveBuildId(inputs), first)
  assert.notEqual(deriveBuildId({ ...inputs, swSource: 'const x = 2' }), first)
  assert.notEqual(deriveBuildId({ ...inputs, version: '0.0.1' }), first)
  assert.notEqual(deriveBuildId({ ...inputs, buildTime: '2026-01-02T00:00:00.000Z' }), first)
})

test('renderServiceWorker replaces every token and rejects a missing one', () => {
  const template = `// ${BUILD_ID_TOKEN}\nconst a = "${BUILD_ID_TOKEN}"\n`
  assert.equal(renderServiceWorker(template, 'abc123'), '// abc123\nconst a = "abc123"\n')
  assert.throws(() => renderServiceWorker('// no token here', 'abc123'), /__BUILD_ID__/)
})

test('the shipped service worker carries the stamp token and never touches localStorage', () => {
  assert.ok(swSource.includes(BUILD_ID_TOKEN))
  const code = swSource.replace(/\/\/.*$/gm, '')
  assert.equal(/\blocalStorage\b/.test(code), false)
  // Relay and API responses are live data: only same-origin static assets and
  // navigations may be cached.
  assert.ok(swSource.includes('url.origin !== self.location.origin'))
})

test('cache and database name predicates only match the yantr namespace', () => {
  assert.equal(isYantrCacheName('yantr-app-1'), true)
  assert.equal(isYantrCacheName('gupt-app-1'), false)
  assert.equal(isYantrCacheName(null), false)
  assert.equal(isYantrDatabaseName('yantr-cache'), true)
  assert.equal(isYantrDatabaseName('gupt_vault_v1'), false)
  assert.equal(isYantrDatabaseName(undefined), false)
})

test('purgeCachedAppState clears session, yantr caches and yantr databases but keeps localStorage', async () => {
  const saved = {
    sessionStorage: globalThis.sessionStorage,
    caches: globalThis.caches,
    indexedDB: globalThis.indexedDB,
    localStorage: globalThis.localStorage,
  }
  let sessionCleared = false
  const deletedCaches = []
  const deletedDbs = []
  const localState = { 'yantr-identity': 'keep-me' }

  globalThis.sessionStorage = {
    clear() {
      sessionCleared = true
    },
  }
  globalThis.caches = {
    async keys() {
      return ['yantr-app-old', 'yantr-extra', 'other-app-cache']
    },
    async delete(key) {
      deletedCaches.push(key)
      return true
    },
  }
  globalThis.indexedDB = {
    async databases() {
      return [{ name: 'yantr-cache' }, { name: 'yantr-panel' }, { name: 'other-db' }]
    },
    deleteDatabase(name) {
      deletedDbs.push(name)
      const request = {}
      queueMicrotask(() => request.onsuccess?.())
      return request
    },
  }
  globalThis.localStorage = {
    getItem: (key) => localState[key] ?? null,
    setItem: (key, value) => {
      localState[key] = value
    },
    removeItem: (key) => {
      delete localState[key]
    },
    clear() {
      throw new Error('localStorage must not be cleared')
    },
  }

  try {
    await purgeCachedAppState()
    assert.equal(sessionCleared, true)
    assert.deepEqual(deletedCaches.sort(), ['yantr-app-old', 'yantr-extra'])
    assert.deepEqual(deletedDbs, ['yantr-cache'])
    assert.deepEqual(localState, { 'yantr-identity': 'keep-me' })
  } finally {
    globalThis.sessionStorage = saved.sessionStorage
    globalThis.caches = saved.caches
    globalThis.indexedDB = saved.indexedDB
    globalThis.localStorage = saved.localStorage
  }
})
