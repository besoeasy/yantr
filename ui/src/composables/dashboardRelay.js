import { parseRelays } from '../lib/rabta.js'
import { normalizeHex } from '../lib/rabta.js'
import {
  needsRelaySync,
  normalizeRelayList,
  planRelaySync,
  pruneDiscovery,
  relaySyncBackoff,
} from '../lib/relaySync.js'
import { jitterDelay } from '../lib/relaySync.js'
import { measure } from '../lib/diag.js'
import { perfNow, recordCount, recordPerf } from '../lib/diag.js'
import {
  CLOCK_TICK_MS,
  COLLECTION_RESULT_TIP,
  COLLECTION_STATE_TIP,
  PROTOCOL_VERSION,
  isOnline,
  scheduleMachinesPersist,
  state,
  summaryFor,
  toPlain,
} from './dashboardStore.js'
import { getRelayClient, resetRelayLatency } from './dashboardRelayClient.js'
import { pendingCommands, takeSnapshotRequests } from './dashboardProtocol.js'
import { processResultTipEvents, processStateTipEvents } from './dashboardTips.js'
import { broadcastDelta, tabLeader, tabSync } from './dashboardTab.js'
import { refreshSnapshot, sendCommand } from './dashboardCommands.js'
import { pruneExpiredBrowserState } from './dashboardMachines.js'
import { startRelayConfigBeacon, stopRelayConfigBeacon } from './dashboardConfig.js'

const POLL_BASE_MS = 2000
const RELAY_SYNC_BASE_MS = 5000
const RELAY_SYNC_MAX_MS = 5 * 60 * 1000
const RELAY_SYNC_TIMEOUT_MS = 15000
let pollTimer = null
let polling = false
let pollGeneration = 0
let pollingKey = ''
const stateEtags = new Map()
const resultEtags = new Map()
const snapshotRefreshing = new Set()
export const relaySyncBookkeeping = new Map()

export function pollStatusMessage() {
  return {
    now: state.now,
    relayConnected: state.relayConnected,
    relayError: state.relayError,
    relayLatencyMs: state.relayLatencyMs,
    relayLatencies: { ...state.relayLatencies },
    relayHealth: toPlain(state.relayHealth),
    relayRev: state.relayRev,
  }
}



export function stopRelay() {
  stopRelayConfigBeacon()
  if (pollTimer) {
    clearTimeout(pollTimer)
    pollTimer = null
  }
  pollGeneration++
  pollingKey = ''
  stateEtags.clear()
  resultEtags.clear()
}

export function restartRelay() {
  stopRelay()
  if (!state.identity) return
  if (tabSync && !tabLeader) return
  startRelayConfigBeacon({ isLeader: () => !tabSync || tabLeader })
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

export function relayProfileFor(machine) {
  const snapshot = state.snapshots[machine.publicKey]
  if (snapshot && (snapshot.relay_rev !== undefined || snapshot.relays)) return snapshot
  const summary = summaryFor(machine)
  if (summary && (summary.relay_rev !== undefined || summary.relays)) return summary
  return null
}

export function relayProfilesFor(machines) {
  const out = {}
  for (const machine of machines || []) {
    const profile = relayProfileFor(machine)
    if (profile) out[machine.publicKey] = profile
  }
  return out
}

export function pruneDiscoveryNow() {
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

export function applyRelaySetResult(machine, result, rev, relays) {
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

export async function syncMachineRelays(machine, rev, relays) {
  const result = await sendCommand(
    machine,
    'relay.set',
    { rev, relays },
    { timeoutMs: RELAY_SYNC_TIMEOUT_MS },
  )
  if (!result?.ok) return result
  return { ...result, applied: applyRelaySetResult(machine, result, rev, relays) }
}

export function reconcileRelays(options = {}) {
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

function refreshRequestedSnapshots() {
  const keys = takeSnapshotRequests()
  for (const nodeKey of keys) {
    if (snapshotRefreshing.has(nodeKey)) continue
    const machine = state.machines.find((item) => item.publicKey === nodeKey)
    if (!machine) continue
    snapshotRefreshing.add(nodeKey)
    void refreshSnapshot(machine, { timeoutMs: 15000 })
      .catch(() => {})
      .finally(() => snapshotRefreshing.delete(nodeKey))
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
  polling = true
  void getRelayClient().flushOutbox().catch(() => {})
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
    refreshRequestedSnapshots()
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
    state.relayHealth = getRelayClient().relayHealth()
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

