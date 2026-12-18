// Panel persistence lives in IndexedDB. localStorage is reserved for exactly
// two durable bootstrap values: the panel private key and the configured
// rabta relay list. Everything else (nodes, theme, locale, drafts, emails,
// command sequence, relay sync metadata) goes through this key-value store.
import { MAX_PERSISTED_AGE_MS } from './persistence.js'

export const PANEL_DB_NAME = 'yantr-panel'
export const PANEL_STORE_NAME = 'kv'
const PANEL_DB_VERSION = 1

export const IDENTITY_KEY = 'yantr-identity'
export const RELAY_KEY = 'yantr-relay'
export const ALLOWED_LOCAL_STORAGE_KEYS = Object.freeze([IDENTITY_KEY, RELAY_KEY])

// Fallback used when IndexedDB is unavailable (private mode, tests). Keeps the
// same record shape so TTL behavior is identical.
const memory = new Map()
let dbPromise = null

function openPanelDb() {
  if (typeof indexedDB === 'undefined') return Promise.resolve(null)
  if (!dbPromise) {
    dbPromise = new Promise((resolve) => {
      let request
      try {
        request = indexedDB.open(PANEL_DB_NAME, PANEL_DB_VERSION)
      } catch {
        resolve(null)
        return
      }
      request.onupgradeneeded = () => {
        const db = request.result
        if (!db.objectStoreNames.contains(PANEL_STORE_NAME)) {
          db.createObjectStore(PANEL_STORE_NAME, { keyPath: 'key' })
        }
      }
      request.onsuccess = () => resolve(request.result)
      request.onerror = () => resolve(null)
      request.onblocked = () => resolve(null)
    })
  }
  return dbPromise
}

function isExpiredRecord(record, now) {
  return !!record?.expiresAt && record.expiresAt <= now
}

function makeRecord(key, value, options = {}) {
  const now = options.now ?? Date.now()
  const ttlMs = Math.min(Number(options.ttlMs) || 0, MAX_PERSISTED_AGE_MS)
  return {
    key,
    value,
    savedAt: now,
    expiresAt: ttlMs > 0 ? now + ttlMs : 0,
  }
}

async function readRecord(key) {
  const db = await openPanelDb()
  if (!db) return memory.get(key) || null
  const record = await new Promise((resolve) => {
    try {
      const tx = db.transaction(PANEL_STORE_NAME, 'readonly')
      const request = tx.objectStore(PANEL_STORE_NAME).get(key)
      request.onsuccess = () => resolve(request.result || null)
      request.onerror = () => resolve(null)
    } catch {
      resolve(null)
    }
  })
  return record || memory.get(key) || null
}

async function writeRecord(record) {
  const db = await openPanelDb()
  if (!db) {
    memory.set(record.key, record)
    return
  }
  const ok = await new Promise((resolve) => {
    try {
      const tx = db.transaction(PANEL_STORE_NAME, 'readwrite')
      tx.objectStore(PANEL_STORE_NAME).put(record)
      tx.oncomplete = () => resolve(true)
      tx.onerror = () => resolve(false)
      tx.onabort = () => resolve(false)
    } catch {
      resolve(false)
    }
  })
  if (ok) memory.delete(record.key)
  else memory.set(record.key, record)
}

async function removeRecord(key) {
  memory.delete(key)
  const db = await openPanelDb()
  if (!db) return
  await new Promise((resolve) => {
    try {
      const tx = db.transaction(PANEL_STORE_NAME, 'readwrite')
      tx.objectStore(PANEL_STORE_NAME).delete(key)
      tx.oncomplete = () => resolve()
      tx.onerror = () => resolve()
      tx.onabort = () => resolve()
    } catch {
      resolve()
    }
  })
}

export async function kvGet(key, now = Date.now()) {
  const record = await readRecord(key)
  if (!record) return null
  if (isExpiredRecord(record, now)) {
    await removeRecord(key)
    return null
  }
  return record.value ?? null
}

export async function kvSet(key, value, options = {}) {
  await writeRecord(makeRecord(key, value, options))
}

export async function kvDelete(key) {
  await removeRecord(key)
}

export async function pruneExpiredKv(now = Date.now()) {
  for (const [key, record] of memory) {
    if (isExpiredRecord(record, now)) memory.delete(key)
  }
  const db = await openPanelDb()
  if (!db) return
  const records = await new Promise((resolve) => {
    try {
      const tx = db.transaction(PANEL_STORE_NAME, 'readonly')
      const request = tx.objectStore(PANEL_STORE_NAME).getAll()
      request.onsuccess = () => resolve(request.result || [])
      request.onerror = () => resolve([])
    } catch {
      resolve([])
    }
  })
  for (const record of records) {
    if (isExpiredRecord(record, now)) await removeRecord(record.key)
  }
}

// localStorage must contain only the identity and relay list. Drop any other
// yantr* keys left by older builds or previous features, and clear yantr*
// sessionStorage keys.
export function enforceLocalStorageAllowlist() {
  try {
    const remove = []
    for (let i = 0; i < localStorage.length; i++) {
      const key = localStorage.key(i)
      if (key && key.startsWith('yantr') && !ALLOWED_LOCAL_STORAGE_KEYS.includes(key)) {
        remove.push(key)
      }
    }
    for (const key of remove) localStorage.removeItem(key)
  } catch {}
  try {
    if (typeof sessionStorage === 'undefined') return
    const remove = []
    for (let i = 0; i < sessionStorage.length; i++) {
      const key = sessionStorage.key(i)
      if (key && key.startsWith('yantr')) remove.push(key)
    }
    for (const key of remove) sessionStorage.removeItem(key)
  } catch {}
}

// One-time migration of keys older builds kept in Web Storage. Values are
// copied into the panel IndexedDB before the legacy keys are removed, so a
// single localStorage allowlist (identity + relay list) can be enforced.
export async function migrateLegacyStorage(now = Date.now()) {
  const legacyLocal = [
    'yantr-machines',
    'yantr-selected-machine',
    'yantr-relay-rev',
    'yantr-relay-discovery',
    'yantr-ignored-nodes',
    'yantr-theme',
    'yantr-locale',
    'yantr.logs.prefs',
  ]
  const entries = []
  try {
    for (let i = 0; i < localStorage.length; i++) {
      const key = localStorage.key(i)
      if (!key || !key.startsWith('yantr')) continue
      if (ALLOWED_LOCAL_STORAGE_KEYS.includes(key)) continue
      const raw = localStorage.getItem(key)
      if (raw === null) continue
      entries.push({ key, raw, timed: key.startsWith('yantr-access-email:') })
    }
  } catch {}
  for (const { key, raw, timed } of entries) {
    const value = legacyLocal.includes(key) ? decodeLegacyValue(key, raw) : raw
    if (value !== null && value !== undefined) {
      await kvSet(key, value, timed ? { now, ttlMs: MAX_PERSISTED_AGE_MS } : { now })
    }
    try {
      localStorage.removeItem(key)
    } catch {}
  }
  const sessionEntries = []
  try {
    if (typeof sessionStorage !== 'undefined') {
      for (let i = 0; i < sessionStorage.length; i++) {
        const key = sessionStorage.key(i)
        if (!key || !key.startsWith('yantr')) continue
        const raw = sessionStorage.getItem(key)
        if (raw !== null) sessionEntries.push({ key, raw })
      }
    }
  } catch {}
  for (const { key, raw } of sessionEntries) {
    await kvSet(key, raw, { now, ttlMs: MAX_PERSISTED_AGE_MS })
    try {
      sessionStorage.removeItem(key)
    } catch {}
  }
  enforceLocalStorageAllowlist()
}

function decodeLegacyValue(key, raw) {
  try {
    if (key === 'yantr-machines' || key === 'yantr-ignored-nodes' || key === 'yantr.logs.prefs') {
      return JSON.parse(raw)
    }
  } catch {
    return null
  }
  return raw
}

// Test-only reset for the in-memory fallback store.
export function resetPanelMemoryStore() {
  memory.clear()
}
