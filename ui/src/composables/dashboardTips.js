import { normalizeHex, ownerHex, verifyEventAsync } from '../lib/rabta.js'
import { acceptHandshake, finishHandshake, frameKind, sessionDecrypt } from '../lib/secure.js'
import { logEvent } from '../lib/diag.js'
import { nodeDisplayName } from '../lib/keys.js'
import {
  COLLECTION_CMD,
  COLLECTION_RESULT_TIP,
  COLLECTION_STATE_TIP,
  HANDSHAKE_TTL_SECONDS,
  PROTOCOL_VERSION,
  recordMachine,
  rememberTipSummary,
  state,
} from './dashboardStore.js'
import {
  addPanelSession,
  cachedPlaintextForEvent,
  deliverResultTip,
  markSeenNodeEvent,
  panelSessionForEvent,
  pendingHandshakes,
  rememberDecryptedEvent,
  requestSnapshotForMachine,
  requestedNodes,
  signAdminEvent,
  startPanelHandshake,
  stateTips,
  seenNodeEvents,
} from './dashboardProtocol.js'
import { getRelayClient } from './dashboardRelayClient.js'

function eventRelay(ev, fallback = '') {
  return ev?.sourceRelay || fallback || ''
}

async function decryptTipEvent(ev, collection, nodeKey) {
  const cached = await cachedPlaintextForEvent(ev, collection, nodeKey)
  if (cached) return { plain: cached, cached: true }
  if (!(await verifyEventAsync(ev, nodeKey))) return { error: 'signature' }
  const session = panelSessionForEvent(nodeKey, ev.data)
  if (!session) return { error: 'session' }
  try {
    const plain = await sessionDecrypt(session, collection, ev.data)
    rememberDecryptedEvent(ev, collection, nodeKey, plain)
    return { plain }
  } catch (err) {
    return { error: 'decrypt', cause: err }
  }
}

export async function processResultTipEvents(events, relay) {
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
    const decrypted = await decryptTipEvent(ev, COLLECTION_RESULT_TIP, nodeKey)
    if (!decrypted.plain) {
      markSeenNodeEvent(ev.id)
      continue
    }
    try {
      const tip = JSON.parse(decoder.decode(decrypted.plain))
      markSeenNodeEvent(ev.id)
      if (tip?.kind === 'result_tip' && typeof tip.id === 'string') {
        void deliverResultTip(nodeKey, tip, eventRelay(ev, relay))
      }
    } catch {
      markSeenNodeEvent(ev.id)
    }
  }
}

export async function processStateTipEvents(events, relay) {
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
    if (!(await verifyEventAsync(ev, nodeKey))) {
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
        await getRelayClient().publishEvent(respEv)
      } catch (err) {
        if (!err?.queued) {
          // Leave unseen so the next poll retries this init instead of losing it.
          logEvent('handshake.init.publish.failed', { node: nodeKey, error: err?.message || String(err) })
          return
        }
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
    const decrypted = await decryptTipEvent(ev, COLLECTION_STATE_TIP, nodeKey)
    if (!decrypted.plain) {
      markSeenNodeEvent(ev.id)
      if (decrypted.error === 'session') {
        const machine = state.machines.find((item) => item.publicKey === nodeKey)
        void startPanelHandshake(machine || nodeKey).catch(() => {})
      }
      if (decrypted.error === 'decrypt') {
        logEvent('state.tip.failed', { node: nodeKey, error: decrypted.cause?.message || 'decrypt failed' })
      }
      continue
    }
    try {
      const tip = JSON.parse(decoder.decode(decrypted.plain))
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
      const updatedAt = Number(tip.updated_at) || 0
      stateTips.set(nodeKey, {
        ids,
        updatedAt,
        relay: eventRelay(ev, relay),
      })
      const selected = state.selectedId === machine.id || requestedNodes.has(nodeKey)
      const current = state.snapshots[nodeKey]
      const stale = !current || Number(current.updated_at || 0) < updatedAt
      if (selected && (ids.length || stale)) {
        requestSnapshotForMachine(machine)
      }
    } catch (err) {
      markSeenNodeEvent(ev.id)
      logEvent('state.tip.failed', { node: nodeKey, error: err?.message || String(err) })
    }
  }
  return changedMachines
}
