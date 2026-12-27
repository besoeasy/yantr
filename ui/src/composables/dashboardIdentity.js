import {
  clearIdentity,
  generateIdentity,
  restoreIdentity,
  saveIdentity,
} from '../lib/keys.js'
import { buildInstallCommand } from '../lib/relay.js'
import { clearHistoryCache } from '../lib/historyCache.js'
import { clearEventCache } from '../lib/eventCache.js'
import { state } from './dashboardStore.js'
import { resetPanelProtocol } from './dashboardProtocol.js'
import { resetRelayLatency } from './dashboardRelayClient.js'
import { resetPendingHistoryCache } from './dashboardHistory.js'
import { stopRelay } from './dashboardRelay.js'
import { tabSync } from './dashboardTab.js'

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
  resetPanelProtocol()
  resetRelayLatency()
  resetPendingHistoryCache()
  void clearHistoryCache()
  void clearEventCache()
  clearIdentity()
}

export function installCommand() {
  if (!state.identity) return ''
  return buildInstallCommand(state.identity.publicHex, state.relay)
}

