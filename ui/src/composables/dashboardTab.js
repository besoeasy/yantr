import { nextTick } from 'vue'
import { normalizeHex } from '../lib/rabta.js'
import { logEvent, measure, recordCount } from '../lib/diag.js'
import { createTabSync, tabSyncSupported } from '../lib/tabSync.js'
import {
  state,
  normalizeMachines,
  normalizeIgnored,
  scheduleMachinesPersist,
  toPlain,
  summaryFor,
} from './dashboardStore.js'
import { appendHistorySample, dropPendingHistory } from './dashboardHistory.js'
import { deleteHistoryCache } from '../lib/historyCache.js'
import { clearEventCache } from '../lib/eventCache.js'
import {
  activePanelSessions,
  panelSessions,
  pendingHandshakes,
  requestSnapshotForMachine,
  requestedNodes,
  snapshotSourceIds,
  stateTips,
} from './dashboardProtocol.js'
import { pollStates, pollStatusMessage, restartRelay, stopRelay } from './dashboardRelay.js'
import { sendCommand } from './dashboardCommands.js'

export let tabSync = null
export let tabLeader = true
export let remoteRelayApplying = false
const rpcPending = new Map()
let rpcCounter = 0

export function broadcastMachinesMeta() {
  if (!tabSync) return
  tabSync.post({
    type: 'machines',
    machines: toPlain(state.machines),
    ignored: toPlain(state.ignored),
  })
}

export function broadcastDelta(message) {
  if (!tabSync) return
  tabSync.post({ type: 'delta', ...message })
}

export function applyRelayStatus(message) {
  if (typeof message.relayConnected === 'boolean') {
    state.relayConnected = message.relayConnected
  }
  if (typeof message.relayError === 'string') state.relayError = message.relayError
  if ('relayLatencyMs' in message) state.relayLatencyMs = message.relayLatencyMs
  if (message.relayLatencies && typeof message.relayLatencies === 'object') {
    state.relayLatencies = { ...message.relayLatencies }
  }
  if (message.relayHealth && typeof message.relayHealth === 'object') {
    state.relayHealth = message.relayHealth
  }
  const relayRev = Number(message.relayRev)
  if (Number.isFinite(relayRev) && relayRev > 0) state.relayRev = relayRev
  const now = Number(message.now)
  if (Number.isFinite(now) && now > state.now) state.now = now
}

export function applyMachineUpdates(list) {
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

export function applyTabDelta(message) {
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

export function pruneMachineData(machines) {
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
    void clearEventCache(key)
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

export function applyFullSync(message) {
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

export function applyMachinesMeta(message) {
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

export function applyRemoteRelay(message) {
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

export function sendFullSync() {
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

export function handleNeedNode(message) {
  if (!tabLeader || typeof message.publicKey !== 'string') return
  let publicKey
  try {
    publicKey = normalizeHex(message.publicKey)
  } catch {
    return
  }
  requestSnapshotForMachine({ publicKey })
}

export function rpcCall(method, payload, timeoutMs) {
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

export async function handleTabRpc(message) {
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

export function rejectPendingRpc(err) {
  for (const [, pending] of rpcPending) {
    clearTimeout(pending.timer)
    pending.reject(err)
  }
  rpcPending.clear()
}

export function handleTabRpcResult(message) {
  const pending = rpcPending.get(message.rpcId)
  if (!pending) return
  rpcPending.delete(message.rpcId)
  clearTimeout(pending.timer)
  if (message.error) pending.reject(new Error(message.error))
  else pending.resolve(message.result)
}

export function handleTabMessage(message) {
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

export function handleTabLeaderChange(leader) {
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

export function ensureTabSync() {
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

