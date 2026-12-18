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

async function listDatabases() {
  try {
    const databases = (await indexedDB.databases?.()) || []
    return databases.map((entry) => entry?.name).filter(isYantrDatabaseName)
  } catch {
    // Firefox throws here. No panel database exists today, so there is
    // nothing to miss; future databases would need a registry fallback.
    return []
  }
}

/**
 * Clear everything disposable before loading a new build: sessionStorage,
 * every `yantr-*` Cache Storage entry and every `yantr*` IndexedDB database.
 *
 * localStorage is deliberately untouched. It holds the panel's durable state
 * (identity keypair, node list, relay list and revision, hidden nodes, theme,
 * locale), and a service-worker update must never sign the user out or forget
 * their nodes. The caller reloads afterwards.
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
