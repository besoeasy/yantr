import { watch } from 'vue'
import { fingerprint } from '../lib/keys.js'
import {
  nextRelayRevision,
  normalizeRelayList,
  retainDiscovery,
  sameRelayList,
} from '../lib/relaySync.js'
import { kvDelete, kvSet } from '../lib/idb.js'
import { pruneEventCache } from '../lib/eventCache.js'
import {
  DISCOVERY_KEY,
  IGNORED_KEY,
  RELAY_KEY,
  RELAY_REV_KEY,
  SELECTED_KEY,
  flushMachinesIfDirty,
  hydrateState,
  persistMachinesNow,
  state,
  toPlain,
} from './dashboardStore.js'
import { requestSnapshotForMachine, resetPanelProtocol, panelSeed } from './dashboardProtocol.js'
import { resetRelayLatency } from './dashboardRelayClient.js'
import {
  pollStates,
  relaySyncBookkeeping,
  restartRelay,
} from './dashboardRelay.js'
import {
  ensureTabSync,
  remoteRelayApplying,
  tabLeader,
  tabSync,
} from './dashboardTab.js'
import { pruneExpiredBrowserState } from './dashboardMachines.js'
import { flushPendingHistoryCache } from './dashboardHistory.js'

export * from './dashboardStore.js'
export * from './dashboardProtocol.js'
export * from './dashboardRelay.js'
export * from './dashboardTab.js'
export * from './dashboardHistory.js'
export * from './dashboardCommands.js'
export * from './dashboardMachines.js'
export * from './dashboardIdentity.js'
export { fingerprint }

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
    if (machine) {
      requestSnapshotForMachine(machine)
      if (state.identity) void pollStates()
    }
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
    flushMachinesIfDirty()
    void flushPendingHistoryCache()
  })
}
if (typeof window !== 'undefined') {
  window.addEventListener('pagehide', () => {
    flushMachinesIfDirty()
    void flushPendingHistoryCache()
  })
}

export async function startDashboard() {
  await hydrateState()
  pruneExpiredBrowserState(state.now)
  void pruneEventCache(Date.now())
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
