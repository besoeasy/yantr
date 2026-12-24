// Durable browser-side history cache. Each node/time bucket is stored as its
// own IndexedDB record so syncing the recent tail never rewrites days of data.
// Coverage is tracked per resolution tier so a 7d request cannot make a later
// 6h request think it already has minute-level samples.
import { mergeHistory } from './machineMetrics.js'

export const HISTORY_CACHE_TTL_MS = 30 * 24 * 60 * 60 * 1000
export const HISTORY_BUCKET_MS = 60 * 60 * 1000

const DB_NAME = 'yantr-history-cache'
const DB_VERSION = 1
const STORE = 'chunks'
const MAX_BUCKETS = 24 * 30 + 24
const memory = new Map()
let dbPromise = null

function recordKey(nodeKey, bucketStart) {
  return `${nodeKey}|${bucketStart}`
}

function openDb() {
  if (typeof indexedDB === 'undefined') return Promise.resolve(null)
  if (!dbPromise) {
    dbPromise = new Promise((resolve) => {
      let request
      try {
        request = indexedDB.open(DB_NAME, DB_VERSION)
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
          store = db.createObjectStore(STORE, { keyPath: ['nodeKey', 'bucketStart'] })
        }
        if (store && !store.indexNames.contains('expiresAt')) {
          store.createIndex('expiresAt', 'expiresAt', { unique: false })
        }
      }
      request.onsuccess = () => resolve(request.result)
      request.onerror = () => resolve(null)
      request.onblocked = () => resolve(null)
    })
  }
  return dbPromise
}

let writeQueue = Promise.resolve()
function queueWrite(task) {
  const run = writeQueue.then(task, task)
  writeQueue = run.then(
    () => {},
    () => {},
  )
  return run
}

function bucketStartFor(ts) {
  return Math.floor(Number(ts) / HISTORY_BUCKET_MS) * HISTORY_BUCKET_MS
}

function boundaryKey(nodeKey, bucketStart) {
  return [nodeKey, bucketStart]
}

// Merge overlapping/adjacent closed intervals.
export function mergeIntervals(ranges) {
  const list = []
  for (const range of ranges || []) {
    if (!Array.isArray(range) || range.length < 2) continue
    const from = Number(range[0])
    const to = Number(range[1])
    if (!Number.isFinite(from) || !Number.isFinite(to) || from > to) continue
    list.push([from, to])
  }
  list.sort((a, b) => a[0] - b[0])
  const merged = []
  for (const cur of list) {
    const last = merged[merged.length - 1]
    if (last && cur[0] <= last[1] + 1) {
      if (cur[1] > last[1]) last[1] = cur[1]
    } else {
      merged.push([cur[0], cur[1]])
    }
  }
  return merged
}

export function mergeTimeRanges(ranges, from, to) {
  const clipped = []
  for (const range of ranges || []) {
    if (!Array.isArray(range) || range.length < 2) continue
    const start = Math.max(from, Number(range[0]))
    const end = Math.min(to, Number(range[1]))
    if (Number.isFinite(start) && Number.isFinite(end) && start <= end) {
      clipped.push([start, end])
    }
  }
  return mergeIntervals(clipped)
}

export function missingTimeRanges(covered, from, to) {
  const merged = mergeTimeRanges(covered, from, to)
  const missing = []
  let cursor = from
  for (const [start, end] of merged) {
    if (end < cursor) continue
    if (start > cursor) missing.push([cursor, Math.min(to, start - 1)])
    cursor = Math.max(cursor, end + 1)
    if (cursor > to) break
  }
  if (cursor <= to) missing.push([cursor, to])
  return missing
}

async function readRecords(nodeKey, fromBucket, toBucket) {
  const db = await openDb()
  if (!db) {
    const out = []
    for (const record of memory.values()) {
      if (
        record.nodeKey === nodeKey &&
        record.bucketStart >= fromBucket &&
        record.bucketStart <= toBucket
      ) {
        out.push(record)
      }
    }
    return out
  }
  return new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE, 'readonly')
      const range =
        typeof IDBKeyRange !== 'undefined'
          ? IDBKeyRange.bound(
              boundaryKey(nodeKey, fromBucket),
              boundaryKey(nodeKey, toBucket),
            )
          : null
      const request = tx.objectStore(STORE).getAll(range)
      request.onsuccess = () => resolve(request.result || [])
      request.onerror = () => resolve([])
    } catch {
      resolve([])
    }
  })
}

async function putRecords(records) {
  if (!records.length) return
  const db = await openDb()
  if (!db) {
    for (const record of records) {
      memory.set(recordKey(record.nodeKey, record.bucketStart), record)
    }
    return
  }
  await new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE, 'readwrite')
      const store = tx.objectStore(STORE)
      for (const record of records) store.put(record)
      tx.oncomplete = () => resolve()
      tx.onerror = () => resolve()
      tx.onabort = () => resolve()
    } catch {
      resolve()
    }
  })
}

async function deleteKeys(keys) {
  if (!keys.length) return
  const db = await openDb()
  if (!db) {
    for (const key of keys) memory.delete(key)
    return
  }
  await new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE, 'readwrite')
      const store = tx.objectStore(STORE)
      for (const key of keys) store.delete(key)
      tx.oncomplete = () => resolve()
      tx.onerror = () => resolve()
      tx.onabort = () => resolve()
    } catch {
      resolve()
    }
  })
}

// Returns samples and merged coverage available for the requested step.
// Coverage from a finer tier (smaller step) also satisfies a coarser request.
export async function loadCachedHistory(nodeKey, from, to, step, now = Date.now()) {
  const key = String(nodeKey || '').toLowerCase()
  if (!key || !Number.isFinite(from) || !Number.isFinite(to) || from > to) {
    return { samples: [], coverage: [], fetchedAt: 0 }
  }
  const records = await readRecords(key, bucketStartFor(from), bucketStartFor(to))
  const expired = []
  const live = []
  for (const record of records) {
    if (!record || record.nodeKey !== key) continue
    if (record.expiresAt && record.expiresAt <= now) {
      expired.push(recordKey(record.nodeKey, record.bucketStart))
      continue
    }
    live.push(record)
  }
  if (expired.length) await deleteKeys(expired)

  const intervals = []
  const samples = []
  let fetchedAt = 0
  const stepNum = Number(step) || 0
  for (const record of live) {
    if (record.fetchedAt > fetchedAt) fetchedAt = record.fetchedAt
    for (const sample of record.samples || []) {
      if (sample && Number.isFinite(Number(sample.t))) samples.push(sample)
    }
    for (const [tier, ranges] of Object.entries(record.coverage || {})) {
      const tierStep = Number(tier)
      if (stepNum > 0 && Number.isFinite(tierStep) && tierStep > stepNum) continue
      for (const range of ranges || []) {
        if (Array.isArray(range) && range.length >= 2) intervals.push(range)
      }
    }
  }
  const merged = mergeHistory([], samples, {
    now,
    windowMs: HISTORY_CACHE_TTL_MS,
    maxPoints: 20000,
  }).filter((sample) => sample.t >= from && sample.t <= to)
  return {
    samples: merged,
    coverage: mergeTimeRanges(intervals, from, to),
    fetchedAt,
  }
}

// Persist a fetched range and mark its coverage for the given step tier.
export function saveHistoryChunk(nodeKey, from, to, step, samples, now = Date.now()) {
  return queueWrite(() => persistHistoryChunk(nodeKey, from, to, step, samples, now))
}

async function persistHistoryChunk(nodeKey, from, to, step, samples, now) {
  const key = String(nodeKey || '').toLowerCase()
  if (!key || !Number.isFinite(from) || !Number.isFinite(to) || from > to) return
  const startBucket = bucketStartFor(from)
  const endBucket = bucketStartFor(to)
  if (endBucket - startBucket > MAX_BUCKETS * HISTORY_BUCKET_MS) return
  const existing = await readRecords(key, startBucket, endBucket)
  const byBucket = new Map()
  for (const record of existing) {
    if (record && record.nodeKey === key && record.expiresAt > now) {
      byBucket.set(record.bucketStart, record)
    }
  }
  const tier = String(Number(step) || 0)
  const incomingByBucket = new Map()
  for (const sample of samples || []) {
    if (!sample || !Number.isFinite(Number(sample.t))) continue
    const t = Number(sample.t)
    if (t < from || t > to) continue
    const bucket = bucketStartFor(t)
    if (bucket < startBucket || bucket > endBucket) continue
    if (!incomingByBucket.has(bucket)) incomingByBucket.set(bucket, [])
    incomingByBucket.get(bucket).push(sample)
  }
  const records = []
  for (let bucket = startBucket; bucket <= endBucket; bucket += HISTORY_BUCKET_MS) {
    const prev = byBucket.get(bucket)
    const sampleByTime = new Map()
    for (const sample of prev?.samples || []) {
      if (sample && Number.isFinite(Number(sample.t))) sampleByTime.set(Number(sample.t), sample)
    }
    for (const sample of incomingByBucket.get(bucket) || []) {
      sampleByTime.set(Number(sample.t), sample)
    }
    const mergedSamples = [...sampleByTime.values()].sort((a, b) => a.t - b.t)
    const coverage = { ...(prev?.coverage || {}) }
    const clippedFrom = Math.max(from, bucket)
    const clippedTo = Math.min(to, bucket + HISTORY_BUCKET_MS - 1)
    coverage[tier] = mergeIntervals([...(coverage[tier] || []), [clippedFrom, clippedTo]])
    records.push({
      nodeKey: key,
      bucketStart: bucket,
      samples: mergedSamples,
      coverage,
      fetchedAt: now,
      expiresAt: now + HISTORY_CACHE_TTL_MS,
    })
  }
  await putRecords(records)
}

// Merge live samples into their hour buckets without claiming full coverage;
// the next sync still fetches missing daemon ranges and dedupes by timestamp.
export function appendHistorySamples(nodeKey, samples, now = Date.now()) {
  const key = String(nodeKey || '').toLowerCase()
  if (!key || !Array.isArray(samples) || !samples.length) return Promise.resolve()
  return queueWrite(() => persistSamples(key, samples, now))
}

async function persistSamples(key, samples, now) {
  const byBucket = new Map()
  for (const sample of samples) {
    if (!sample || !Number.isFinite(Number(sample.t))) continue
    const bucket = bucketStartFor(sample.t)
    if (!byBucket.has(bucket)) byBucket.set(bucket, [])
    byBucket.get(bucket).push(sample)
  }
  if (!byBucket.size) return
  const buckets = [...byBucket.keys()].sort((a, b) => a - b)
  const existing = await readRecords(key, buckets[0], buckets[buckets.length - 1])
  const existingByBucket = new Map()
  for (const record of existing) {
    if (record && record.nodeKey === key && record.expiresAt > now) {
      existingByBucket.set(record.bucketStart, record)
    }
  }
  const records = []
  for (const bucket of buckets) {
    const prev = existingByBucket.get(bucket)
    const sampleByTime = new Map()
    for (const sample of prev?.samples || []) {
      if (sample && Number.isFinite(Number(sample.t))) sampleByTime.set(Number(sample.t), sample)
    }
    for (const sample of byBucket.get(bucket)) {
      sampleByTime.set(Number(sample.t), sample)
    }
    records.push({
      nodeKey: key,
      bucketStart: bucket,
      samples: [...sampleByTime.values()].sort((a, b) => a.t - b.t),
      coverage: prev?.coverage || {},
      fetchedAt: prev?.fetchedAt || 0,
      expiresAt: now + HISTORY_CACHE_TTL_MS,
    })
  }
  await putRecords(records)
}

export function deleteHistoryCache(nodeKey) {
  const key = String(nodeKey || '').toLowerCase()
  if (!key) return Promise.resolve()
  return queueWrite(async () => {
    const records = await readRecords(key, 0, Number.MAX_SAFE_INTEGER)
    await deleteKeys(
      records
        .filter((record) => record?.nodeKey === key)
        .map((record) => recordKey(record.nodeKey, record.bucketStart)),
    )
  })
}

export function clearHistoryCache() {
  return queueWrite(async () => {
    memory.clear()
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
  })
}

export function pruneExpiredHistoryCache(now = Date.now()) {
  return queueWrite(async () => {
    for (const [key, record] of memory) {
      if (record?.expiresAt && record.expiresAt <= now) memory.delete(key)
    }
    const db = await openDb()
    if (!db) return
    await new Promise((resolve) => {
      try {
        const tx = db.transaction(STORE, 'readwrite')
        const index = tx.objectStore(STORE).index('expiresAt')
        const range = IDBKeyRange.upperBound(now)
        const cursorRequest = index.openCursor(range)
        cursorRequest.onsuccess = () => {
          const cursor = cursorRequest.result
          if (!cursor) return
          cursor.delete()
          cursor.continue()
        }
        tx.oncomplete = () => resolve()
        tx.onerror = () => resolve()
        tx.onabort = () => resolve()
      } catch {
        resolve()
      }
    })
  })
}

export function resetHistoryCacheMemory() {
  memory.clear()
  dbPromise = null
  writeQueue = Promise.resolve()
}
