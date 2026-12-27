import { normalizeHex } from '../lib/rabta.js'
import {
  isExpired as isExpiredAt,
  pruneIgnoredEntries,
} from '../lib/machineRetention.js'
import { emailStorageKey } from '../lib/access.js'
import { kvDelete, pruneExpiredKv } from '../lib/idb.js'
import { deleteHistoryCache, pruneExpiredHistoryCache } from '../lib/historyCache.js'
import { clearEventCache, pruneEventCache } from '../lib/eventCache.js'
import { kvPruneDue, persistMachinesNow, state } from './dashboardStore.js'
import { dropPendingHistory } from './dashboardHistory.js'
import { broadcastMachinesMeta } from './dashboardTab.js'
import { pollStates } from './dashboardRelay.js'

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
      void clearEventCache(machine.publicKey)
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
  if (kvPruneDue(now)) {
    void pruneExpiredKv(now)
    void pruneExpiredHistoryCache(now)
    void pruneEventCache(now)
  }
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
    void clearEventCache(target.publicKey)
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

