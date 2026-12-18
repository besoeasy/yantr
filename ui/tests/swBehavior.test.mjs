import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import vm from 'node:vm'
import { deriveBuildId, renderServiceWorker } from '../pwa-build.js'

const swTemplate = readFileSync(new URL('../src/sw.js', import.meta.url), 'utf8')
const BASE = 'https://panel.test/yantr/'

function keyOf(request) {
  return typeof request === 'string' ? new URL(request, BASE).href : request.url
}

class FakeCache {
  constructor() {
    this.entries = new Map()
  }
  async put(request, response) {
    this.entries.set(keyOf(request), response)
  }
  async match(request) {
    return this.entries.get(keyOf(request))
  }
  async add(request) {
    this.entries.set(keyOf(request), new Response('shell', { status: 200 }))
  }
  async keys() {
    return [...this.entries.keys()]
  }
  async delete(request) {
    return this.entries.delete(keyOf(request))
  }
}

class FakeCaches {
  constructor(names = []) {
    this.store = new Map(names.map((name) => [name, new FakeCache()]))
  }
  async keys() {
    return [...this.store.keys()]
  }
  async open(name) {
    if (!this.store.has(name)) this.store.set(name, new FakeCache())
    return this.store.get(name)
  }
  async delete(name) {
    return this.store.delete(name)
  }
}

function request(url, extra = {}) {
  return { url, method: 'GET', mode: 'cors', headers: new Headers(), ...extra }
}

function bootWorker({ caches, fetchImpl }) {
  const listeners = {}
  const state = { skipped: false, claimed: false }
  const self = {
    location: new URL(`${BASE}sw.js`),
    registration: { scope: BASE },
    skipWaiting: async () => {
      state.skipped = true
    },
    clients: {
      claim: async () => {
        state.claimed = true
      },
    },
    addEventListener: (type, listener) => {
      listeners[type] = listener
    },
  }
  self.self = self
  const context = vm.createContext({
    self,
    caches,
    fetch: (...args) => fetchImpl(...args),
    URL,
    Response,
    Headers,
    Promise,
  })
  const buildId = deriveBuildId({ swSource: swTemplate, version: '0', buildTime: '0' })
  vm.runInContext(renderServiceWorker(swTemplate, buildId), context)

  function dispatch(type, extra = {}) {
    const waits = []
    let response
    const event = {
      waitUntil: (promise) => waits.push(promise),
      respondWith: (promise) => {
        response = promise
      },
      ...extra,
    }
    listeners[type](event)
    return {
      settle: async () => {
        await Promise.all(waits)
        return response ? await response : undefined
      },
      hasResponse: () => response !== undefined,
    }
  }

  return { dispatch, state, buildId }
}

async function installedWorker({ caches, fetchImpl }) {
  const worker = bootWorker({ caches, fetchImpl })
  await worker.dispatch('install').settle()
  return worker
}

test('install skips waiting and caches the scope shell; activate prunes own stale caches', async () => {
  const caches = new FakeCaches(['yantr-app-old', 'yantr-stale-extra', 'other-app-cache'])
  const worker = await installedWorker({ caches, fetchImpl: async () => new Response() })
  assert.equal(worker.state.skipped, true)
  const names = await caches.keys()
  const appCache = `yantr-app-${worker.buildId}`
  assert.ok(names.includes(appCache))
  const cache = await caches.open(appCache)
  assert.equal(await (await cache.match(BASE)).text(), 'shell')

  await worker.dispatch('activate').settle()
  assert.equal(worker.state.claimed, true)
  const after = await caches.keys()
  assert.deepEqual(after.sort(), [appCache, 'other-app-cache'].sort())
})

test('navigations are network-first and fall back to the cached shell offline', async () => {
  let online = true
  let fetchCalls = 0
  const caches = new FakeCaches()
  const worker = await installedWorker({
    caches,
    fetchImpl: async () => {
      fetchCalls++
      if (!online) throw new Error('offline')
      return new Response('<html>fresh</html>', { status: 200 })
    },
  })

  const nav = () => request(BASE, { mode: 'navigate' })
  const first = await worker.dispatch('fetch', { request: nav() }).settle()
  assert.equal(fetchCalls, 1)
  assert.equal(await first.text(), '<html>fresh</html>')

  online = false
  const second = await worker.dispatch('fetch', { request: nav() }).settle()
  assert.equal(fetchCalls, 2)
  assert.equal(await second.text(), '<html>fresh</html>')
})

test('same-origin static assets are cache-first and repeat reads skip the network', async () => {
  let fetchCalls = 0
  const caches = new FakeCaches()
  const worker = await installedWorker({
    caches,
    fetchImpl: async () => {
      fetchCalls++
      return new Response('console.log(1)', {
        status: 200,
        headers: { 'content-type': 'text/javascript' },
      })
    },
  })

  const asset = () => request(`${BASE}assets/index-abc.js`)
  const first = await worker.dispatch('fetch', { request: asset() }).settle()
  const second = await worker.dispatch('fetch', { request: asset() }).settle()
  assert.equal(fetchCalls, 1)
  assert.equal(await first.text(), 'console.log(1)')
  assert.equal(await second.text(), 'console.log(1)')

  const template = await worker
    .dispatch('fetch', { request: request(`${BASE}templates/index.json`) })
    .settle()
  assert.equal(fetchCalls, 2)
  assert.equal(await template.text(), 'console.log(1)')
})

test('cross-origin, API, worker-script and non-static requests are never intercepted', async () => {
  let fetchCalls = 0
  const caches = new FakeCaches()
  const worker = await installedWorker({
    caches,
    fetchImpl: async () => {
      fetchCalls++
      return new Response('live', { status: 200 })
    },
  })

  const bypassed = [
    request('https://relay.test/events/abc.json'),
    request(`${BASE}api/data.json`),
    request(`${BASE}sw.js`),
    request(`${BASE}install.sh`),
  ]
  for (const req of bypassed) {
    const result = worker.dispatch('fetch', { request: req })
    assert.equal(result.hasResponse(), false, `${req.url} should bypass the worker`)
  }
  assert.equal(fetchCalls, 0)
})

test('range requests and non-GET requests bypass the worker', async () => {
  let fetchCalls = 0
  const caches = new FakeCaches()
  const worker = await installedWorker({
    caches,
    fetchImpl: async () => {
      fetchCalls++
      return new Response('live', { status: 200 })
    },
  })

  const ranged = request(`${BASE}assets/index-abc.js`)
  ranged.headers.set('range', 'bytes=0-99')
  assert.equal(worker.dispatch('fetch', { request: ranged }).hasResponse(), false)
  assert.equal(
    worker.dispatch('fetch', { request: { ...request(`${BASE}assets/index-abc.js`), method: 'POST' } })
      .hasResponse(),
    false,
  )
  assert.equal(fetchCalls, 0)
})

test('cached assets older than 7 days are dropped and refetched', async () => {
  let fetchCalls = 0
  const caches = new FakeCaches()
  const worker = await installedWorker({
    caches,
    fetchImpl: async () => {
      fetchCalls++
      return new Response(`v${fetchCalls}`, { status: 200 })
    },
  })
  const asset = () => request(`${BASE}assets/index-old.js`)
  const first = await worker.dispatch('fetch', { request: asset() }).settle()
  assert.equal(await first.text(), 'v1')
  const cache = await caches.open(`yantr-app-${worker.buildId}`)
  const key = new URL(`${BASE}assets/index-old.js`, BASE).href
  await cache.put(
    key,
    new Response('stale', {
      status: 200,
      headers: { 'x-yantr-cached-at': String(Date.now() - 8 * 24 * 60 * 60 * 1000) },
    }),
  )
  const second = await worker.dispatch('fetch', { request: asset() }).settle()
  assert.equal(fetchCalls, 2)
  assert.equal(await second.text(), 'v2')
})
