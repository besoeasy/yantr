import { commandTTLSeconds, isReadOnlyCommand, normalizeHex, parseRelays, signEvent } from '../lib/rabta.js'
import { sessionEncrypt } from '../lib/secure.js'
import { nodeDisplayName } from '../lib/keys.js'
import { kvGet, kvSet } from '../lib/idb.js'
import {
  COLLECTION_CMD,
  HANDSHAKE_SESSION_TIMEOUT_MS,
  PROTOCOL_VERSION,
  recordMachine,
  rememberSummary,
  state,
  toPlain,
} from './dashboardStore.js'
import {
  ensurePanelSession,
  panelSeed,
  pendingCommands,
} from './dashboardProtocol.js'
import { getRelayClient } from './dashboardRelayClient.js'
import { pollStates } from './dashboardRelay.js'
import { tabLeader, tabSync, rpcCall, broadcastDelta } from './dashboardTab.js'
import { pushHistorySample } from './dashboardHistory.js'

// ─── Commands ───────────────────────────────────────────────────────────────

export async function nextSeq(admin) {
  const key = `yantr-cmd-seq:${admin}`
  const stored = Number((await kvGet(key)) || 0)
  const seq = Math.max(stored + 1, Date.now() * 1000)
  await kvSet(key, String(seq))
  return seq
}

export function commandTimeoutMs(cmd, options = {}) {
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
      const pending = pendingCommands.get(cmdId)
      if (pending?.retryTimer) clearTimeout(pending.retryTimer)
      pendingCommands.delete(cmdId)
      reject(new Error(`Timed out waiting for the node to finish ${cmdId}`))
    }, timeoutMs)
    pendingCommands.set(cmdId, {
      resolve,
      reject,
      timer,
      machineKey,
      deadline: Date.now() + timeoutMs,
      retryTimer: null,
      delivering: false,
    })
  })
  try {
    await getRelayClient().publishEvent(ev)
  } catch (err) {
    // A queued event is already in the relay outbox and will be retried by
    // polling. Keep waiting for its result instead of failing the command and
    // risking a duplicate execution when the user retries manually.
    if (!err?.queued) {
      const pending = pendingCommands.get(cmdId)
      if (pending) {
        clearTimeout(pending.timer)
        if (pending.retryTimer) clearTimeout(pending.retryTimer)
        pendingCommands.delete(cmdId)
      }
      throw new Error(`Could not publish command: ${err?.message || err}`)
    }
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

