// Cache Storage entries and IndexedDB databases this panel creates are all
// namespaced, so the purge can never reach another app on the same origin
// (GitHub Pages serves every project from one origin).
const CACHE_PREFIX = 'yantr-'
const DATABASE_PREFIX = 'yantr'

export function isYantrCacheName(name) {
  return typeof name === 'string' && name.startsWith(CACHE_PREFIX)
}

export function isYantrDatabaseName(name) {
  return typeof name === 'string' && name.startsWith(DATABASE_PREFIX)
}

function deleteDatabase(name) {
  return new Promise((resolve) => {
    let settled = false
    const finish = () => {
      if (settled) return
      settled = true
      resolve()
    }
    try {
      const request = indexedDB.deleteDatabase(name)
      request.onsuccess = finish
      request.onerror = finish
      // Another tab still holds the database open; its delete completes when
      // that connection closes, so do not block the reload waiting for it.
      request.onblocked = finish
    } catch {
      finish()
    }
  })
}

import { PANEL_DB_NAME } from './idb.js'

async function listDatabases() {
  try {
    const databases = (await indexedDB.databases?.()) || []
    return databases
      .map((entry) => entry?.name)
      .filter((name) => isYantrDatabaseName(name) && name !== PANEL_DB_NAME)
  } catch {
    // Firefox throws here. Only the panel database exists today, and it is
    // deliberately preserved, so there is nothing disposable to miss.
    return []
  }
}

/**
 * Clear everything disposable before loading a new build: sessionStorage,
 * every `yantr-*` Cache Storage entry and every disposable `yantr*` IndexedDB
 * database (the panel's own `yantr-panel` database is kept).
 *
 * localStorage is deliberately untouched. It holds only the panel identity
 * keypair and the configured relay list, and a service-worker update must
 * never sign the user out or forget their relays. The caller reloads
 * afterwards.
 */
export async function purgeCachedAppState() {
  try {
    sessionStorage.clear()
  } catch {}

  try {
    if (typeof caches !== 'undefined' && caches?.keys) {
      const keys = await caches.keys()
      await Promise.all(keys.filter(isYantrCacheName).map((key) => caches.delete(key)))
    }
  } catch {
    // Cache Storage can be restricted or disabled; nothing else depends on it.
  }

  try {
    const names = await listDatabases()
    await Promise.all(names.map(deleteDatabase))
  } catch {}
}
