import {
  compactSample,
  HISTORY_MAX_POINTS,
  HISTORY_MAX_WINDOW_MS,
  historyRange,
  mergeHistory,
} from '../lib/machineMetrics.js'
import {
  appendHistorySamples,
  deleteHistoryCache,
  loadCachedHistory,
  missingTimeRanges,
  saveHistoryChunk,
} from '../lib/historyCache.js'
import { measureAsync } from '../lib/diag.js'
import { normalizeHex } from '../lib/rabta.js'
import { LIVE_HISTORY_FLUSH_MS, state } from './dashboardStore.js'
import { runCommand } from './dashboardCommands.js'

const HISTORY_CHUNK_LIMIT = 400
const HISTORY_SYNC_TIMEOUT_MS = 20_000
const HISTORY_MAX_PAGES = 64
const historyLoadingKeys = new Set()
const historySyncChains = new Map()


const pendingHistoryCache = new Map()
let historyFlushTimer = null
let historyCacheWriteChain = Promise.resolve()

export function resetPendingHistoryCache() {
  pendingHistoryCache.clear()
  if (historyFlushTimer) {
    clearTimeout(historyFlushTimer)
    historyFlushTimer = null
  }
}

export function dropPendingHistory(nodeKey) {
  pendingHistoryCache.delete(nodeKey)
}

export function flushPendingHistoryCache() {
  if (!pendingHistoryCache.size) return historyCacheWriteChain
  const entries = [...pendingHistoryCache.entries()]
  pendingHistoryCache.clear()
  if (historyFlushTimer) {
    clearTimeout(historyFlushTimer)
    historyFlushTimer = null
  }
  historyCacheWriteChain = historyCacheWriteChain
    .then(() =>
      measureAsync('history.cacheAppend', async () => {
        for (const [nodeKey, samples] of entries) {
          if (samples.length) await appendHistorySamples(nodeKey, samples)
        }
      }),
    )
    .catch(() => {})
  return historyCacheWriteChain
}

export function queueHistoryCacheSample(nodeKey, sample) {
  if (!nodeKey || !sample) return
  let samples = pendingHistoryCache.get(nodeKey)
  if (!samples) {
    samples = []
    pendingHistoryCache.set(nodeKey, samples)
  }
  samples.push(sample)
  if (!historyFlushTimer) {
    historyFlushTimer = setTimeout(() => {
      historyFlushTimer = null
      void flushPendingHistoryCache()
    }, LIVE_HISTORY_FLUSH_MS)
  }
}

export function mergeNodeHistory(nodeKey, incoming, now = Date.now()) {
  const merged = mergeHistory(state.history[nodeKey] || [], incoming || [], {
    now,
    windowMs: HISTORY_MAX_WINDOW_MS,
    maxPoints: HISTORY_MAX_POINTS,
  })
  state.history[nodeKey] = merged
  return merged
}

export function appendHistorySample(nodeKey, sample, now = Date.now()) {
  if (!nodeKey || !sample) return
  let history = state.history[nodeKey]
  if (!Array.isArray(history)) {
    state.history[nodeKey] = [sample]
    return
  }
  const last = history[history.length - 1]
  if (last && sample.t < last.t) {
    mergeNodeHistory(nodeKey, [sample], now)
    return
  }
  if (last && sample.t === last.t) {
    history[history.length - 1] = sample
  } else {
    history.push(sample)
  }
  const cutoff = now - HISTORY_MAX_WINDOW_MS
  let drop = 0
  while (drop < history.length && history[drop].t < cutoff) drop++
  if (history.length - drop > HISTORY_MAX_POINTS) drop = history.length - HISTORY_MAX_POINTS
  if (drop > 0) history.splice(0, drop)
}

export function pushHistorySample(nodeKey, snapshot, t) {
  if (!nodeKey || !snapshot) return null
  const sample = compactSample(snapshot, t != null ? { t } : {})
  if (!sample) return null
  appendHistorySample(nodeKey, sample)
  queueHistoryCacheSample(nodeKey, sample)
  return sample
}

export async function fetchHistoryRange(machine, from, to, step) {
  const samples = []
  let cursor = 0
  for (let page = 0; page < HISTORY_MAX_PAGES; page++) {
    const chunk = await measureAsync('history.fetchChunk', () =>
      runCommand(
        machine,
        'history.get',
        { from, to, step, cursor, limit: HISTORY_CHUNK_LIMIT },
        { timeoutMs: HISTORY_SYNC_TIMEOUT_MS },
      ),
    )
    const list = Array.isArray(chunk?.samples) ? chunk.samples : []
    for (const sample of list) {
      if (sample && Number.isFinite(Number(sample.t))) samples.push(sample)
    }
    if (!chunk || chunk.complete || !list.length) break
    const next = Number(chunk.next) || 0
    if (!next || next <= cursor) break
    cursor = next
  }
  return samples
}

export async function syncNodeHistory(machine, nodeKey, options = {}) {
  const range = historyRange(options.range)
  const now = Date.now()
  const to = Number(options.to) > 0 ? Number(options.to) : now
  const requestedFrom =
    Number(options.from) > 0 ? Number(options.from) : to - range.windowMs
  const from = Math.max(requestedFrom, to - HISTORY_MAX_WINDOW_MS)
  const step = Number(options.step) > 0 ? Math.floor(Number(options.step)) : range.stepSec
  const cached = await measureAsync('history.cacheLoad', () =>
    loadCachedHistory(nodeKey, from, to, step, now),
  )
  if (cached.samples.length) mergeNodeHistory(nodeKey, cached.samples, now)
  const missing = missingTimeRanges(cached.coverage, from, to)
  if (!missing.length) {
    state.historyError[nodeKey] = ''
    return state.history[nodeKey] || []
  }
  historyLoadingKeys.add(nodeKey)
  state.historyLoading[nodeKey] = true
  state.historyError[nodeKey] = ''
  try {
    for (const [missingFrom, missingTo] of missing) {
      const samples = await fetchHistoryRange(machine, missingFrom, missingTo, step)
      await measureAsync('history.cacheSave', () =>
        saveHistoryChunk(nodeKey, missingFrom, missingTo, step, samples, Date.now()),
      )
      if (samples.length) mergeNodeHistory(nodeKey, samples, Date.now())
    }
    state.historyAt[nodeKey] = Date.now()
    return state.history[nodeKey] || []
  } catch (err) {
    state.historyError[nodeKey] = err?.message || 'Could not load node history'
    return state.history[nodeKey] || []
  } finally {
    historyLoadingKeys.delete(nodeKey)
    state.historyLoading[nodeKey] = false
  }
}

// Loads cached range coverage from IndexedDB, then asks the node only for the
// missing time ranges. A failed request leaves coverage untouched so the next
// visit heals the gap automatically.
export function ensureNodeHistory(machine, options = {}) {
  if (!state.identity || !machine?.publicKey) return Promise.resolve([])
  const nodeKey = normalizeHex(machine.publicKey)
  const previous = historySyncChains.get(nodeKey) || Promise.resolve()
  const next = previous
    .catch(() => {})
    .then(() => measureAsync('history.sync', () => syncNodeHistory(machine, nodeKey, options)))
  historySyncChains.set(nodeKey, next)
  next
    .finally(() => {
      if (historySyncChains.get(nodeKey) === next) historySyncChains.delete(nodeKey)
    })
    .catch(() => {})
  return next
}
