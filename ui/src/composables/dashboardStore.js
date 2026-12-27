import { reactive, computed } from 'vue'
import { loadIdentity, nodeDisplayName } from '../lib/keys.js'
import { normalizeHex, parseRelays } from '../lib/rabta.js'
import { effectiveRelay } from '../lib/relay.js'
import { decodeDiscovery, relayRevisionFromStorage } from '../lib/relaySync.js'
import {
  isExpired as isExpiredAt,
  OFFLINE_RETENTION_MS,
  pruneIgnoredEntries,
} from '../lib/machineRetention.js'
import { kvDelete, kvGet, kvSet, pruneExpiredKv } from '../lib/idb.js'
import { pruneExpiredHistoryCache } from '../lib/historyCache.js'

export const MACHINES_KEY = 'yantr-machines'
export const SELECTED_KEY = 'yantr-selected-machine'
export const RELAY_KEY = 'yantr-relay'
export const IGNORED_KEY = 'yantr-ignored-nodes'
export const RELAY_REV_KEY = 'yantr-relay-rev'
export const DISCOVERY_KEY = 'yantr-relay-discovery'
// The node answers on request and only publishes a slow heartbeat. Keep a
// machine "online" until well past two heartbeats (matching the agent's
// stateIdleInterval = 5m) so a dropped relay event does not flicker it offline.
export const NODE_HEARTBEAT_MS = 5 * 60 * 1000
export const ONLINE_WINDOW_MS = NODE_HEARTBEAT_MS * 2 + 60 * 1000
export const SEEN_LIMIT = 4000
export const PROTOCOL_VERSION = 'v2'
export const COLLECTION_STATE_TIP = 'yantr/state-tip'
export const COLLECTION_STATE_DATA = 'yantr/state-data'
export const COLLECTION_CMD = 'yantr/cmd'
export const COLLECTION_RESULT_TIP = 'yantr/result-tip'
export const COLLECTION_RESULT_DATA = 'yantr/result-data'
export const COLLECTION_CONFIG = 'yantr/config'
export const RELAY_CONFIG_TTL_SECONDS = 600
export const RELAY_CONFIG_BASE_MS = 60_000
export const HANDSHAKE_TTL_SECONDS = 1200
export const SESSION_MAX_AGE_MS = 30 * 60 * 1000
export const HANDSHAKE_RETRY_MS = 2000
export const HANDSHAKE_SESSION_TIMEOUT_MS = 12_000
export const MAX_RESULT_CHUNKS = 128
// Charts and relative times only need a coarse clock. Updating the reactive
// clock on every poll re-rendered every page every two seconds.
export const CLOCK_TICK_MS = 10_000
// Polling used to persist and sweep IndexedDB on every tick. Node summaries
// only need to survive a reload; structural edits still flush immediately.
export const MACHINES_PERSIST_MIN_MS = 8_000
export const KV_PRUNE_INTERVAL_MS = 60_000
export const LIVE_HISTORY_FLUSH_MS = 30_000

let machinesPersistTimer = null
let machinesPersistedAt = 0
let machinesDirty = false
let lastKvPruneAt = 0

export function normalizeMachines(raw, now = Date.now()) {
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
export function toPlain(value) {
  return JSON.parse(JSON.stringify(value))
}

export function loadRelay() {
  return effectiveRelay(localStorage.getItem(RELAY_KEY))
}

export function normalizeIgnored(raw, now = Date.now()) {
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
  relayHealth: {},
  snapshots: {},
  history: {},
  historyAt: {},
  historyLoading: {},
  historyError: {},
  ignored: [],
  now: Date.now(),
})

export function persistMachinesNow() {
  if (machinesPersistTimer) {
    clearTimeout(machinesPersistTimer)
    machinesPersistTimer = null
  }
  machinesDirty = false
  machinesPersistedAt = Date.now()
  void kvSet(MACHINES_KEY, toPlain(state.machines))
}

export function kvPruneDue(now) {
  if (now - lastKvPruneAt < KV_PRUNE_INTERVAL_MS) return false
  lastKvPruneAt = now
  return true
}

export function flushMachinesIfDirty() {
  if (machinesDirty) persistMachinesNow()
}

export function scheduleMachinesPersist() {
  machinesDirty = true
  if (machinesPersistTimer) return
  const wait = Math.max(0, MACHINES_PERSIST_MIN_MS - (Date.now() - machinesPersistedAt))
  machinesPersistTimer = setTimeout(() => {
    machinesPersistTimer = null
    if (machinesDirty) persistMachinesNow()
  }, wait)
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

// True when no relay is configured (explicitly cleared): install commands then
// carry no BOOTSTRAP_NODES and nodes cannot check in.
export const relayEmpty = computed(() => parseRelays(state.relay).length === 0)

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
export function rememberSummary(machine, snapshot) {
  if (!machine || !snapshot) return
  const containers = Array.isArray(snapshot.containers) ? snapshot.containers : []
  const stacks = Array.isArray(snapshot.stacks) ? snapshot.stacks : []
  machine.summary = {
    host: snapshot.host || null,
    stacks: stacks.length,
    containers: containers.length,
    running: containers.filter((c) => c.state === 'running').length,
    shared: stacks.filter((s) => s.proxy).length,
    version: snapshot.version || '',
    buildTime: Number(snapshot.build_time) || 0,
    relay_rev: snapshot.relay_rev,
    relays: snapshot.relays,
    active_relay: snapshot.active_relay,
    at: Date.now(),
  }
  scheduleMachinesPersist()
}

export function rememberTipSummary(machine, tip) {
  if (!machine || !tip) return
  const summary = tip.summary || {}
  machine.summary = {
    host: summary.host || null,
    stacks: Number(summary.stacks) || 0,
    containers: Number(summary.containers) || 0,
    running: Number(summary.running) || 0,
    shared: Number(summary.shared) || 0,
    version: summary.version || '',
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

