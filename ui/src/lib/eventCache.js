// Persistent L2 cache of verified and decrypted protocol events. Only events
// that already passed signature verification and session decryption are
// stored. Callers must re-check the event digest before trusting a hit.
export const EVENT_CACHE_DB = 'yantr-event-cache'
export const EVENT_CACHE_VERSION = 1
export const EVENT_CACHE_MAX_ENTRY_BYTES = 512 * 1024
export const EVENT_CACHE_MAX_TOTAL_BYTES = 32 * 1024 * 1024
export const EVENT_CACHE_MAX_ENTRIES = 2500
export const EVENT_CACHE_MAX_TTL_MS = 7 * 24 * 60 * 60 * 1000
export const EVENT_CACHE_WRITE_DELAY_MS = 250

const DB_VERSION = 1
const STORE = 'events'
const memory = new Map()
let dbPromise = null
let writeTimer = null
let writeQueue = Promise.resolve()
const pendingWrites = new Map()

function openDb() {
  if (typeof indexedDB === 'undefined') return Promise.resolve(null)
  if (!dbPromise) {
    dbPromise = new Promise((resolve) => {
      let request
      try {
        request = indexedDB.open(EVENT_CACHE_DB, DB_VERSION)
      } catch {
        resolve(null)
        return
      }
      request.onupgradeneeded = () => {
        const db = request.result
        let store
        if (db.objectStoreNames.contains(STORE)) {
          store = request.transaction.objectStore(STORE)
        } else {
          store = db.createObjectStore(STORE, { keyPath: 'id' })
        }
        if (!store.indexNames.contains('expiresAt')) {
          store.createIndex('expiresAt', 'expiresAt', { unique: false })
        }
        if (!store.indexNames.contains('nodeKey')) {
          store.createIndex('nodeKey', 'nodeKey', { unique: false })
        }
      }
      request.onsuccess = () => resolve(request.result)
      request.onerror = () => resolve(null)
      request.onblocked = () => resolve(null)
    })
  }
  return dbPromise
}

function byteLength(value) {
  if (typeof value === 'string') return value.length
  if (value instanceof Uint8Array) return value.byteLength
  if (value instanceof ArrayBuffer) return value.byteLength
  if (ArrayBuffer.isView(value)) return value.byteLength
  try {
    return JSON.stringify(value)?.length || 0
  } catch {
    return 0
  }
}

function normalizePlaintext(plaintext) {
  if (plaintext instanceof Uint8Array) return plaintext
  if (plaintext instanceof ArrayBuffer) return new Uint8Array(plaintext)
  if (ArrayBuffer.isView(plaintext)) {
    return new Uint8Array(plaintext.buffer, plaintext.byteOffset, plaintext.byteLength)
  }
  return plaintext
}

function normalizeRecord(record) {
  if (!record || typeof record !== 'object' || !record.id) return null
  return {
    ...record,
    plaintext: normalizePlaintext(record.plaintext),
  }
}

function isValidRecord(record, now) {
  return (
    !!record &&
    record.cacheVersion === EVENT_CACHE_VERSION &&
    Number(record.expiresAt) > now &&
    record.plaintext !== undefined
  )
}

export function makeEventCacheRecord({
  ev,
  owner,
  nodeKey,
  collection,
  plaintext,
  now = Date.now(),
}) {
  if (!ev?.id || !ev?.owner) return null
  if (ev.expires_at && Number(ev.expires_at) * 1000 <= now) return null
  const rawExpiry = Number(ev.expires_at) > 0 ? Number(ev.expires_at) * 1000 : 0
  const expiresAt = rawExpiry
    ? Math.min(rawExpiry, now + EVENT_CACHE_MAX_TTL_MS)
    : now + 60 * 60 * 1000
  const plain = normalizePlaintext(plaintext)
  const size = byteLength(plain) + 256
  if (size > EVENT_CACHE_MAX_ENTRY_BYTES) return null
  return {
    id: String(ev.id).toLowerCase(),
    owner: String(owner || ev.owner || '').toLowerCase(),
    nodeKey: String(nodeKey || '').toLowerCase(),
    collection: String(collection || ev.collection || '').toLowerCase(),
    kind: String(ev.data?.kind || ''),
    protocolVersion: String(ev.labels?.[0] || ''),
    cacheVersion: EVENT_CACHE_VERSION,
    createdAt: Number(ev.created_at) || 0,
    expiresAt,
    decryptedAt: now,
    lastUsedAt: now,
    size,
    plaintext: plain,
  }
}

async function putRecordsNow(records) {
  const list = records.filter(Boolean)
  if (!list.length) return true
  const db = await openDb()
  if (!db) {
    for (const record of list) memory.set(record.id, record)
    return true
  }
  return new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE, 'readwrite')
      const store = tx.objectStore(STORE)
      for (const record of list) {
        store.put(record)
        memory.delete(record.id)
      }
      tx.oncomplete = () => resolve(true)
      tx.onerror = () => resolve(false)
      tx.onabort = () => resolve(false)
    } catch {
      resolve(false)
    }
  })
}

function queueTask(task) {
  const run = writeQueue.then(task, task)
  writeQueue = run.then(
    () => {},
    () => {},
  )
  return run
}

export function flushPendingEventCacheWrites() {
  if (writeTimer) {
    clearTimeout(writeTimer)
    writeTimer = null
  }
  if (!pendingWrites.size) return queueTask(async () => {})
  const records = [...pendingWrites.values()]
  pendingWrites.clear()
  return queueTask(async () => {
    await putRecordsNow(records)
    const now = Date.now()
    await pruneEventCacheNow(now)
  })
}

export function putDecryptedEvents(records) {
  for (const record of records || []) {
    if (!record?.id) continue
    pendingWrites.set(record.id, record)
  }
  if (!writeTimer) {
    writeTimer = setTimeout(() => {
      writeTimer = null
      void flushPendingEventCacheWrites()
    }, EVENT_CACHE_WRITE_DELAY_MS)
    writeTimer.unref?.()
  }
  return Promise.resolve()
}

export async function getDecryptedEvents(ids) {
  const wanted = [...new Set((ids || []).map((id) => String(id || '').toLowerCase()).filter(Boolean))]
  if (!wanted.length) return new Map()
  const out = new Map()
  for (const id of wanted) {
    if (pendingWrites.has(id)) out.set(id, pendingWrites.get(id))
  }
  for (const id of wanted) {
    if (!out.has(id) && memory.has(id)) out.set(id, memory.get(id))
  }
  const db = await openDb()
  if (db) {
    const missing = wanted.filter((id) => !out.has(id))
    if (missing.length) {
      const found = await new Promise((resolve) => {
        try {
          const tx = db.transaction(STORE, 'readonly')
          const store = tx.objectStore(STORE)
          const results = new Map()
          let pending = missing.length
          for (const id of missing) {
            const req = store.get(id)
            req.onsuccess = () => {
              const rec = normalizeRecord(req.result)
              if (rec) results.set(id, rec)
              if (--pending === 0) resolve(results)
            }
            req.onerror = () => {
              if (--pending === 0) resolve(results)
            }
          }
        } catch {
          resolve(new Map())
        }
      })
      for (const [id, rec] of found) out.set(id, rec)
    }
  }
  const now = Date.now()
  for (const [id, rec] of [...out]) {
    if (!isValidRecord(rec, now)) {
      out.delete(id)
      void deleteRecord(id)
    }
  }
  return out
}

async function deleteRecord(id) {
  memory.delete(id)
  pendingWrites.delete(id)
  const db = await openDb()
  if (!db) return
  await new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE, 'readwrite')
      tx.objectStore(STORE).delete(id)
      tx.oncomplete = () => resolve()
      tx.onerror = () => resolve()
      tx.onabort = () => resolve()
    } catch {
      resolve()
    }
  })
}

async function pruneEventCacheNow(now = Date.now()) {
  // Drop any queued writes that have already expired.
  for (const [id, record] of [...pendingWrites]) {
    if (!isValidRecord(record, now)) pendingWrites.delete(id)
  }
  for (const [id, record] of [...memory]) {
    if (!isValidRecord(record, now)) memory.delete(id)
  }
  const db = await openDb()
  if (!db) {
    enforceLimits([...memory.values()], (id) => memory.delete(id))
    return
  }
  const records = await new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE, 'readonly')
      const req = tx.objectStore(STORE).getAll()
      req.onsuccess = () => resolve(req.result || [])
      req.onerror = () => resolve([])
    } catch {
      resolve([])
    }
  })
  const live = []
  const remove = []
  for (const raw of records) {
    const record = normalizeRecord(raw)
    if (!isValidRecord(record, now)) remove.push(raw.id)
    else live.push(record)
  }
  for (const record of pendingWrites.values()) {
    if (isValidRecord(record, now)) live.push(record)
  }
  const removedIds = new Set(remove)
  enforceLimits(live, (id) => removedIds.add(id))
  if (removedIds.size) {
    await new Promise((resolve) => {
      try {
        const tx = db.transaction(STORE, 'readwrite')
        const store = tx.objectStore(STORE)
        for (const id of removedIds) store.delete(id)
        tx.oncomplete = () => resolve()
        tx.onerror = () => resolve()
        tx.onabort = () => resolve()
      } catch {
        resolve()
      }
    })
  }
}

function enforceLimits(records, remove) {
  let total = 0
  for (const record of records) total += Number(record.size) || 0
  let count = records.length
  if (total <= EVENT_CACHE_MAX_TOTAL_BYTES && count <= EVENT_CACHE_MAX_ENTRIES) return
  const oldestFirst = [...records].sort(
    (a, b) => (Number(a.lastUsedAt) || 0) - (Number(b.lastUsedAt) || 0),
  )
  for (const record of oldestFirst) {
    if (total <= EVENT_CACHE_MAX_TOTAL_BYTES && count <= EVENT_CACHE_MAX_ENTRIES) break
    total -= Number(record.size) || 0
    count -= 1
    remove(record.id)
  }
}

export function pruneEventCache(now = Date.now()) {
  return queueTask(async () => {
    await pruneEventCacheNow(now)
  })
}

export function clearEventCache(nodeKey = '') {
  const key = String(nodeKey || '').toLowerCase()
  return queueTask(async () => {
    for (const id of [...pendingWrites.keys()]) {
      if (!key || pendingWrites.get(id)?.nodeKey === key) pendingWrites.delete(id)
    }
    for (const [id, record] of [...memory]) {
      if (!key || record.nodeKey === key) memory.delete(id)
    }
    const db = await openDb()
    if (!db) return
    if (!key) {
      await new Promise((resolve) => {
        try {
          const tx = db.transaction(STORE, 'readwrite')
          tx.objectStore(STORE).clear()
          tx.oncomplete = () => resolve()
          tx.onerror = () => resolve()
          tx.onabort = () => resolve()
        } catch {
          resolve()
        }
      })
      return
    }
    const ids = await new Promise((resolve) => {
      try {
        const tx = db.transaction(STORE, 'readonly')
        const req = tx.objectStore(STORE).index('nodeKey').getAllKeys(key)
        req.onsuccess = () => resolve(req.result || [])
        req.onerror = () => resolve([])
      } catch {
        resolve([])
      }
    })
    if (!ids.length) return
    await new Promise((resolve) => {
      try {
        const tx = db.transaction(STORE, 'readwrite')
        const store = tx.objectStore(STORE)
        for (const id of ids) store.delete(id)
        tx.oncomplete = () => resolve()
        tx.onerror = () => resolve()
        tx.onabort = () => resolve()
      } catch {
        resolve()
      }
    })
  })
}

export async function eventCacheStats(now = Date.now()) {
  await flushPendingEventCacheWrites()
  const db = await openDb()
  if (!db) {
    let bytes = 0
    for (const record of memory.values()) {
      if (isValidRecord(record, now)) bytes += Number(record.size) || 0
    }
    return { entries: memory.size, bytes }
  }
  const records = await new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE, 'readonly')
      const req = tx.objectStore(STORE).getAll()
      req.onsuccess = () => resolve(req.result || [])
      req.onerror = () => resolve([])
    } catch {
      resolve([])
    }
  })
  let entries = 0
  let bytes = 0
  for (const record of records) {
    if (!isValidRecord(record, now)) continue
    entries += 1
    bytes += Number(record.size) || 0
  }
  return { entries, bytes }
}

// Test-only reset.
export async function resetEventCacheForTest() {
  pendingWrites.clear()
  memory.clear()
  if (writeTimer) {
    clearTimeout(writeTimer)
    writeTimer = null
  }
  writeQueue = Promise.resolve()
  const db = await openDb()
  if (!db) return
  await new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE, 'readwrite')
      tx.objectStore(STORE).clear()
      tx.oncomplete = () => resolve()
      tx.onerror = () => resolve()
      tx.onabort = () => resolve()
    } catch {
      resolve()
    }
  })
}

export const __eventCacheTestHelpers = {
  memory,
  isValidRecord,
  enforceLimits,
}
