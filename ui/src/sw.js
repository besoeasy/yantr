// Hand-rolled service worker. The build stamps __BUILD_ID__ (see pwa-build.js)
// so every deploy ships different bytes and the browser installs it as an
// update; main.js then purges cached state and reloads.
//
// Only the shell and same-origin static assets are cached. Relay and API
// responses are live node data and are never stored here — the panel's
// durable state lives in localStorage (identity + relays) and IndexedDB, and
// this worker never touches either.

const BUILD_ID = '__BUILD_ID__'
const CACHE_PREFIX = 'yantr-'
const APP_CACHE = `${CACHE_PREFIX}app-${BUILD_ID}`

// Hashed build output never changes under the same name, so a cache-first
// read can never go stale. The purge on every worker update clears the rest.
const MAX_STATIC_ENTRIES = 400
const MAX_ENTRY_BYTES = 8 * 1024 * 1024
// Nothing in Cache Storage may live forever either: cached entries expire
// after 7 days even when no new build is deployed.
const CACHE_TTL_MS = 7 * 24 * 60 * 60 * 1000
const CACHED_AT_HEADER = 'x-yantr-cached-at'
const STATIC_ASSET_RE = /\.(?:js|css|svg|png|ico|woff2?|json|yml|yaml)$/i

self.addEventListener('install', (event) => {
  event.waitUntil(
    (async () => {
      await self.skipWaiting()
      try {
        const cache = await caches.open(APP_CACHE)
        await cache.add(self.registration.scope)
      } catch {
        // The shell fills in on the first navigation instead.
      }
    })(),
  )
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      const keys = await caches.keys()
      await Promise.all(
        keys
          .filter((key) => key.startsWith(CACHE_PREFIX) && key !== APP_CACHE)
          .map((key) => caches.delete(key)),
      )
      const cache = await caches.open(APP_CACHE)
      await pruneExpiredCache(cache)
      await self.clients.claim()
    })(),
  )
})

function isExpiredResponse(response, now = Date.now()) {
  const at = Number(response?.headers?.get?.(CACHED_AT_HEADER)) || 0
  return at > 0 && now - at > CACHE_TTL_MS
}

function stampResponse(response, now = Date.now()) {
  const headers = new Headers(response.headers)
  headers.set(CACHED_AT_HEADER, String(now))
  return new Response(response.body, {
    status: response.status,
    statusText: response.statusText,
    headers,
  })
}

async function pruneExpiredCache(cache, now = Date.now()) {
  const keys = await cache.keys()
  for (const key of keys) {
    const response = await cache.match(key)
    if (response && isExpiredResponse(response, now)) await cache.delete(key)
  }
}

async function trimCache(cache, maxEntries) {
  await pruneExpiredCache(cache)
  const keys = await cache.keys()
  const excess = keys.length - maxEntries
  if (excess <= 0) return
  // Insertion order is oldest first, so the first keys are the ones to drop.
  await Promise.all(keys.slice(0, excess).map((key) => cache.delete(key)))
}

async function cacheFirst(request) {
  const cache = await caches.open(APP_CACHE)
  const cached = await cache.match(request)
  if (cached && !isExpiredResponse(cached)) return cached
  if (cached) await cache.delete(request)
  const response = await fetch(request)
  if (response.status === 200) {
    try {
      const declared = Number(response.headers.get('content-length'))
      if (!(Number.isFinite(declared) && declared > MAX_ENTRY_BYTES)) {
        await cache.put(request, stampResponse(response.clone()))
        await trimCache(cache, MAX_STATIC_ENTRIES)
      }
    } catch {
      // Quota or private mode: serve the response uncached.
    }
  }
  return response
}

async function navigationResponse(request) {
  const cache = await caches.open(APP_CACHE)
  const shellKey = self.registration.scope
  try {
    const response = await fetch(request)
    if (response.status === 200) {
      try {
        await cache.put(shellKey, stampResponse(response.clone()))
      } catch {}
    }
    return response
  } catch (error) {
    const shell = await cache.match(shellKey)
    if (shell && !isExpiredResponse(shell)) return shell
    if (shell) await cache.delete(shellKey)
    throw error
  }
}

self.addEventListener('fetch', (event) => {
  const { request } = event
  if (request.method !== 'GET') return

  if (request.mode === 'navigate') {
    event.respondWith(navigationResponse(request))
    return
  }

  // Range responses are slices of a larger body; caching one under the full
  // URL would poison later full reads.
  if (request.headers.has('range')) return

  const url = new URL(request.url)
  if (url.origin !== self.location.origin) return
  // Same-origin API paths are live node data, never static assets.
  if (/(?:^|\/)api\//.test(url.pathname)) return
  // The worker script must always come from the network.
  if (url.pathname.endsWith('/sw.js')) return
  if (!STATIC_ASSET_RE.test(url.pathname)) return

  event.respondWith(cacheFirst(request))
})
