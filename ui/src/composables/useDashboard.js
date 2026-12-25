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
  commandTTLSeconds,
  deriveSeed,
  isReadOnlyCommand,
  normalizeHex,
  ownerHex,
  parseRelays,
  signEvent,
  verifyEvent,
} from '../lib/rabta.js'
import {
  acceptHandshake,
  createHandshakeInit,
  finishHandshake,
  frameKind,
  messageSid,
  sessionDecrypt,
  sessionEncrypt,
  sessionExpired,
} from '../lib/secure.js'
import { createRelayClient } from '../lib/relayClient.js'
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
  decodeDiscovery,
  jitterDelay,
  needsRelaySync,
  nextRelayRevision,
  normalizeRelayList,
  planRelaySync,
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
const PROTOCOL_VERSION = 'v2'
const COLLECTION_STATE_TIP = 'yantr/state-tip'
const COLLECTION_STATE_DATA = 'yantr/state-data'
const COLLECTION_CMD = 'yantr/cmd'
const COLLECTION_RESULT_TIP = 'yantr/result-tip'
const COLLECTION_RESULT_DATA = 'yantr/result-data'
const HANDSHAKE_TTL_SECONDS = 1200
const SESSION_MAX_AGE_MS = 30 * 60 * 1000
const HANDSHAKE_RETRY_MS = 2000
const HANDSHAKE_SESSION_TIMEOUT_MS = 12_000
const MAX_RESULT_CHUNKS = 128
// Charts and relative times only need a coarse clock. Updating the reactive
// clock on every poll re-rendered every page every two seconds.
const CLOCK_TICK_MS = 10_000
// Polling used to persist and sweep IndexedDB on every tick. Node summaries
// only need to survive a reload; structural edits still flush immediately.
const MACHINES_PERSIST_MIN_MS = 8_000
const KV_PRUNE_INTERVAL_MS = 60_000
const LIVE_HISTORY_FLUSH_MS = 30_000

let machinesPersistTimer = null
let machinesPersistedAt = 0
let machinesDirty = false
let lastKvPruneAt = 0
let panelSeedCache = { key: '', seed: null }
let relayClientInstance = null
const panelSessions = new Map()
const activePanelSessions = new Map()
const pendingHandshakes = new Map()
const lastPanelHandshakeAt = new Map()
const sessionWaiters = new Map()
const handshakeInFlight = new Map()
const seenNodeEvents = new Set()
const seenNodeEventOrder = []
const stateTips = new Map()
const snapshotFetching = new Map()
const snapshotSourceIds = new Map()
const decryptedDataEvents = new Map()
const pendingCommands = new Map()
const rpcPending = new Map()
const requestedNodes = new Set()
let rpcCounter = 0
let stateResultPromise = Promise.resolve()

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

// Ed25519 seed cache for signing events; handshake/session keys are derived
// by secure.js directly from the panel identity.
function panelSeed(identity) {
  const key = `${identity?.publicHex || ''}:${identity?.privateB64 || ''}`
  if (panelSeedCache.key === key && panelSeedCache.seed) return panelSeedCache.seed
  const seed = deriveSeed(identity)
  panelSeedCache = { key, seed }
  return seed
}

function getRelayClient() {
  if (!relayClientInstance) {
    relayClientInstance = createRelayClient({
      getRelays: () => state.relay,
      getDiscoveryRelays: () => state.discoveryRelays,
      getKey: () => state.identity?.publicHex || '',
      onLatency: (ms, relay) => recordRelayLatency(ms, relay),
      onActiveChange: (relay) => logEvent('relay.active', { relay }),
    })
  }
  return relayClientInstance
}

function panelSessionKey(nodeKey, sid) {
  return `${nodeKey}|${sid}`
}

function activePanelSession(nodeKey) {
  const sid = activePanelSessions.get(nodeKey)
  if (!sid) return null
  const session = panelSessions.get(panelSessionKey(nodeKey, sid))
  if (!session) return null
  if (sessionExpired(session, Date.now(), SESSION_MAX_AGE_MS)) return null
  return session
}

function panelSessionForEvent(nodeKey, data) {
  const sid = messageSid(data)
  if (!sid) return null
  const session = panelSessions.get(panelSessionKey(nodeKey, sid))
  if (!session) return null
  if (sessionExpired(session, Date.now(), SESSION_MAX_AGE_MS * 2)) return null
  return session
}

function addPanelSession(nodeKey, session) {
  if (!nodeKey || !session) return
  panelSessions.set(panelSessionKey(nodeKey, session.sid), session)
  activePanelSessions.set(nodeKey, session.sid)
  if (panelSessions.size > 64) {
    const now = Date.now()
    for (const [key, existing] of panelSessions) {
      if (existing.sid !== activePanelSessions.get(existing.peer) &&
          sessionExpired(existing, now, SESSION_MAX_AGE_MS * 2)) {
        panelSessions.delete(key)
      }
    }
  }
  resolveSessionWaiters(nodeKey)
}

function resolveSessionWaiters(nodeKey) {
  const waiters = sessionWaiters.get(nodeKey)
  if (!waiters || !waiters.size) return
  const session = activePanelSession(nodeKey)
  if (!session) return
  sessionWaiters.delete(nodeKey)
  for (const waiter of waiters) {
    clearTimeout(waiter.timer)
    waiter.resolve(session)
  }
}

function rejectSessionWaiters(nodeKey, err) {
  const waiters = sessionWaiters.get(nodeKey)
  if (!waiters) return
  sessionWaiters.delete(nodeKey)
  for (const waiter of waiters) {
    clearTimeout(waiter.timer)
    waiter.reject(err)
  }
}

function markSeenNodeEvent(id) {
  if (!id || seenNodeEvents.has(id)) return
  seenNodeEvents.add(id)
  seenNodeEventOrder.push(id)
  if (seenNodeEventOrder.length > SEEN_LIMIT) {
    const keep = Math.floor(SEEN_LIMIT / 2)
    const drop = seenNodeEventOrder.splice(0, seenNodeEventOrder.length - keep)
    for (const old of drop) seenNodeEvents.delete(old)
  }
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
  (id) => {
    void (id ? kvSet(SELECTED_KEY, id) : kvDelete(SELECTED_KEY))
    if (!id) return
    const machine = state.machines.find((item) => item.id === id)
    if (machine) requestSnapshotForMachine(machine)
  },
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
    resetPanelProtocol()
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
    relay_rev: snapshot.relay_rev,
    relays: snapshot.relays,
    active_relay: snapshot.active_relay,
    at: Date.now(),
  }
  scheduleMachinesPersist()
}

function rememberTipSummary(machine, tip) {
  if (!machine || !tip) return
  const summary = tip.summary || {}
  machine.summary = {
    host: summary.host || null,
    stacks: Number(summary.stacks) || 0,
    containers: Number(summary.containers) || 0,
    running: Number(summary.running) || 0,
    shared: Number(summary.shared) || 0,
    buildTime: Number(summary.build_time) || 0,
    relay_rev: summary.relay_rev,
    relays: Array.isArray(summary.relays) ? summary.relays : [],
    active_relay: summary.active_relay || '',
    at: Number(tip.updated_at) > 0 ? Number(tip.updated_at) * 1000 : Date.now(),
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
  panelSeedCache = { key: '', seed: null }
  resetPanelProtocol()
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
const resultEtags = new Map()
const relaySyncBookkeeping = new Map()
const POLL_BASE_MS = 2000
const HISTORY_CHUNK_LIMIT = 400
const HISTORY_SYNC_TIMEOUT_MS = 20_000
const HISTORY_MAX_PAGES = 64
const RELAY_SYNC_BASE_MS = 5000
const RELAY_SYNC_MAX_MS = 5 * 60 * 1000
const RELAY_SYNC_TIMEOUT_MS = 15000
const historyLoadingKeys = new Set()
const historySyncChains = new Map()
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
    stateTips.delete(key)
    snapshotSourceIds.delete(key)
    requestedNodes.delete(key)
    activePanelSessions.delete(key)
    for (const sessionKey of [...panelSessions.keys()]) {
      if (sessionKey.startsWith(`${key}|`)) panelSessions.delete(sessionKey)
    }
    for (const [sid, pending] of pendingHandshakes) {
      if (pending.peer === key) pendingHandshakes.delete(sid)
    }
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

function handleNeedNode(message) {
  if (!tabLeader || typeof message.publicKey !== 'string') return
  let publicKey
  try {
    publicKey = normalizeHex(message.publicKey)
  } catch {
    return
  }
  requestedNodes.add(publicKey)
  void ensureTipSnapshot(publicKey)
}

function rpcCall(method, payload, timeoutMs) {
  if (!tabSync) return Promise.reject(new Error('Tab sync unavailable'))
  const rpcId = `rpc-${++rpcCounter}-${Date.now()}`
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      rpcPending.delete(rpcId)
      reject(new Error('Timed out waiting for the leader tab'))
    }, timeoutMs)
    rpcPending.set(rpcId, { resolve, reject, timer })
    tabSync.post({ type: 'rpc', rpcId, method, ...payload })
  })
}

async function handleTabRpc(message) {
  if (!tabLeader) return
  let response
  try {
    if (message.method === 'command') {
      const machine = state.machines.find((item) => item.publicKey === message.machineKey)
      if (!machine) throw new Error('Unknown node')
      const result = await sendCommand(machine, message.cmd, message.args, message.options || {})
      response = { result }
    } else {
      throw new Error('Unknown RPC method')
    }
  } catch (err) {
    response = { error: err?.message || String(err) }
  }
  tabSync?.post({
    type: 'rpc-result',
    target: message.from,
    rpcId: message.rpcId,
    ...response,
  })
}

function handleTabRpcResult(message) {
  const pending = rpcPending.get(message.rpcId)
  if (!pending) return
  rpcPending.delete(message.rpcId)
  clearTimeout(pending.timer)
  if (message.error) pending.reject(new Error(message.error))
  else pending.resolve(message.result)
}

function handleTabMessage(message) {
  if (!message || typeof message !== 'object') return
  if (message.target && tabSync && message.target !== tabSync.id) return
  recordCount('tab.messages', 1)
  switch (message.type) {
    case 'hello':
      if (tabLeader) sendFullSync()
      break
    case 'request-poll':
      if (tabLeader) void pollStates()
      break
    case 'need-node':
      handleNeedNode(message)
      break
    case 'rpc':
      void handleTabRpc(message)
      break
    case 'rpc-result':
      handleTabRpcResult(message)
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
  resultEtags.clear()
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
    const base = pendingCommands.size > 0 ? 1000 : POLL_BASE_MS
    pollTimer = setTimeout(tick, jitterDelay(base, 0.25))
  }
  tick()
}

export function refreshRelay() {
  pollStates()
}

function relayProfileFor(machine) {
  const snapshot = state.snapshots[machine.publicKey]
  if (snapshot && (snapshot.relay_rev !== undefined || snapshot.relays)) return snapshot
  const summary = summaryFor(machine)
  if (summary && (summary.relay_rev !== undefined || summary.relays)) return summary
  return null
}

function relayProfilesFor(machines) {
  const out = {}
  for (const machine of machines || []) {
    const profile = relayProfileFor(machine)
    if (profile) out[machine.publicKey] = profile
  }
  return out
}

function pruneDiscoveryNow() {
  if (!state.discoveryRelays.length) return
  const next = pruneDiscovery(
    state.discoveryRelays,
    state.relay,
    state.machines,
    relayProfilesFor(state.machines),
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
  const activeRelay =
    data.active_relay || state.snapshots[machine.publicKey]?.active_relay || ''
  const snapshot = state.snapshots[machine.publicKey]
  if (snapshot) {
    state.snapshots[machine.publicKey] = {
      ...snapshot,
      relay_rev: appliedRev,
      relays: appliedRelays,
      active_relay: activeRelay,
    }
  }
  if (machine.summary) {
    machine.summary = {
      ...machine.summary,
      relay_rev: appliedRev,
      relays: appliedRelays,
      active_relay: activeRelay,
    }
    scheduleMachinesPersist()
  }
  return { appliedRev, appliedRelays }
}

async function syncMachineRelays(machine, rev, relays) {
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
  const profiles = relayProfilesFor(state.machines)
  for (const machine of state.machines) {
    const key = machine.publicKey
    const profile = profiles[key]
    const book = relaySyncBookkeeping.get(key)
    if (profile && !needsRelaySync(profile, rev, relays) && book && !book.sending) {
      relaySyncBookkeeping.delete(key)
    }
  }
  const due = planRelaySync(
    state.machines.filter((machine) => isOnline(machine)),
    profiles,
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

function resetPanelProtocol() {
  panelSessions.clear()
  activePanelSessions.clear()
  pendingHandshakes.clear()
  lastPanelHandshakeAt.clear()
  for (const [, waiters] of sessionWaiters) {
    for (const waiter of waiters) {
      clearTimeout(waiter.timer)
      waiter.reject(new Error('Panel identity changed'))
    }
  }
  sessionWaiters.clear()
  handshakeInFlight.clear()
  seenNodeEvents.clear()
  seenNodeEventOrder.length = 0
  stateTips.clear()
  snapshotFetching.clear()
  snapshotSourceIds.clear()
  decryptedDataEvents.clear()
  requestedNodes.clear()
  for (const [, pending] of pendingCommands) {
    clearTimeout(pending.timer)
    pending.reject(new Error('Panel identity changed'))
  }
  pendingCommands.clear()
  for (const [, pending] of rpcPending) {
    clearTimeout(pending.timer)
    pending.reject(new Error('Panel identity changed'))
  }
  rpcPending.clear()
  relayClientInstance?.reset()
}

function adminLabel() {
  return `admin:${normalizeHex(state.identity.publicHex)}`
}

function nodeActiveRelay(nodeKey) {
  const snapshot = state.snapshots[nodeKey]
  if (snapshot?.active_relay) return snapshot.active_relay
  const machine = state.machines.find((item) => item.publicKey === nodeKey)
  return machine?.summary?.active_relay || ''
}

function signAdminEvent(collection, labels, ttlSeconds, data) {
  const identity = state.identity
  if (!identity) throw new Error('No panel identity')
  const seed = panelSeed(identity)
  const admin = normalizeHex(identity.publicHex)
  const now = Math.floor(Date.now() / 1000)
  return signEvent(seed, {
    collection,
    created_at: now,
    expires_at: now + ttlSeconds,
    owner: `ed25519:${admin}`,
    labels,
    blobs: [],
    data,
  })
}

function failSessionWaiters(nodeKey, err) {
  const waiters = sessionWaiters.get(nodeKey)
  if (!waiters) return
  sessionWaiters.delete(nodeKey)
  for (const waiter of waiters) {
    clearTimeout(waiter.timer)
    waiter.reject(err)
  }
}

function startPanelHandshake(machineOrKey) {
  const nodeKey = normalizeHex(
    typeof machineOrKey === 'string' ? machineOrKey : machineOrKey?.publicKey,
  )
  if (tabSync && !tabLeader) {
    return Promise.reject(new Error('Only the leader tab handshakes'))
  }
  const existing = handshakeInFlight.get(nodeKey)
  if (existing && Date.now() - existing.startedAt < HANDSHAKE_RETRY_MS) {
    return existing.promise
  }
  const lastAt = lastPanelHandshakeAt.get(nodeKey) || 0
  if (Date.now() - lastAt < HANDSHAKE_RETRY_MS) {
    return Promise.resolve()
  }
  try {
    const identity = state.identity
    if (!identity) throw new Error('No panel identity')
    const nowSec = Math.floor(Date.now() / 1000)
    const { frame, pending } = createHandshakeInit(identity, nodeKey, nowSec)
    const cutoff = Date.now() - HANDSHAKE_TTL_SECONDS * 1000
    for (const [sid, entry] of pendingHandshakes) {
      if (entry.createdAt < cutoff) pendingHandshakes.delete(sid)
    }
    pendingHandshakes.set(frame.sid, { peer: nodeKey, pending, createdAt: Date.now() })
    lastPanelHandshakeAt.set(nodeKey, Date.now())
    const ev = signAdminEvent(
      COLLECTION_CMD,
      [PROTOCOL_VERSION, `to:${nodeKey}`],
      HANDSHAKE_TTL_SECONDS,
      frame,
    )
    const record = { startedAt: Date.now(), promise: null }
    record.promise = getRelayClient()
      .publishEvent(ev, nodeActiveRelay(nodeKey))
      .catch((err) => {
        pendingHandshakes.delete(frame.sid)
        throw err
      })
      .finally(() => {
        if (handshakeInFlight.get(nodeKey) === record) handshakeInFlight.delete(nodeKey)
      })
    handshakeInFlight.set(nodeKey, record)
    return record.promise
  } catch (err) {
    return Promise.reject(err)
  }
}

function ensurePanelSession(machineOrKey) {
  const nodeKey = normalizeHex(
    typeof machineOrKey === 'string' ? machineOrKey : machineOrKey?.publicKey,
  )
  const existing = activePanelSession(nodeKey)
  if (existing) return Promise.resolve(existing)
  if (tabSync && !tabLeader) return Promise.reject(new Error('Follower cannot handshake'))
  return new Promise((resolve, reject) => {
    let waiters = sessionWaiters.get(nodeKey)
    if (!waiters) {
      waiters = new Set()
      sessionWaiters.set(nodeKey, waiters)
    }
    const waiter = { resolve, reject, timer: null }
    waiter.timer = setTimeout(() => {
      const set = sessionWaiters.get(nodeKey)
      if (set) {
        set.delete(waiter)
        if (!set.size) sessionWaiters.delete(nodeKey)
      }
      reject(new Error('Handshake with node timed out'))
    }, HANDSHAKE_SESSION_TIMEOUT_MS)
    waiters.add(waiter)
    startPanelHandshake(machineOrKey).catch((err) => {
      failSessionWaiters(nodeKey, err)
    })
  })
}

function decodeBase64Bytes(text) {
  const binary = atob(String(text || ''))
  const out = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i++) out[i] = binary.charCodeAt(i)
  return out
}

function concatBase64Slices(slices) {
  const parts = slices.map(decodeBase64Bytes)
  let total = 0
  for (const part of parts) total += part.length
  const out = new Uint8Array(total)
  let offset = 0
  for (const part of parts) {
    out.set(part, offset)
    offset += part.length
  }
  return out
}

async function decryptDataEvent(ev, collection, nodeKey) {
  if (!ev?.id) throw new Error('Missing data event')
  const cached = decryptedDataEvents.get(ev.id)
  if (cached && cached.collection === collection && cached.nodeKey === nodeKey) {
    return cached.plain
  }
  const owner = ownerHex(ev.owner)
  if (owner !== nodeKey) throw new Error('Data event owner mismatch')
  if (!verifyEvent(ev, nodeKey)) throw new Error('Data event signature failed')
  const session = panelSessionForEvent(nodeKey, ev.data)
  if (!session) throw new Error('Missing session for data event')
  const plain = await sessionDecrypt(session, collection, ev.data)
  if (decryptedDataEvents.size >= 512) {
    decryptedDataEvents.delete(decryptedDataEvents.keys().next().value)
  }
  decryptedDataEvents.set(ev.id, { collection, nodeKey, plain })
  return plain
}

async function fetchStateChunks(nodeKey, events) {
  const order = []
  let parts = null
  for (const ev of events) {
    const plain = await decryptDataEvent(ev, COLLECTION_STATE_DATA, nodeKey)
    const chunk = JSON.parse(new TextDecoder().decode(plain))
    if (!chunk || chunk.kind !== 'state_data' || normalizeHex(chunk.id || '') !== nodeKey) {
      throw new Error('Invalid state chunk')
    }
    if (!Number.isInteger(Number(chunk.part)) || !Number.isInteger(Number(chunk.parts))) {
      throw new Error('Invalid state chunk index')
    }
    if (parts == null) parts = Number(chunk.parts)
    else if (parts !== Number(chunk.parts)) throw new Error('State chunk count mismatch')
    if (Number(chunk.part) < 0 || Number(chunk.part) >= parts) {
      throw new Error('State chunk index out of range')
    }
    order[Number(chunk.part)] = chunk.data
  }
  if (!parts || order.length < parts || order.some((item) => typeof item !== 'string')) {
    throw new Error('Incomplete state chunks')
  }
  return order
}

function ensureTipSnapshot(nodeKey, relayHint = '') {
  const key = normalizeHex(nodeKey)
  const tip = stateTips.get(key)
  if (!tip || !Array.isArray(tip.ids) || !tip.ids.length) return Promise.resolve()
  const sourceKey = tip.ids.join(',')
  if (state.snapshots[key] && snapshotSourceIds.get(key) === sourceKey) {
    return Promise.resolve()
  }
  const existing = snapshotFetching.get(key)
  if (existing) return existing
  const promise = (async () => {
    const events = await Promise.all(
      tip.ids.map((id) => getRelayClient().fetchEvent(id, relayHint || tip.relay)),
    )
    const slices = await fetchStateChunks(key, events)
    const bytes = concatBase64Slices(slices)
    const snapshot = JSON.parse(new TextDecoder().decode(bytes))
    if (normalizeHex(snapshot?.node_id || '') !== key) {
      throw new Error('State node mismatch')
    }
    const receivedAt = Date.now()
    const nextSnapshot = { ...snapshot, receivedAt }
    state.snapshots[key] = nextSnapshot
    snapshotSourceIds.set(key, sourceKey)
    const machine = state.machines.find((item) => item.publicKey === key)
    if (machine) {
      machine.lastSeen = receivedAt
      rememberSummary(machine, snapshot)
    }
    const sample = pushHistorySample(key, snapshot)
    broadcastDelta({
      machines: machine ? toPlain([machine]) : undefined,
      snapshots: { [key]: nextSnapshot },
      history: sample ? [{ nodeKey: key, samples: [sample] }] : undefined,
    })
    const latest = stateTips.get(key)
    if (latest && latest.ids?.join(',') !== sourceKey) {
      void ensureTipSnapshot(key, latest.relay)
    }
  })()
    .catch((err) => {
      logEvent('state.fetch.failed', { node: key, error: err?.message || String(err) })
    })
    .finally(() => {
      if (snapshotFetching.get(key) === promise) snapshotFetching.delete(key)
    })
  snapshotFetching.set(key, promise)
  return promise
}

function requestSnapshotForMachine(machine) {
  if (!machine?.publicKey) return
  let nodeKey
  try {
    nodeKey = normalizeHex(machine.publicKey)
  } catch {
    return
  }
  if (tabSync && !tabLeader) {
    tabSync.post({ type: 'need-node', publicKey: nodeKey })
    return
  }
  requestedNodes.add(nodeKey)
  void ensureTipSnapshot(nodeKey)
}

async function deliverResultTip(nodeKey, tip, relayHint) {
  const pending = pendingCommands.get(tip.id)
  if (!pending || pending.machineKey !== nodeKey) return
  let result
  try {
    if (!Array.isArray(tip.chunk_ids) || !tip.chunk_ids.length) {
      throw new Error('Missing result chunks')
    }
    const events = await Promise.all(
      tip.chunk_ids.map((id) => getRelayClient().fetchEvent(id, relayHint)),
    )
    const order = []
    let parts = null
    for (const ev of events) {
      const plain = await decryptDataEvent(ev, COLLECTION_RESULT_DATA, nodeKey)
      const chunk = JSON.parse(new TextDecoder().decode(plain))
      if (!chunk || chunk.kind !== 'result_data' || chunk.id !== tip.id) {
        throw new Error('Invalid result chunk')
      }
      if (!Number.isInteger(Number(chunk.part)) || !Number.isInteger(Number(chunk.parts))) {
        throw new Error('Invalid result chunk index')
      }
      if (parts == null) parts = Number(chunk.parts)
      else if (parts !== Number(chunk.parts)) throw new Error('Result chunk count mismatch')
      if (Number(chunk.part) < 0 || Number(chunk.part) >= parts) {
        throw new Error('Result chunk index out of range')
      }
      order[Number(chunk.part)] = chunk.data
    }
    if (!parts || order.length < parts || order.some((item) => typeof item !== 'string')) {
      throw new Error('Incomplete result chunks')
    }
    const bytes = concatBase64Slices(order)
    result = JSON.parse(new TextDecoder().decode(bytes))
  } catch (err) {
    if (pendingCommands.get(tip.id) === pending) {
      pendingCommands.delete(tip.id)
      clearTimeout(pending.timer)
      pending.reject(err)
    }
    return
  }
  if (pendingCommands.get(tip.id) !== pending) return
  pendingCommands.delete(tip.id)
  clearTimeout(pending.timer)
  pending.resolve({ id: tip.id, ok: !!tip.ok, result, error: tip.error || '' })
}

async function processResultTipEvents(events, relay) {
  const ordered = [...events].sort((a, b) => {
    const ta = Number(a.created_at) || 0
    const tb = Number(b.created_at) || 0
    return ta - tb || String(a.id || '').localeCompare(String(b.id || ''))
  })
  const decoder = new TextDecoder()
  for (const ev of ordered) {
    if (!ev?.id || seenNodeEvents.has(ev.id)) continue
    let nodeKey
    try {
      nodeKey = ownerHex(ev.owner)
    } catch {
      markSeenNodeEvent(ev.id)
      continue
    }
    if (frameKind(ev.data) !== 'msg') {
      markSeenNodeEvent(ev.id)
      continue
    }
    if (!verifyEvent(ev, nodeKey)) {
      markSeenNodeEvent(ev.id)
      continue
    }
    const session = panelSessionForEvent(nodeKey, ev.data)
    if (!session) {
      markSeenNodeEvent(ev.id)
      continue
    }
    try {
      const plain = await sessionDecrypt(session, COLLECTION_RESULT_TIP, ev.data)
      const tip = JSON.parse(decoder.decode(plain))
      markSeenNodeEvent(ev.id)
      if (tip?.kind === 'result_tip' && typeof tip.id === 'string') {
        void deliverResultTip(nodeKey, tip, relay)
      }
    } catch {
      markSeenNodeEvent(ev.id)
    }
  }
}

async function processStateTipEvents(events, relay) {
  const ordered = [...events].sort((a, b) => {
    const ta = Number(a.created_at) || 0
    const tb = Number(b.created_at) || 0
    return ta - tb || String(a.id || '').localeCompare(String(b.id || ''))
  })
  const ignored = new Set(state.ignored.map((entry) => entry.key))
  const changedMachines = new Map()
  const decoder = new TextDecoder()
  const identity = state.identity
  const admin = normalizeHex(identity.publicHex)
  const handleControl = async (ev, nodeKey) => {
    if (!verifyEvent(ev, nodeKey)) {
      markSeenNodeEvent(ev.id)
      return
    }
    const kind = frameKind(ev.data)
    if (kind === 'hs_init') {
      if (String(ev.data?.to || '').toLowerCase() !== admin) {
        markSeenNodeEvent(ev.id)
        return
      }
      let frame
      try {
        const nowSec = Math.floor(Date.now() / 1000)
        const accepted = acceptHandshake(identity, ev.data, nowSec)
        frame = accepted.frame
        addPanelSession(nodeKey, accepted.session)
      } catch (err) {
        markSeenNodeEvent(ev.id)
        logEvent('handshake.init.failed', { node: nodeKey, error: err?.message || String(err) })
        return
      }
      try {
        const respEv = signAdminEvent(
          COLLECTION_CMD,
          [PROTOCOL_VERSION, `to:${nodeKey}`],
          HANDSHAKE_TTL_SECONDS,
          frame,
        )
        await getRelayClient().publishEvent(respEv, relay)
      } catch (err) {
        // Leave unseen so the next poll retries this init instead of losing it.
        logEvent('handshake.init.publish.failed', { node: nodeKey, error: err?.message || String(err) })
        return
      }
      markSeenNodeEvent(ev.id)
      return
    }
    if (kind === 'hs_resp') {
      const pending = pendingHandshakes.get(ev.data?.sid)
      if (!pending || pending.peer !== nodeKey) {
        markSeenNodeEvent(ev.id)
        return
      }
      try {
        const session = finishHandshake(identity, pending.pending, ev.data)
        pendingHandshakes.delete(ev.data.sid)
        addPanelSession(nodeKey, session)
      } catch (err) {
        logEvent('handshake.resp.failed', { node: nodeKey, error: err?.message || String(err) })
      }
      markSeenNodeEvent(ev.id)
    }
  }
  const nodesNeedingSnapshot = new Set()
  // Only the newest hs_init per node in this batch is worth answering.
  // Answering a whole TTL backlog oldest-first guarantees responses arrive
  // after the node moved on; ordered is ascending, so last write wins.
  const latestInitByNode = new Map()
  for (const ev of ordered) {
    if (frameKind(ev.data) !== 'hs_init' || !ev?.id || seenNodeEvents.has(ev.id)) continue
    try {
      latestInitByNode.set(ownerHex(ev.owner), ev.id)
    } catch {
      // Marked seen in the main loop below.
    }
  }
  // Controls first so a handshake response in the same batch unlocks msgs.
  for (const ev of ordered) {
    const kind = frameKind(ev.data)
    if (kind !== 'hs_init' && kind !== 'hs_resp') continue
    if (!ev?.id || seenNodeEvents.has(ev.id)) continue
    let nodeKey
    try {
      nodeKey = ownerHex(ev.owner)
    } catch {
      markSeenNodeEvent(ev.id)
      continue
    }
    if (ignored.has(nodeKey)) continue
    if (kind === 'hs_init' && latestInitByNode.get(nodeKey) !== ev.id) {
      markSeenNodeEvent(ev.id)
      continue
    }
    await handleControl(ev, nodeKey)
  }
  for (const ev of ordered) {
    if (frameKind(ev.data) !== 'msg') continue
    if (!ev?.id || seenNodeEvents.has(ev.id)) continue
    let nodeKey
    try {
      nodeKey = ownerHex(ev.owner)
    } catch {
      markSeenNodeEvent(ev.id)
      continue
    }
    if (ignored.has(nodeKey)) continue
    if (!verifyEvent(ev, nodeKey)) {
      markSeenNodeEvent(ev.id)
      continue
    }
    const session = panelSessionForEvent(nodeKey, ev.data)
    if (!session) {
      markSeenNodeEvent(ev.id)
      const machine = state.machines.find((item) => item.publicKey === nodeKey)
      void startPanelHandshake(machine || nodeKey).catch(() => {})
      continue
    }
    try {
      const plain = await sessionDecrypt(session, COLLECTION_STATE_TIP, ev.data)
      const tip = JSON.parse(decoder.decode(plain))
      markSeenNodeEvent(ev.id)
      if (tip?.kind !== 'state_tip') continue
      const nodeId = normalizeHex(tip.node_id || nodeKey)
      if (nodeId !== nodeKey) continue
      const { machine } = recordMachine({
        name: nodeDisplayName(nodeKey),
        publicKey: nodeKey,
        lastSeen: Date.now(),
      })
      changedMachines.set(nodeKey, machine)
      rememberTipSummary(machine, tip)
      const ids = Array.isArray(tip.state_event_ids)
        ? tip.state_event_ids.filter((id) => typeof id === 'string' && id)
        : []
      stateTips.set(nodeKey, { ids, updatedAt: Number(tip.updated_at) || 0, relay })
      if (ids.length && (state.selectedId === machine.id || requestedNodes.has(nodeKey))) {
        nodesNeedingSnapshot.add(nodeKey)
      }
    } catch (err) {
      markSeenNodeEvent(ev.id)
      logEvent('state.tip.failed', { node: nodeKey, error: err?.message || String(err) })
    }
  }
  for (const nodeKey of nodesNeedingSnapshot) {
    const latest = stateTips.get(nodeKey)
    if (latest) void ensureTipSnapshot(nodeKey, latest.relay)
  }
  return changedMachines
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
  polling = true
  try {
    const admin = normalizeHex(state.identity.publicHex)
    const queryStarted = perfNow()
    const stateRes = await getRelayClient().queryEvents(
      {
        collection: COLLECTION_STATE_TIP,
        labels: [PROTOCOL_VERSION, `admin:${admin}`],
        limit: 100,
      },
      { etagCache: stateEtags },
    )
    const stateQueryMs = perfNow() - queryStarted
    recordPerf('poll.stateQuery', stateQueryMs)
    recordCount('poll.eventsOrdered', stateRes.events.length)
    const processStarted = perfNow()
    const changedMachines = await processStateTipEvents(stateRes.events, stateRes.relay)
    let resultEvents = 0
    if (pendingCommands.size > 0) {
      const resultStarted = perfNow()
      const resultRes = await getRelayClient().queryEvents(
        {
          collection: COLLECTION_RESULT_TIP,
          labels: [PROTOCOL_VERSION, `admin:${admin}`],
          limit: 100,
        },
        { etagCache: resultEtags },
      )
      recordPerf('poll.resultQuery', perfNow() - resultStarted)
      resultEvents = resultRes.events.length
      await processResultTipEvents(resultRes.events, resultRes.relay)
    }
    recordCount('poll.resultEvents', resultEvents)
    recordPerf('poll.process', perfNow() - processStarted)
    state.relayError = ''
    state.relayConnected = true
    const nowMs = Date.now()
    if (nowMs - state.now >= CLOCK_TICK_MS) state.now = nowMs
    pruneDiscoveryNow()
    reconcileRelays()
    const broadcastStartedAt = perfNow()
    const delta = pollStatusMessage()
    if (changedMachines.size) {
      delta.machines = toPlain([...changedMachines.values()])
    }
    broadcastDelta(delta)
    recordPerf('poll.broadcast', perfNow() - broadcastStartedAt)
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

function commandTimeoutMs(cmd, options = {}) {
  return options.timeoutMs ?? (String(cmd || '').startsWith('stack.') ? 10 * 60 * 1000 : 45 * 1000)
}

export async function sendCommand(machine, cmd, args = undefined, options = {}) {
  if (!state.identity) throw new Error('No panel identity')
  if (!parseRelays(state.relay).length) throw new Error('No relay URL configured')
  const machineKey = normalizeHex(machine.publicKey)
  const timeoutMs = commandTimeoutMs(cmd, options)
  if (tabSync && !tabLeader) {
    return rpcCall(
      'command',
      { machineKey, cmd, args, options },
      timeoutMs + HANDSHAKE_SESSION_TIMEOUT_MS + 10000,
    )
  }
  const session = await ensurePanelSession(machine)
  const identity = state.identity
  const seed = panelSeed(identity)
  const admin = normalizeHex(identity.publicHex)
  const cmdId = `cmd-${crypto.randomUUID()}`
  const now = Math.floor(Date.now() / 1000)
  const payloadCmd = {
    seq: await nextSeq(admin),
    id: cmdId,
    cmd,
    ts: now,
  }
  if (args !== undefined) payloadCmd.args = args
  const plaintext = new TextEncoder().encode(JSON.stringify(payloadCmd))
  const data = await sessionEncrypt(session, COLLECTION_CMD, plaintext)
  const ev = signEvent(seed, {
    collection: COLLECTION_CMD,
    created_at: now,
    expires_at: now + commandTTLSeconds(cmd),
    owner: `ed25519:${admin}`,
    labels: [PROTOCOL_VERSION, `to:${machineKey}`],
    blobs: [],
    data,
  })
  const resultPromise = new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      pendingCommands.delete(cmdId)
      reject(new Error(`Timed out waiting for the node to finish ${cmdId}`))
    }, timeoutMs)
    pendingCommands.set(cmdId, { resolve, reject, timer, machineKey })
  })
  try {
    await getRelayClient().publishEvent(ev, nodeActiveRelay(machineKey))
  } catch (err) {
    const pending = pendingCommands.get(cmdId)
    if (pending) {
      clearTimeout(pending.timer)
      pendingCommands.delete(cmdId)
    }
    throw new Error(`Could not publish command: ${err?.message || err}`)
  }
  const result = await resultPromise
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
    const selected = state.machines.find((machine) => machine.id === state.selectedId)
    if (selected) requestSnapshotForMachine(selected)
  }
}

export { fingerprint }
