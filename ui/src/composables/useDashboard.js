import { nextTick, reactive, computed, watch } from 'vue'
import {
  clearIdentity,
  generateIdentity,
  loadIdentity,
  restoreIdentity,
  saveIdentity,
  fingerprint,
  nodeDisplayName,
} from '../lib/keys.js'
import {
  COLD_BOOT_WINDOWS,
  commandTTLSeconds,
  decryptEnvelope,
  deriveSeed,
  encryptEnvelope,
  isReadOnlyCommand,
  normalizeHex,
  ownerHex,
  parseRelays,
  publishEvent,
  queryAllEvents,
  queryEvents,
  sharedSecret,
  signEvent,
  stateQueryFilter,
  STATE_TTL_SECONDS,
  verifyEvent,
} from '../lib/rabta.js'
import {
  compactSample,
  HISTORY_MAX_POINTS,
  HISTORY_MAX_WINDOW_MS,
  historyRange,
  mergeHistory,
} from '../lib/machineMetrics.js'
import {
  appendHistorySamples,
  clearHistoryCache,
  deleteHistoryCache,
  loadCachedHistory,
  missingTimeRanges,
  pruneExpiredHistoryCache,
  saveHistoryChunk,
} from '../lib/historyCache.js'
import { createTabSync, tabSyncSupported } from '../lib/tabSync.js'
import {
  logEvent,
  measure,
  measureAsync,
  perfNow,
  recordCount,
  recordPerf,
} from '../lib/diag.js'
import { buildInstallCommand, effectiveRelay } from '../lib/relay.js'
import {
  commandRelays,
  decodeDiscovery,
  jitterDelay,
  needsRelaySync,
  nextRelayRevision,
  normalizeRelayList,
  planRelaySync,
  pollRelays,
  pruneDiscovery,
  relayRevisionFromStorage,
  relaySyncBackoff,
  retainDiscovery,
  sameRelayList,
} from '../lib/relaySync.js'
import { appendLatencySample, averageLatency } from '../lib/latency.js'
import {
  isExpired as isExpiredAt,
  OFFLINE_RETENTION_MS,
  pruneIgnoredEntries,
} from '../lib/machineRetention.js'
import { emailStorageKey } from '../lib/access.js'
import { kvDelete, kvGet, kvSet, pruneExpiredKv } from '../lib/idb.js'

const MACHINES_KEY = 'yantr-machines'
const SELECTED_KEY = 'yantr-selected-machine'
const RELAY_KEY = 'yantr-relay'
const IGNORED_KEY = 'yantr-ignored-nodes'
const RELAY_REV_KEY = 'yantr-relay-rev'
const DISCOVERY_KEY = 'yantr-relay-discovery'
// The node answers on request and only publishes a slow heartbeat. Keep a
// machine "online" until well past two heartbeats (matching the agent's
// stateIdleInterval = 5m) so a dropped relay event does not flicker it offline.
const NODE_HEARTBEAT_MS = 5 * 60 * 1000
const ONLINE_WINDOW_MS = NODE_HEARTBEAT_MS * 2 + 60 * 1000
const SEEN_LIMIT = 4000
const HISTORY_SEEN_LIMIT = 12000
// Charts and relative times only need a coarse clock. Updating the reactive
// clock on every poll re-rendered every page every two seconds.
const CLOCK_TICK_MS = 10_000
// Polling used to persist and sweep IndexedDB on every tick. Node summaries
// only need to survive a reload; structural edits still flush immediately.
const MACHINES_PERSIST_MIN_MS = 8_000
const KV_PRUNE_INTERVAL_MS = 60_000
const SHARED_SECRET_CACHE_LIMIT = 512
const LIVE_HISTORY_FLUSH_MS = 30_000

let machinesPersistTimer = null
let machinesPersistedAt = 0
let machinesDirty = false
let lastKvPruneAt = 0
let seedCache = { key: '', seed: null }
const sharedSecretCache = new Map()

let tabSync = null
let tabLeader = true
let remoteRelayApplying = false
const pendingHistoryCache = new Map()
let historyFlushTimer = null
let historyCacheWriteChain = Promise.resolve()

function normalizeMachines(raw, now = Date.now()) {
  if (!Array.isArray(raw)) return []
  return raw
    .filter(
      (machine) =>
        machine &&
        typeof machine === 'object' &&
        /^[0-9a-f]{64}$/i.test(machine.publicKey || '') &&
        !isExpiredAt(machine, now),
    )
    .map((machine) => {
      const publicKey = normalizeHex(machine.publicKey)
      return { ...machine, publicKey, id: publicKey, name: nodeDisplayName(publicKey) }
    })
}

// IndexedDB uses structured clone, which throws DataCloneError on Vue reactive
// Proxy objects. Convert reactive arrays/objects to plain data before saving.
function toPlain(value) {
  return JSON.parse(JSON.stringify(value))
}

function loadRelay() {
  return effectiveRelay(localStorage.getItem(RELAY_KEY))
}

function normalizeIgnored(raw, now = Date.now()) {
  if (!Array.isArray(raw)) return []
  // Hidden nodes remember who they were, so Settings can name them instead of
  // showing a bare key. Entries expire after the same 7-day cap as nodes.
  return pruneIgnoredEntries(
    raw
      .filter((entry) => /^[0-9a-f]{64}$/.test(entry?.key || ''))
      .map((entry) => ({
        key: entry.key,
        name: entry.name || '',
        lastSeen: entry.lastSeen || 0,
        removedAt: entry.removedAt || 0,
      })),
    now,
  )
}

export const state = reactive({
  identity: loadIdentity(),
  identityError: '',
  machines: [],
  selectedId: '',
  relay: loadRelay(),
  relayRev: relayRevisionFromStorage('', Date.now()),
  discoveryRelays: [],
  relayError: '',
  relayConnected: false,
  relaySyncing: false,
  relayLatencyMs: null,
  relayLatencies: {},
  snapshots: {},
  history: {},
  historyAt: {},
  historyLoading: {},
  historyError: {},
  ignored: [],
  now: Date.now(),
})

function persistMachinesNow() {
  if (machinesPersistTimer) {
    clearTimeout(machinesPersistTimer)
    machinesPersistTimer = null
  }
  machinesDirty = false
  machinesPersistedAt = Date.now()
  void kvSet(MACHINES_KEY, toPlain(state.machines))
}

function scheduleMachinesPersist() {
  machinesDirty = true
  if (machinesPersistTimer) return
  const wait = Math.max(0, MACHINES_PERSIST_MIN_MS - (Date.now() - machinesPersistedAt))
  machinesPersistTimer = setTimeout(() => {
    machinesPersistTimer = null
    if (machinesDirty) persistMachinesNow()
  }, wait)
}

// Event payloads are encrypted with a cached X25519 shared secret and AES-GCM;
// deriving the same seed/shared secret from the curve every poll is wasted CPU.
function panelSeed(identity) {
  const key = `${identity?.publicHex || ''}:${identity?.privateB64 || ''}`
  if (seedCache.key === key && seedCache.seed) return seedCache.seed
  const seed = deriveSeed(identity)
  seedCache = { key, seed }
  sharedSecretCache.clear()
  return seed
}

function sharedSecretFor(seed, nodeKey) {
  const cached = sharedSecretCache.get(nodeKey)
  if (cached) return cached
  if (sharedSecretCache.size >= SHARED_SECRET_CACHE_LIMIT) sharedSecretCache.clear()
  const secret = sharedSecret(seed, nodeKey)
  sharedSecretCache.set(nodeKey, secret)
  return secret
}

function dropPendingHistory(nodeKey) {
  pendingHistoryCache.delete(nodeKey)
}

function flushPendingHistoryCache() {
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

function queueHistoryCacheSample(nodeKey, sample) {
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

// Load everything except the bootstrap localStorage values from IndexedDB.
// main.js awaits this before mounting so components see the saved state.
export async function hydrateState(now = Date.now()) {
  await pruneExpiredKv(now)
  void pruneExpiredHistoryCache(now)
  lastKvPruneAt = now
  const [machinesRaw, selectedRaw, revRaw, discoveryRaw, ignoredRaw] = await Promise.all([
    kvGet(MACHINES_KEY, now),
    kvGet(SELECTED_KEY, now),
    kvGet(RELAY_REV_KEY, now),
    kvGet(DISCOVERY_KEY, now),
    kvGet(IGNORED_KEY, now),
  ])
  const machines = normalizeMachines(machinesRaw, now)
  state.machines = machines
  state.selectedId =
    typeof selectedRaw === 'string' && machines.some((machine) => machine.id === selectedRaw)
      ? selectedRaw
      : machines[0]?.id || ''
  state.relayRev = relayRevisionFromStorage(revRaw, now)
  state.discoveryRelays = decodeDiscovery(
    typeof discoveryRaw === 'string'
      ? discoveryRaw
      : JSON.stringify(Array.isArray(discoveryRaw) ? discoveryRaw : []),
  )
  state.ignored = normalizeIgnored(ignoredRaw, now)
  state.now = now
  if (machines.length) scheduleMachinesPersist()
}

watch(
  () => state.ignored,
  (ignored) => void kvSet(IGNORED_KEY, toPlain(ignored)),
  { deep: true },
)

watch(
  () => state.selectedId,
  (id) => void (id ? kvSet(SELECTED_KEY, id) : kvDelete(SELECTED_KEY)),
)

watch(
  () => state.relay,
  (relay, previous) => {
    localStorage.setItem(RELAY_KEY, relay)
    if (remoteRelayApplying) {
      resetRelayLatency()
      restartRelay()
      return
    }
    const nextList = normalizeRelayList(relay)
    const previousList = normalizeRelayList(previous || '')
    if (!sameRelayList(previousList, nextList)) {
      state.relayRev = nextRelayRevision(state.relayRev)
      void kvSet(RELAY_REV_KEY, String(state.relayRev))
      if (previousList.length) {
        state.discoveryRelays = retainDiscovery(
          state.discoveryRelays,
          previousList,
          nextList,
          Date.now(),
        )
      }
      relaySyncBookkeeping.clear()
    }
    resetRelayLatency()
    restartRelay()
    tabSync?.post({
      type: 'relay',
      relay: state.relay,
      relayRev: state.relayRev,
      discoveryRelays: toPlain(state.discoveryRelays),
    })
  },
)

watch(
  () => state.discoveryRelays,
  (list) => void kvSet(DISCOVERY_KEY, JSON.stringify(list)),
  { deep: true },
)

// True when no relay is configured (explicitly cleared): install commands then
// carry no BOOTSTRAP_NODES and nodes cannot check in.
export const relayEmpty = computed(() => parseRelays(state.relay).length === 0)

// Restoring or generating an identity inside the gate must start relay polling
// right away; otherwise the user has to reload before any node checks in.
watch(
  () => state.identity?.publicHex,
  (key, previous) => {
    if (!key || key === previous) return
    ensureTabSync()
    if (tabSync) {
      tabSync.enable()
      if (tabLeader) restartRelay()
    } else {
      restartRelay()
    }
  },
)

export const selectedMachine = computed(
  () => state.machines.find((m) => m.id === state.selectedId) || null,
)

export const selectedSnapshot = computed(() => {
  const m = selectedMachine.value
  return m ? state.snapshots[m.publicKey] || null : null
})

export function snapshotFor(machine) {
  return machine ? state.snapshots[machine.publicKey] || null : null
}

export function historyFor(machine) {
  return machine ? state.history[machine.publicKey] || [] : []
}

export function isOnline(machine) {
  return !!machine?.lastSeen && state.now - machine.lastSeen < ONLINE_WINDOW_MS
}

// Snapshots only live in memory, so a reload used to leave every card saying
// "Waiting for first check-in". Keep the handful of numbers the list shows.
function rememberSummary(machine, snapshot) {
  if (!machine || !snapshot) return
  const containers = Array.isArray(snapshot.containers) ? snapshot.containers : []
  const stacks = Array.isArray(snapshot.stacks) ? snapshot.stacks : []
  machine.summary = {
    host: snapshot.host || null,
    stacks: stacks.length,
    containers: containers.length,
    running: containers.filter((c) => c.state === 'running').length,
    shared: stacks.filter((s) => s.proxy).length,
    buildTime: Number(snapshot.build_time) || 0,
    at: Date.now(),
  }
  scheduleMachinesPersist()
}

export function summaryFor(machine) {
  return machine?.summary || null
}

// Cards for nodes quiet past the retention window leave the list on their own.
// state.now keeps the check reactive; expired records are pruned so the stored
// node list and per-node browser data cannot grow without bound.
export { OFFLINE_RETENTION_MS }

export function isExpired(machine) {
  return isExpiredAt(machine, state.now)
}

export function pruneExpiredBrowserState(now = Date.now()) {
  const expired = state.machines.filter((machine) => isExpiredAt(machine, now))
  if (expired.length) {
    const expiredKeys = new Set(expired.map((machine) => machine.publicKey))
    const expiredIds = new Set(expired.map((machine) => machine.id))
    for (const machine of expired) {
      delete state.snapshots[machine.publicKey]
      delete state.history[machine.publicKey]
      delete state.historyAt[machine.publicKey]
      delete state.historyLoading[machine.publicKey]
      delete state.historyError[machine.publicKey]
      void kvDelete(emailStorageKey(machine.id))
      dropPendingHistory(machine.publicKey)
      void deleteHistoryCache(machine.publicKey)
    }
    state.machines = state.machines.filter((machine) => !expiredKeys.has(machine.publicKey))
    if (expiredIds.has(state.selectedId)) {
      state.selectedId = state.machines[0]?.id || ''
    }
    persistMachinesNow()
  }
  const nextIgnored = pruneIgnoredEntries(state.ignored, now)
  const ignoredChanged = nextIgnored.length !== state.ignored.length
  if (ignoredChanged) {
    state.ignored = nextIgnored
  }
  if (expired.length || ignoredChanged) broadcastMachinesMeta()
  if (now - lastKvPruneAt >= KV_PRUNE_INTERVAL_MS) {
    lastKvPruneAt = now
    void pruneExpiredKv(now)
    void pruneExpiredHistoryCache(now)
  }
}

export async function createIdentity() {
  state.identityError = ''
  try {
    const identity = await generateIdentity()
    state.identity = identity
    saveIdentity(identity)
  } catch (err) {
    state.identityError = err?.message || 'Could not generate a key'
  }
}

export async function recoverIdentity(privateB64, password = '') {
  state.identityError = ''
  try {
    const identity = await restoreIdentity(privateB64, password)
    state.identity = identity
    saveIdentity(identity)
    return true
  } catch (err) {
    state.identityError =
      err?.name === 'DataError' || err?.name === 'OperationError'
        ? 'That does not look like a valid private key.'
        : err?.message || 'Could not restore the key'
    return false
  }
}

export function forgetIdentity() {
  stopRelay()
  tabSync?.disable()
  state.identity = null
  state.snapshots = {}
  state.history = {}
  state.historyAt = {}
  state.historyLoading = {}
  state.historyError = {}
  historySeen.clear()
  historyEtags.clear()
  seedCache = { key: '', seed: null }
  sharedSecretCache.clear()
  lastStateCreatedAt = 0
  coldBootExhausted = false
  resetRelayLatency()
  pendingHistoryCache.clear()
  if (historyFlushTimer) {
    clearTimeout(historyFlushTimer)
    historyFlushTimer = null
  }
  void clearHistoryCache()
  clearIdentity()
}

// Called when a node checks in over the relay. The node generates its own
// keypair on first boot and reports its public key + hostname; the panel key
// is only what the node trusts as admin.
export function recordMachine({ name, publicKey, lastSeen = Date.now() }) {
  const key = normalizeHex(publicKey)
  const existing = state.machines.find((m) => m.publicKey === key)
  if (existing) {
    existing.name = name?.trim() || existing.name
    existing.lastSeen = lastSeen
    scheduleMachinesPersist()
    return { machine: existing }
  }
  const machine = {
    id: key,
    name: name?.trim() || `machine-${state.machines.length + 1}`,
    publicKey: key,
    addedAt: Date.now(),
    lastSeen,
  }
  state.machines.push(machine)
  state.selectedId = machine.id
  persistMachinesNow()
  return { machine }
}

export function removeMachine(id) {
  const target = state.machines.find((m) => m.id === id)
  if (target) {
    delete state.snapshots[target.publicKey]
    delete state.history[target.publicKey]
    delete state.historyAt[target.publicKey]
    delete state.historyLoading[target.publicKey]
    delete state.historyError[target.publicKey]
    if (!state.ignored.some((entry) => entry.key === target.publicKey)) {
      state.ignored.push({
        key: target.publicKey,
        name: target.name || '',
        lastSeen: target.lastSeen || 0,
        removedAt: Date.now(),
      })
    }
    void kvDelete(emailStorageKey(target.id))
    dropPendingHistory(target.publicKey)
    void deleteHistoryCache(target.publicKey)
  }
  state.machines = state.machines.filter((m) => m.id !== id)
  if (state.selectedId === id) {
    state.selectedId = state.machines[0]?.id || ''
  }
  persistMachinesNow()
  broadcastMachinesMeta()
}

export function restoreMachine(publicKey) {
  let key
  try {
    key = normalizeHex(publicKey)
  } catch {
    return
  }
  const entry = state.ignored.find((item) => item.key === key)
  state.ignored = state.ignored.filter((item) => item.key !== key)
  // Put a node we removed back on the list right away instead of waiting for
  // its next check-in (useful for the undo action).
  if (entry?.name && !state.machines.some((m) => normalizeHex(m.publicKey) === key)) {
    state.machines.push({
      id: key,
      name: entry.name,
      publicKey: key,
      addedAt: Date.now(),
      lastSeen: entry.lastSeen || 0,
    })
    persistMachinesNow()
  }
  broadcastMachinesMeta()
  pollStates()
}

export function installCommand() {
  if (!state.identity) return ''
  return buildInstallCommand(state.identity.publicHex, state.relay)
}

// ─── Relay polling ──────────────────────────────────────────────────────────

let pollTimer = null
let polling = false
let pollGeneration = 0
let pollingKey = ''
const stateEtags = new Map()
const historyEtags = new Map()
const relaySyncBookkeeping = new Map()
const POLL_BASE_MS = 2000
const STATE_SINCE_OVERLAP_SEC = 120
const HISTORY_CHUNK_LIMIT = 400
const HISTORY_SYNC_TIMEOUT_MS = 20_000
const HISTORY_MAX_PAGES = 64
const RELAY_SYNC_BASE_MS = 5000
const RELAY_SYNC_MAX_MS = 5 * 60 * 1000
const RELAY_SYNC_TIMEOUT_MS = 15000
const seenStateEvents = new Set()
const historySeen = new Set()
const historyLoadingKeys = new Set()
const historySyncChains = new Map()
let lastStateCreatedAt = 0
let coldBootExhausted = false
let latencySamples = []
const latencySamplesByRelay = new Map()

function recordRelayLatency(ms, relay) {
  latencySamples = appendLatencySample(latencySamples, ms)
  state.relayLatencyMs = averageLatency(latencySamples)
  if (!relay) return
  const next = appendLatencySample(latencySamplesByRelay.get(relay) || [], ms)
  latencySamplesByRelay.set(relay, next)
  state.relayLatencies[relay] = averageLatency(next)
}

function resetRelayLatency() {
  latencySamples = []
  latencySamplesByRelay.clear()
  state.relayLatencyMs = null
  state.relayLatencies = {}
}

function markHistoryEventSeen(id) {
  if (!id) return
  historySeen.add(id)
  if (historySeen.size > HISTORY_SEEN_LIMIT) {
    const keep = [...historySeen].slice(-Math.floor(HISTORY_SEEN_LIMIT / 2))
    historySeen.clear()
    for (const kept of keep) historySeen.add(kept)
  }
}

function mergeNodeHistory(nodeKey, incoming, now = Date.now()) {
  const merged = mergeHistory(state.history[nodeKey] || [], incoming || [], {
    now,
    windowMs: HISTORY_MAX_WINDOW_MS,
    maxPoints: HISTORY_MAX_POINTS,
  })
  state.history[nodeKey] = merged
  return merged
}

function appendHistorySample(nodeKey, sample, now = Date.now()) {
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

function pushHistorySample(nodeKey, snapshot, t) {
  if (!nodeKey || !snapshot) return null
  const sample = compactSample(snapshot, t != null ? { t } : {})
  if (!sample) return null
  appendHistorySample(nodeKey, sample)
  queueHistoryCacheSample(nodeKey, sample)
  return sample
}

function broadcastMachinesMeta() {
  if (!tabSync) return
  tabSync.post({
    type: 'machines',
    machines: toPlain(state.machines),
    ignored: toPlain(state.ignored),
  })
}

function pollStatusMessage() {
  return {
    now: state.now,
    relayConnected: state.relayConnected,
    relayError: state.relayError,
    relayLatencyMs: state.relayLatencyMs,
    relayLatencies: { ...state.relayLatencies },
    relayRev: state.relayRev,
  }
}

function broadcastDelta(message) {
  if (!tabSync) return
  tabSync.post({ type: 'delta', ...message })
}

function applyRelayStatus(message) {
  if (typeof message.relayConnected === 'boolean') {
    state.relayConnected = message.relayConnected
  }
  if (typeof message.relayError === 'string') state.relayError = message.relayError
  if ('relayLatencyMs' in message) state.relayLatencyMs = message.relayLatencyMs
  if (message.relayLatencies && typeof message.relayLatencies === 'object') {
    state.relayLatencies = { ...message.relayLatencies }
  }
  const relayRev = Number(message.relayRev)
  if (Number.isFinite(relayRev) && relayRev > 0) state.relayRev = relayRev
  const now = Number(message.now)
  if (Number.isFinite(now) && now > state.now) state.now = now
}

function applyMachineUpdates(list) {
  if (!Array.isArray(list)) return
  for (const incoming of list) {
    if (!incoming || typeof incoming !== 'object') continue
    let publicKey
    try {
      publicKey = normalizeHex(incoming.publicKey)
    } catch {
      continue
    }
    const existing = state.machines.find((machine) => machine.publicKey === publicKey)
    if (existing) {
      if (incoming.name !== undefined) existing.name = incoming.name
      if (incoming.lastSeen !== undefined) existing.lastSeen = incoming.lastSeen
      if (incoming.summary !== undefined) existing.summary = incoming.summary
    } else {
      state.machines.push({ ...incoming, id: publicKey, publicKey })
    }
  }
}

function applyTabDelta(message) {
  measure('tab.applyDelta', () => {
    if (Array.isArray(message.machines)) applyMachineUpdates(message.machines)
    if (message.snapshots && typeof message.snapshots === 'object') {
      for (const [key, snapshot] of Object.entries(message.snapshots)) {
        if (snapshot && typeof snapshot === 'object') state.snapshots[key] = snapshot
      }
    }
    if (Array.isArray(message.history)) {
      for (const entry of message.history) {
        if (!entry?.nodeKey || !Array.isArray(entry.samples)) continue
        for (const sample of entry.samples) appendHistorySample(entry.nodeKey, sample)
      }
    }
    applyRelayStatus(message)
  })
}

function pruneMachineData(machines) {
  const keep = new Set((machines || []).map((machine) => machine.publicKey))
  const removed = new Set()
  for (const key of Object.keys(state.snapshots)) {
    if (!keep.has(key)) {
      delete state.snapshots[key]
      removed.add(key)
    }
  }
  for (const collection of ['history', 'historyAt', 'historyLoading', 'historyError']) {
    const bucket = state[collection]
    if (!bucket || typeof bucket !== 'object') continue
    for (const key of Object.keys(bucket)) {
      if (!keep.has(key)) {
        delete bucket[key]
        removed.add(key)
      }
    }
  }
  for (const key of removed) {
    dropPendingHistory(key)
    void deleteHistoryCache(key)
  }
}

function applyFullSync(message) {
  if (Array.isArray(message.machines)) {
    state.machines = normalizeMachines(message.machines, Date.now())
    if (!state.machines.some((machine) => machine.id === state.selectedId)) {
      state.selectedId = state.machines[0]?.id || ''
    }
    pruneMachineData(state.machines)
  }
  if (Array.isArray(message.ignored)) state.ignored = normalizeIgnored(message.ignored)
  if (message.snapshots && typeof message.snapshots === 'object') {
    for (const [key, snapshot] of Object.entries(message.snapshots)) {
      if (snapshot && typeof snapshot === 'object') state.snapshots[key] = snapshot
    }
  }
  applyRelayStatus(message)
}

function applyMachinesMeta(message) {
  if (Array.isArray(message.machines)) {
    state.machines = normalizeMachines(message.machines, Date.now())
    if (!state.machines.some((machine) => machine.id === state.selectedId)) {
      state.selectedId = state.machines[0]?.id || ''
    }
    pruneMachineData(state.machines)
    scheduleMachinesPersist()
  }
  if (Array.isArray(message.ignored)) state.ignored = normalizeIgnored(message.ignored)
}

function applyRemoteRelay(message) {
  if (typeof message.relay !== 'string' || message.relay === state.relay) return
  remoteRelayApplying = true
  state.relay = message.relay
  const relayRev = Number(message.relayRev)
  if (Number.isFinite(relayRev) && relayRev > 0) state.relayRev = relayRev
  if (Array.isArray(message.discoveryRelays)) state.discoveryRelays = message.discoveryRelays
  void nextTick(() => {
    remoteRelayApplying = false
  })
}

function sendFullSync() {
  if (!tabSync || !tabLeader) return
  measure('tab.fullSync', () => {
    tabSync.post({
      type: 'full',
      machines: toPlain(state.machines),
      ignored: toPlain(state.ignored),
      snapshots: toPlain(state.snapshots),
      ...pollStatusMessage(),
    })
  })
}

function handleTabMessage(message) {
  if (!message || typeof message !== 'object') return
  recordCount('tab.messages', 1)
  switch (message.type) {
    case 'hello':
      if (tabLeader) sendFullSync()
      break
    case 'request-poll':
      if (tabLeader) void pollStates()
      break
    case 'full':
      applyFullSync(message)
      break
    case 'delta':
      applyTabDelta(message)
      break
    case 'machines':
      applyMachinesMeta(message)
      break
    case 'relay':
      applyRemoteRelay(message)
      break
  }
}

function handleTabLeaderChange(leader) {
  tabLeader = leader
  logEvent('leader', { leader, tabId: tabSync?.id || 'single-tab' })
  if (leader) {
    if (state.identity) {
      restartRelay()
      sendFullSync()
    }
  } else {
    stopRelay()
  }
}

function ensureTabSync() {
  if (!tabSyncSupported()) return null
  if (!tabSync) {
    tabLeader = false
    tabSync = createTabSync({
      onMessage: handleTabMessage,
      onLeaderChange: handleTabLeaderChange,
    })
  }
  return tabSync
}

function stopRelay() {
  if (pollTimer) {
    clearTimeout(pollTimer)
    pollTimer = null
  }
  pollGeneration++
  pollingKey = ''
  stateEtags.clear()
  lastStateCreatedAt = 0
  coldBootExhausted = false
}

function restartRelay() {
  stopRelay()
  if (!state.identity) return
  if (tabSync && !tabLeader) return
  pollingKey = `${state.identity.publicHex}|${state.relay}`
  const generation = pollGeneration
  const tick = async () => {
    if (generation !== pollGeneration) return
    await pollStates()
    if (generation !== pollGeneration) return
    pollTimer = setTimeout(tick, jitterDelay(POLL_BASE_MS, 0.25))
  }
  tick()
}

export function refreshRelay() {
  pollStates()
}

function pruneDiscoveryNow() {
  if (!state.discoveryRelays.length) return
  const next = pruneDiscovery(
    state.discoveryRelays,
    state.relay,
    state.machines,
    state.snapshots,
    state.relayRev,
    Date.now(),
  )
  if (JSON.stringify(next) !== JSON.stringify(state.discoveryRelays)) {
    state.discoveryRelays = next
  }
}

function applyRelaySetResult(machine, result, rev, relays) {
  const data = result?.result || {}
  const appliedRev = Number(data.relay_rev ?? rev)
  const appliedRelays = Array.isArray(data.relays) ? data.relays : relays
  const activeRelay = data.active_relay || state.snapshots[machine.publicKey]?.active_relay || ''
  const snapshot = state.snapshots[machine.publicKey]
  if (snapshot) {
    state.snapshots[machine.publicKey] = {
      ...snapshot,
      relay_rev: appliedRev,
      relays: appliedRelays,
      active_relay: activeRelay,
    }
  }
  return { appliedRev, appliedRelays }
}

async function syncMachineRelays(machine, rev, relays) {
  const snapshot = state.snapshots[machine.publicKey]
  const result = await sendCommand(
    machine,
    'relay.set',
    { rev, relays },
    { timeoutMs: RELAY_SYNC_TIMEOUT_MS },
  )
  if (!result?.ok) return result
  return { ...result, applied: applyRelaySetResult(machine, result, rev, relays) }
}

function reconcileRelays(options = {}) {
  const relays = normalizeRelayList(state.relay)
  if (!relays.length) return []
  const rev = state.relayRev
  const now = Date.now()
  for (const machine of state.machines) {
    const key = machine.publicKey
    const snapshot = state.snapshots[key]
    const book = relaySyncBookkeeping.get(key)
    if (snapshot && !needsRelaySync(snapshot, rev, relays) && book && !book.sending) {
      relaySyncBookkeeping.delete(key)
    }
  }
  const due = planRelaySync(
    state.machines.filter((machine) => isOnline(machine)),
    state.snapshots,
    relaySyncBookkeeping,
    rev,
    relays,
    now,
    { force: options.force === true },
  )
  const pending = []
  for (const machine of due) {
    const key = machine.publicKey
    const nextBook = relaySyncBookkeeping.get(key) || { sending: false, attempts: 0, nextAt: 0 }
    nextBook.sending = true
    nextBook.nextAt = 0
    relaySyncBookkeeping.set(key, nextBook)
    const noteFailure = () => {
      nextBook.sending = false
      nextBook.attempts += 1
      nextBook.nextAt =
        Date.now() +
        relaySyncBackoff(nextBook.attempts, {
          baseMs: RELAY_SYNC_BASE_MS,
          maxMs: RELAY_SYNC_MAX_MS,
        })
    }
    pending.push(
      syncMachineRelays(machine, rev, relays)
        .then((result) => {
          nextBook.sending = false
          if (result?.ok) {
            nextBook.attempts = 0
            nextBook.nextAt = 0
            nextBook.ackedRev = result.applied?.appliedRev ?? rev
            nextBook.ackedRelays = result.applied?.appliedRelays || relays
          } else {
            noteFailure()
          }
          pruneDiscoveryNow()
        })
        .catch(() => {
          noteFailure()
          pruneDiscoveryNow()
        }),
    )
  }
  pruneDiscoveryNow()
  return pending
}

// Manual reconciliation from the node relay card: skip any pending retry
// backoff, send relay.set to every online node that still needs it and refresh
// state afterwards so the card settles without waiting for the next poll.
export async function syncRelaysNow() {
  if (state.relaySyncing) return
  state.relaySyncing = true
  try {
    await Promise.allSettled(reconcileRelays({ force: true }))
    await pollStates()
  } finally {
    state.relaySyncing = false
  }
}

export async function pollStates() {
  if (!state.identity || polling) return
  if (
    typeof document !== 'undefined' &&
    document.visibilityState &&
    document.visibilityState !== 'visible'
  ) {
    return
  }
  if (tabSync && !tabLeader) {
    recordPerf('poll.followerSkip', 0)
    tabSync.post({ type: 'request-poll' })
    return
  }
  const pollStartedAt = perfNow()
  const configured = parseRelays(state.relay)
  if (!configured.length) {
    state.relayError = 'No relay URL configured'
    state.relayConnected = false
    resetRelayLatency()
    broadcastDelta(pollStatusMessage())
    recordPerf('poll.total', perfNow() - pollStartedAt)
    return
  }
  const relays = pollRelays(state.relay, state.discoveryRelays)
  const identity = state.identity
  const admin = normalizeHex(identity.publicHex)
  polling = true
  try {
    const seed = panelSeed(identity)
    const nowSec = Math.floor(Date.now() / 1000)
    const pruneStateEtags = (target) => {
      for (const url of stateEtags.keys()) {
        const hasSameSince = target.since
          ? url.includes(`since=${target.since}`)
          : !url.includes('since=')
        if (!hasSameSince) stateEtags.delete(url)
      }
    }
    const queryOpts = { onLatency: recordRelayLatency, etagCache: stateEtags }
    let events = []
    if (lastStateCreatedAt > 0 || coldBootExhausted) {
      const filter = stateQueryFilter(admin, {
        lastCreatedAt: lastStateCreatedAt,
        nowSec,
        overlapSec: STATE_SINCE_OVERLAP_SEC,
        coldStep: 0,
      })
      pruneStateEtags(filter)
      events = await measureAsync('poll.query', () =>
        queryEvents(relays, filter, queryOpts),
      )
    } else {
      const primary = stateQueryFilter(admin, { nowSec, coldStep: 0 })
      pruneStateEtags(primary)
      for (let step = 0; step < COLD_BOOT_WINDOWS.length; step++) {
        const filter =
          step === 0 ? primary : stateQueryFilter(admin, { nowSec, coldStep: step })
        events = await measureAsync('poll.query', () =>
          queryEvents(relays, filter, queryOpts),
        )
        if (events.length > 0) break
      }
      if (events.length === 0) coldBootExhausted = true
    }
    // Relay pages arrive newest first, so process oldest first to make the
    // newest snapshot win and keep the compact history ordered.
    const ordered = [...events].sort((a, b) => {
      const ta = Number(a.created_at) || 0
      const tb = Number(b.created_at) || 0
      return ta - tb || String(a.id || '').localeCompare(String(b.id || ''))
    })
    const ignoredKeys = new Set(state.ignored.map((entry) => entry.key))
    const token = new TextDecoder()
    const updatedMachines = new Map()
    const updatedSnapshots = {}
    const updatedHistory = new Map()
    const processStartedAt = perfNow()
    let verifyMs = 0
    let decryptMs = 0
    let parseMs = 0
    let fresh = 0
    for (const ev of ordered) {
      let nodeKey
      try {
        nodeKey = ownerHex(ev.owner)
      } catch {
        continue
      }
      // Removed machines stay hidden until explicitly restored, and their
      // events are left unseen so restoring shows the node right away.
      if (ignoredKeys.has(nodeKey)) continue
      if (seenStateEvents.has(ev.id)) continue
      seenStateEvents.add(ev.id)
      fresh++
      if (seenStateEvents.size > SEEN_LIMIT) {
        const keep = [...seenStateEvents].slice(-Math.floor(SEEN_LIMIT / 2))
        seenStateEvents.clear()
        for (const id of keep) seenStateEvents.add(id)
      }
      const verifyStartedAt = perfNow()
      const verified = verifyEvent(ev)
      verifyMs += perfNow() - verifyStartedAt
      if (!verified) continue
      const evCreatedAt = Number(ev.created_at) || 0
      if (evCreatedAt > lastStateCreatedAt) lastStateCreatedAt = evCreatedAt
      try {
        const shared = sharedSecretFor(seed, nodeKey)
        const decryptStartedAt = perfNow()
        const plain = await decryptEnvelope(shared, ev.data)
        decryptMs += perfNow() - decryptStartedAt
        const parseStartedAt = perfNow()
        const snapshot = JSON.parse(token.decode(plain))
        parseMs += perfNow() - parseStartedAt
        if (normalizeHex(snapshot.node_id) !== nodeKey) continue
        const { machine } = recordMachine({
          name: nodeDisplayName(nodeKey),
          publicKey: nodeKey,
          lastSeen: Date.now(),
        })
        updatedMachines.set(machine.publicKey, machine)
        const current = state.snapshots[machine.publicKey]
        if (!current || Number(snapshot.updated_at) >= Number(current.updated_at)) {
          const nextSnapshot = { ...snapshot, receivedAt: Date.now() }
          state.snapshots[machine.publicKey] = nextSnapshot
          updatedSnapshots[machine.publicKey] = nextSnapshot
          rememberSummary(machine, snapshot)
        }
        markHistoryEventSeen(ev.id)
        const sample = pushHistorySample(nodeKey, snapshot)
        if (sample) {
          if (!updatedHistory.has(nodeKey)) updatedHistory.set(nodeKey, [])
          updatedHistory.get(nodeKey).push(sample)
        }
      } catch {
        // Not addressed to us or malformed; ignore this event.
      }
    }
    recordCount('poll.eventsOrdered', ordered.length)
    recordPerf('poll.process', perfNow() - processStartedAt)
    recordPerf('poll.verify', verifyMs)
    recordPerf('poll.decrypt', decryptMs)
    recordPerf('poll.parse', parseMs)
    recordCount('poll.eventsFresh', fresh)
    state.relayError = ''
    state.relayConnected = true
    const nowMs = Date.now()
    if (nowMs - state.now >= CLOCK_TICK_MS) state.now = nowMs
    pruneDiscoveryNow()
    reconcileRelays()
    const broadcastStartedAt = perfNow()
    const delta = pollStatusMessage()
    if (updatedMachines.size) delta.machines = toPlain([...updatedMachines.values()])
    if (Object.keys(updatedSnapshots).length) delta.snapshots = updatedSnapshots
    if (updatedHistory.size) {
      delta.history = [...updatedHistory.entries()].map(([nodeKey, samples]) => ({
        nodeKey,
        samples,
      }))
    }
    broadcastDelta(delta)
    recordPerf('poll.broadcast', perfNow() - broadcastStartedAt)
    return fresh
  } catch (err) {
    state.relayConnected = false
    state.relayError = err?.message || 'Relay unreachable'
    broadcastDelta(pollStatusMessage())
  } finally {
    polling = false
    const now = Date.now()
    if (now - state.now >= CLOCK_TICK_MS) state.now = now
    const pruneStartedAt = perfNow()
    pruneExpiredBrowserState(now)
    recordPerf('poll.prune', perfNow() - pruneStartedAt)
    recordPerf('poll.total', perfNow() - pollStartedAt)
  }
}

// ─── Commands ───────────────────────────────────────────────────────────────

async function nextSeq(admin) {
  const key = `yantr-cmd-seq:${admin}`
  const stored = Number((await kvGet(key)) || 0)
  const seq = Math.max(stored + 1, Date.now() * 1000)
  await kvSet(key, String(seq))
  return seq
}

async function waitForResult(relays, identity, machineKey, shared, cmdId, timeoutMs, cmd = '') {
  const admin = normalizeHex(identity.publicHex)
  const deadline = Date.now() + timeoutMs
  const etagCache = new Map()
  const maxDelayMs = String(cmd || '').startsWith('stack.') ? 3500 : 2500
  let delayMs = 700
  let lastError = ''
  while (Date.now() < deadline) {
    try {
      const events = await queryEvents(
        relays,
        {
          collection: 'yantr/result',
          owner: machineKey,
          labels: ['v1', `admin:${admin}`, `cmd:${cmdId}`],
          limit: 1,
        },
        { etagCache },
      )
      lastError = ''
      for (const ev of events) {
        if (!verifyEvent(ev, machineKey)) continue
        try {
          const plain = await decryptEnvelope(shared, ev.data)
          const result = JSON.parse(new TextDecoder().decode(plain))
          if (result.id === cmdId) return result
        } catch {
          // ignore undecryptable result
        }
      }
    } catch (err) {
      // The command is already published; keep polling through transient
      // relay errors instead of making the user run the action twice.
      lastError = err?.message || String(err)
    }
    const remaining = deadline - Date.now()
    if (remaining <= 0) break
    const waitMs = Math.min(remaining, jitterDelay(delayMs, 0.25))
    await new Promise((r) => setTimeout(r, waitMs))
    delayMs = Math.min(maxDelayMs, Math.round(delayMs * 1.4))
  }
  throw new Error(
    `Timed out waiting for the node to finish ${cmdId}${lastError ? ` (${lastError})` : ''}`,
  )
}

export async function sendCommand(machine, cmd, args = undefined, options = {}) {
  if (!state.identity) throw new Error('No panel identity')
  if (!parseRelays(state.relay).length) throw new Error('No relay URL configured')
  const machineKey = normalizeHex(machine.publicKey)
  const snapshot = state.snapshots[machineKey]
  const relays = commandRelays(
    snapshot?.active_relay,
    state.relay,
    state.discoveryRelays,
  )
  const identity = state.identity
  const seed = panelSeed(identity)
  const admin = normalizeHex(identity.publicHex)
  const shared = sharedSecretFor(seed, machineKey)
  const cmdId = `cmd-${crypto.randomUUID()}`
  const now = Math.floor(Date.now() / 1000)
  const payloadCmd = {
    seq: await nextSeq(admin),
    id: cmdId,
    cmd,
    ts: now,
  }
  if (args !== undefined) payloadCmd.args = args
  const data = await encryptEnvelope(shared, JSON.stringify(payloadCmd))
  const ev = signEvent(seed, {
    collection: 'yantr/cmd',
    created_at: now,
    expires_at: now + commandTTLSeconds(cmd),
    owner: `ed25519:${admin}`,
    labels: ['v1', `to:${machineKey}`],
    blobs: [],
    data,
  })
  try {
    await publishEvent(relays, ev)
  } catch (err) {
    throw new Error(`Could not publish command: ${err?.message || err}`)
  }
  const timeoutMs =
    options.timeoutMs ?? (cmd.startsWith('stack.') ? 10 * 60 * 1000 : 45 * 1000)
  const result = await waitForResult(relays, identity, machineKey, shared, cmdId, timeoutMs, cmd)
  if (!isReadOnlyCommand(cmd)) pollStates()
  return result
}

export async function runCommand(machine, cmd, args = undefined, options = {}) {
  const result = await sendCommand(machine, cmd, args, options)
  if (!result.ok) throw new Error(result.error || 'Command failed')
  return result.result
}

export async function refreshSnapshot(machine, options = {}) {
  const result = await runCommand(machine, 'state.get', undefined, options)
  if (result?.node_id) {
    const receivedAt = Date.now()
    const nextSnapshot = { ...result, receivedAt }
    state.snapshots[machine.publicKey] = nextSnapshot
    const { machine: updated } = recordMachine({
      name: nodeDisplayName(machine.publicKey),
      publicKey: machine.publicKey,
      lastSeen: receivedAt,
    })
    rememberSummary(machine, result)
    const nodeKey = normalizeHex(result.node_id)
    const sample = pushHistorySample(nodeKey, result)
    broadcastDelta({
      machines: toPlain([updated]),
      snapshots: { [updated.publicKey]: nextSnapshot },
      history: sample ? [{ nodeKey, samples: [sample] }] : undefined,
    })
  }
  return result
}

// Rebuilds compact samples from the encrypted state events still retained by
// the relay (the event TTL window). Only the machine being viewed is queried, so
// history loading stays cheap on a larger fleet.
export async function loadHistory(machine, options = {}) {
  if (!state.identity || !machine?.publicKey) return state.history[machine?.publicKey] || []
  const nodeKey = normalizeHex(machine.publicKey)
  if (historyLoadingKeys.has(nodeKey) && !options.force) return state.history[nodeKey] || []
  if (!parseRelays(state.relay).length) return state.history[nodeKey] || []
  const relays = pollRelays(state.relay, state.discoveryRelays)
  const identity = state.identity
  const admin = normalizeHex(identity.publicHex)
  const existing = state.history[nodeKey] || []
  const newestSampleMs = existing.length ? Number(existing[existing.length - 1]?.t) || 0 : 0
  const floorMs = Date.now() - STATE_TTL_SECONDS * 1000
  const sinceMs = newestSampleMs > floorMs ? newestSampleMs - STATE_SINCE_OVERLAP_SEC * 1000 : floorMs
  const since = Math.floor(sinceMs / 1000)
  historyLoadingKeys.add(nodeKey)
  state.historyLoading[nodeKey] = true
  state.historyError[nodeKey] = ''
  try {
    if (historyEtags.size > 32) historyEtags.clear()
    const events = await queryAllEvents(
      relays,
      {
        collection: 'yantr/state',
        owner: nodeKey,
        labels: ['v1', `admin:${admin}`],
        since,
        limit: 100,
      },
      { maxPages: 6, etagCache: historyEtags },
    )
    const seed = panelSeed(identity)
    const shared = sharedSecretFor(seed, nodeKey)
    const token = new TextDecoder()
    const samples = []
    for (const ev of events) {
      if (!ev?.id || historySeen.has(ev.id)) continue
      if (!verifyEvent(ev, nodeKey)) continue
      try {
        const plain = await decryptEnvelope(shared, ev.data)
        const snapshot = JSON.parse(token.decode(plain))
        if (normalizeHex(snapshot.node_id) !== nodeKey) continue
        const sample = compactSample(
          snapshot,
          Number(snapshot.updated_at) > 0
            ? {}
            : ev.created_at
              ? { t: Number(ev.created_at) * 1000 }
              : {},
        )
        if (!sample) continue
        markHistoryEventSeen(ev.id)
        samples.push(sample)
      } catch {
        // Ignore events not addressed to this panel or malformed.
      }
    }
    const now = Date.now()
    mergeNodeHistory(nodeKey, samples, now)
    state.historyAt[nodeKey] = now
    return state.history[nodeKey]
  } catch (err) {
    state.historyError[nodeKey] = err?.message || 'Could not load history'
    return state.history[nodeKey] || []
  } finally {
    historyLoadingKeys.delete(nodeKey)
    state.historyLoading[nodeKey] = false
  }
}

async function fetchHistoryRange(machine, from, to, step) {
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

async function syncNodeHistory(machine, nodeKey, options = {}) {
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
    if (!(state.history[nodeKey] || []).length) {
      return await loadHistory(machine, { force: true })
    }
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

if (typeof document !== 'undefined') {
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') {
      if (!state.identity) return
      if (tabSync) {
        tabSync.enable()
        if (tabLeader) pollStates()
      } else {
        pollStates()
      }
      return
    }
    if (tabSync) tabSync.disable()
    if (machinesDirty) persistMachinesNow()
    void flushPendingHistoryCache()
  })
}
if (typeof window !== 'undefined') {
  window.addEventListener('pagehide', () => {
    if (machinesDirty) persistMachinesNow()
    void flushPendingHistoryCache()
  })
}

export async function startDashboard() {
  await hydrateState()
  pruneExpiredBrowserState(state.now)
  if (state.identity) {
    try {
      panelSeed(state.identity)
    } catch (err) {
      state.identityError = err?.message || 'Stored key is invalid'
    }
    ensureTabSync()
    if (tabSync) {
      tabSync.enable()
      if (tabLeader) restartRelay()
    } else {
      restartRelay()
    }
  }
}

export { fingerprint }
