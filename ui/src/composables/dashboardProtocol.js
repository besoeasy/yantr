import {
  eventDigestMatches,
  normalizeHex,
  ownerHex,
  signEvent,
  verifyEventAsync,
} from '../lib/rabta.js'
import {
  EVENT_CACHE_VERSION,
  clearEventCache,
  getDecryptedEvents,
  makeEventCacheRecord,
  putDecryptedEvents,
} from '../lib/eventCache.js'
import { deriveSeed } from '../lib/rabta.js'
import {
  createHandshakeInit,
  finishHandshake,
  inflateRaw,
  messageSid,
  sessionDecrypt,
  sessionExpired,
  sessionEncrypt,
} from '../lib/secure.js'
import { logEvent } from '../lib/diag.js'
import {
  COLLECTION_CMD,
  COLLECTION_RESULT_DATA,
  COLLECTION_RESULT_TIP,
  COLLECTION_STATE_DATA,
  HANDSHAKE_RETRY_MS,
  HANDSHAKE_SESSION_TIMEOUT_MS,
  HANDSHAKE_TTL_SECONDS,
  PROTOCOL_VERSION,
  SEEN_LIMIT,
  SESSION_MAX_AGE_MS,
  rememberSummary,
  state,
  toPlain,
} from './dashboardStore.js'
import { getRelayClient, resetRelayClient } from './dashboardRelayClient.js'
import { pushHistorySample } from './dashboardHistory.js'
import { broadcastDelta, rejectPendingRpc, tabLeader, tabSync } from './dashboardTab.js'

let panelSeedCache = { key: '', seed: null }
export const panelSessions = new Map()
export const activePanelSessions = new Map()
export const pendingHandshakes = new Map()
const lastPanelHandshakeAt = new Map()
const sessionWaiters = new Map()
const handshakeInFlight = new Map()
export const seenNodeEvents = new Set()
export const seenNodeEventOrder = []
export const stateTips = new Map()
const snapshotFetching = new Map()
export const snapshotSourceIds = new Map()
const decryptedDataEvents = new Map()
export const pendingCommands = new Map()
export const requestedNodes = new Set()
export const pendingSnapshotRequests = new Set()

// Ed25519 seed cache for signing events; handshake/session keys are derived
// by secure.js directly from the panel identity.
export function panelSeed(identity) {
  const key = `${identity?.publicHex || ''}:${identity?.privateB64 || ''}`
  if (panelSeedCache.key === key && panelSeedCache.seed) return panelSeedCache.seed
  const seed = deriveSeed(identity)
  panelSeedCache = { key, seed }
  return seed
}

export function panelSessionKey(nodeKey, sid) {
  return `${nodeKey}|${sid}`
}

export function activePanelSession(nodeKey) {
  const sid = activePanelSessions.get(nodeKey)
  if (!sid) return null
  const session = panelSessions.get(panelSessionKey(nodeKey, sid))
  if (!session) return null
  if (sessionExpired(session, Date.now(), SESSION_MAX_AGE_MS)) return null
  return session
}

export function panelSessionForEvent(nodeKey, data) {
  const sid = messageSid(data)
  if (!sid) return null
  const session = panelSessions.get(panelSessionKey(nodeKey, sid))
  if (!session) return null
  if (sessionExpired(session, Date.now(), SESSION_MAX_AGE_MS * 2)) return null
  return session
}

export function addPanelSession(nodeKey, session) {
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

export function resolveSessionWaiters(nodeKey) {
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

export function rejectSessionWaiters(nodeKey, err) {
  const waiters = sessionWaiters.get(nodeKey)
  if (!waiters) return
  sessionWaiters.delete(nodeKey)
  for (const waiter of waiters) {
    clearTimeout(waiter.timer)
    waiter.reject(err)
  }
}

export function markSeenNodeEvent(id) {
  if (!id || seenNodeEvents.has(id)) return
  seenNodeEvents.add(id)
  seenNodeEventOrder.push(id)
  if (seenNodeEventOrder.length > SEEN_LIMIT) {
    const keep = Math.floor(SEEN_LIMIT / 2)
    const drop = seenNodeEventOrder.splice(0, seenNodeEventOrder.length - keep)
    for (const old of drop) seenNodeEvents.delete(old)
  }
}

export function resetPanelProtocol() {
  panelSeedCache = { key: '', seed: null }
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
  pendingSnapshotRequests.clear()
  for (const [, pending] of pendingCommands) {
    clearTimeout(pending.timer)
    pending.reject(new Error('Panel identity changed'))
  }
  pendingCommands.clear()
  rejectPendingRpc(new Error('Panel identity changed'))
  resetRelayClient()
  void clearEventCache()
}

export function adminLabel() {
  return `admin:${normalizeHex(state.identity.publicHex)}`
}

export function signAdminEvent(collection, labels, ttlSeconds, data) {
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

export function failSessionWaiters(nodeKey, err) {
  const waiters = sessionWaiters.get(nodeKey)
  if (!waiters) return
  sessionWaiters.delete(nodeKey)
  for (const waiter of waiters) {
    clearTimeout(waiter.timer)
    waiter.reject(err)
  }
}

export function startPanelHandshake(machineOrKey) {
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
      .publishEvent(ev)
      .catch((err) => {
        if (err?.queued) return undefined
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

export function ensurePanelSession(machineOrKey) {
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

export function decodeBase64Bytes(text) {
  const binary = atob(String(text || ''))
  const out = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i++) out[i] = binary.charCodeAt(i)
  return out
}

export function concatBase64Slices(slices) {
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

function asPlainBytes(plain) {
  if (plain instanceof Uint8Array) return plain
  if (plain instanceof ArrayBuffer) return new Uint8Array(plain)
  if (ArrayBuffer.isView(plain)) {
    return new Uint8Array(plain.buffer, plain.byteOffset, plain.byteLength)
  }
  if (typeof plain === 'string') return new TextEncoder().encode(plain)
  return null
}

function rememberDecryptedInMemory(id, collection, nodeKey, plain) {
  if (!id || !plain) return
  if (decryptedDataEvents.size >= 512) {
    decryptedDataEvents.delete(decryptedDataEvents.keys().next().value)
  }
  decryptedDataEvents.set(id, { collection, nodeKey, plain })
}

function adoptCacheRecord(ev, collection, nodeKey, record) {
  if (!record || record.cacheVersion !== EVENT_CACHE_VERSION) return null
  if (Number(record.expiresAt) <= Date.now()) return null
  let owner
  let key
  try {
    owner = ownerHex(ev.owner)
    key = normalizeHex(nodeKey)
  } catch {
    return null
  }
  if (owner !== key) return null
  if (String(record.owner || '').toLowerCase() !== owner) return null
  if (String(record.nodeKey || '').toLowerCase() !== key) return null
  if (String(record.collection || '').toLowerCase() !== String(collection || '').toLowerCase()) {
    return null
  }
  // The relay-supplied ID must still hash to the signed event we verified
  // before caching; otherwise this could be a substituted envelope.
  if (!eventDigestMatches(ev)) return null
  const plain = asPlainBytes(record.plaintext)
  if (!plain) return null
  rememberDecryptedInMemory(ev.id, collection, key, plain)
  return plain
}

export async function cachedPlaintextForEvent(ev, collection, nodeKey) {
  if (!ev?.id) return null
  let key
  try {
    key = normalizeHex(nodeKey)
  } catch {
    return null
  }
  const cached = decryptedDataEvents.get(ev.id)
  if (cached && cached.collection === collection && cached.nodeKey === key) {
    return cached.plain
  }
  const records = await getDecryptedEvents([ev.id])
  const record = records.get(String(ev.id).toLowerCase())
  return adoptCacheRecord(ev, collection, key, record)
}

export function rememberDecryptedEvent(ev, collection, nodeKey, plain) {
  if (!ev?.id) return
  let key
  let owner
  try {
    key = normalizeHex(nodeKey)
    owner = ownerHex(ev.owner)
  } catch {
    return
  }
  if (owner !== key) return
  const record = makeEventCacheRecord({
    ev,
    owner,
    nodeKey: key,
    collection,
    plaintext: plain,
  })
  if (record) void putDecryptedEvents([record])
}

export async function prefetchCachedPlaintext(events, collection, nodeKey) {
  const missing = []
  for (const ev of events || []) {
    if (!ev?.id || decryptedDataEvents.has(ev.id)) continue
    missing.push(ev.id)
  }
  if (!missing.length) return
  const records = await getDecryptedEvents(missing)
  for (const ev of events || []) {
    if (!ev?.id) continue
    const record = records.get(String(ev.id).toLowerCase())
    if (record) adoptCacheRecord(ev, collection, nodeKey, record)
  }
}

export async function decryptDataEvent(ev, collection, nodeKey) {
  if (!ev?.id) throw new Error('Missing data event')
  let key
  try {
    key = normalizeHex(nodeKey)
  } catch {
    throw new Error('Invalid node key')
  }
  const cached = await cachedPlaintextForEvent(ev, collection, key)
  if (cached) return cached
  const owner = ownerHex(ev.owner)
  if (owner !== key) throw new Error('Data event owner mismatch')
  if (!(await verifyEventAsync(ev, key))) throw new Error('Data event signature failed')
  const session = panelSessionForEvent(key, ev.data)
  if (!session) throw new Error('Missing session for data event')
  const plain = await sessionDecrypt(session, collection, ev.data)
  rememberDecryptedInMemory(ev.id, collection, key, plain)
  rememberDecryptedEvent(ev, collection, key, plain)
  return plain
}

export async function fetchStateChunks(nodeKey, events) {
  await prefetchCachedPlaintext(events, COLLECTION_STATE_DATA, nodeKey)
  const order = []
  let parts = null
  let enc = ''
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
    const chunkEnc = typeof chunk.enc === 'string' ? chunk.enc : ''
    if (enc && chunkEnc && chunkEnc !== enc) throw new Error('State chunk encoding mismatch')
    if (chunkEnc) enc = chunkEnc
    order[Number(chunk.part)] = chunk.data
  }
  if (!parts || order.length < parts || order.some((item) => typeof item !== 'string')) {
    throw new Error('Incomplete state chunks')
  }
  return { slices: order, enc }
}

export function ensureTipSnapshot(nodeKey, relayHint = '') {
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
    const { slices, enc } = await fetchStateChunks(key, events)
    let bytes = concatBase64Slices(slices)
    if (enc === 'deflate') bytes = await inflateRaw(bytes)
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

export function requestSnapshotForMachine(machine) {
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
  pendingSnapshotRequests.add(nodeKey)
}

export function takeSnapshotRequests() {
  const list = [...pendingSnapshotRequests]
  pendingSnapshotRequests.clear()
  return list
}

const PERMANENT_RESULT_ERROR = /Invalid result chunk|chunk count mismatch|chunk index out of range|encoding mismatch|Incomplete result chunks/

function scheduleResultRetry(nodeKey, tip, relayHint, pending) {
  if (pendingCommands.get(tip.id) !== pending) return
  if (Date.now() >= (pending.deadline || 0)) return false
  if (pending.retryTimer) clearTimeout(pending.retryTimer)
  pending.retryAttempt = (pending.retryAttempt || 0) + 1
  const delay = Math.min(5000, 750 * 2 ** Math.min(pending.retryAttempt - 1, 4))
  pending.retryTimer = setTimeout(() => {
    pending.retryTimer = null
    void deliverResultTip(nodeKey, tip, relayHint)
  }, delay)
  return true
}

export async function deliverResultTip(nodeKey, tip, relayHint) {
  const pending = pendingCommands.get(tip.id)
  if (!pending || pending.machineKey !== nodeKey) return
  if (pending.delivering) return
  pending.delivering = true
  let result
  try {
    if (!Array.isArray(tip.chunk_ids) || !tip.chunk_ids.length) {
      throw new Error('Missing result chunks')
    }
    const events = await Promise.all(
      tip.chunk_ids.map((id) => getRelayClient().fetchEvent(id, relayHint)),
    )
    await prefetchCachedPlaintext(events, COLLECTION_RESULT_DATA, nodeKey)
    const order = []
    let parts = null
    let enc = ''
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
      const chunkEnc = typeof chunk.enc === 'string' ? chunk.enc : ''
      if (enc && chunkEnc && chunkEnc !== enc) throw new Error('Result chunk encoding mismatch')
      if (chunkEnc) enc = chunkEnc
      order[Number(chunk.part)] = chunk.data
    }
    if (!parts || order.length < parts || order.some((item) => typeof item !== 'string')) {
      throw new Error('Incomplete result chunks')
    }
    let bytes = concatBase64Slices(order)
    if (enc === 'deflate') bytes = await inflateRaw(bytes)
    result = JSON.parse(new TextDecoder().decode(bytes))
  } catch (err) {
    pending.delivering = false
    if (pendingCommands.get(tip.id) !== pending) return
    const message = String(err?.message || err || '')
    // Result chunks can be visible on one relay slightly before another, or
    // briefly require a session reconnect. Retry until the command deadline;
    // only structural/validation errors are permanent.
    if (!PERMANENT_RESULT_ERROR.test(message) && scheduleResultRetry(nodeKey, tip, relayHint, pending)) {
      return
    }
    pendingCommands.delete(tip.id)
    clearTimeout(pending.timer)
    if (pending.retryTimer) clearTimeout(pending.retryTimer)
    pending.reject(err)
    return
  }
  pending.delivering = false
  if (pendingCommands.get(tip.id) !== pending) return
  pendingCommands.delete(tip.id)
  clearTimeout(pending.timer)
  if (pending.retryTimer) clearTimeout(pending.retryTimer)
  pending.resolve({ id: tip.id, ok: !!tip.ok, result, error: tip.error || '' })
}

