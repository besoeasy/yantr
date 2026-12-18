// Pure helpers for the panel-owned relay list: journal revision, transition
// discovery relays and per-node sync decisions.
import { parseRelays } from './rabta.js'

export const DISCOVERY_MAX = 8
export const DISCOVERY_TTL_MS = 24 * 60 * 60 * 1000

export function normalizeRelayUrl(raw) {
  return String(raw || '')
    .trim()
    .replace(/\/+$/, '')
}

export function normalizeRelayList(raw) {
  const list = Array.isArray(raw) ? raw : parseRelays(raw)
  const out = []
  const seen = new Set()
  for (const item of list) {
    const url = normalizeRelayUrl(item)
    if (!url || seen.has(url)) continue
    seen.add(url)
    out.push(url)
  }
  return out
}

export function isValidRelayUrl(raw) {
  try {
    const url = new URL(normalizeRelayUrl(raw))
    return (
      (url.protocol === 'http:' || url.protocol === 'https:') &&
      !!url.host &&
      !url.search &&
      !url.hash
    )
  } catch {
    return false
  }
}

export function sameRelayList(a, b) {
  const left = normalizeRelayList(a)
  const right = normalizeRelayList(b)
  if (left.length !== right.length) return false
  return left.every((url, index) => url === right[index])
}

export function relayRevisionFromStorage(stored, now = Date.now()) {
  const value = Number(stored)
  if (Number.isSafeInteger(value) && value > 0) return value
  return now * 1000
}

export function nextRelayRevision(current, now = Date.now()) {
  const value = Number(current)
  const base = Number.isSafeInteger(value) && value > 0 ? value : 0
  return Math.max(base + 1, now * 1000)
}

// Relay revisions are Unix-microsecond timestamps (now * 1000) used to keep
// newer relay changes from being overwritten by older ones. Small integers
// cannot represent a modern date, so return 0 instead of formatting 1970.
const MIN_TIMESTAMP_REV = 1_000_000_000_000_000

export function relayRevisionToMs(rev) {
  const value = Number(rev)
  if (!Number.isFinite(value) || value < MIN_TIMESTAMP_REV) return 0
  return Math.floor(value / 1000)
}

export function formatRelayRevisionTitle(rev) {
  const ms = relayRevisionToMs(rev)
  if (!ms) return rev ? `#${rev}` : '—'
  return `${new Date(ms).toLocaleString()} (rev ${rev})`
}

export const RELAY_REV_DRIFT_WARN_MS = 2 * 24 * 60 * 60 * 1000

// Reports when a node's applied relay revision timestamp differs from the
// panel's revision timestamp by more than thresholdMs (default 2 days).
export function relayRevisionDrift(nodeRev, panelRev, thresholdMs = RELAY_REV_DRIFT_WARN_MS) {
  const nodeMs = relayRevisionToMs(nodeRev)
  const panelMs = relayRevisionToMs(panelRev)
  if (!nodeMs || !panelMs) {
    return { drifted: false, driftMs: 0, direction: null }
  }
  const diff = panelMs - nodeMs
  const driftMs = Math.abs(diff)
  if (driftMs <= thresholdMs) {
    return { drifted: false, driftMs, direction: null }
  }
  return {
    drifted: true,
    driftMs,
    direction: diff > 0 ? 'behind' : 'ahead',
  }
}

export function jitterDelay(ms, fraction = 0.25, random = Math.random) {
  const base = Math.max(0, Number(ms) || 0)
  if (!base || fraction <= 0) return Math.round(base)
  const factor = 1 + fraction * (random() * 2 - 1)
  return Math.max(0, Math.round(base * factor))
}

function pruneDiscoveryEntries(discovery, current, now, max, ttlMs) {
  const currentSet = new Set(current)
  const byUrl = new Map()
  for (const entry of Array.isArray(discovery) ? discovery : []) {
    const url = normalizeRelayUrl(entry?.url)
    if (!url || currentSet.has(url) || byUrl.has(url)) continue
    const addedAt = Number(entry.addedAt) || now
    if (now - addedAt > ttlMs) continue
    byUrl.set(url, { url, addedAt })
  }
  return [...byUrl.values()]
    .sort((a, b) => b.addedAt - a.addedAt || a.url.localeCompare(b.url))
    .slice(0, max)
}

// retainDiscovery moves the previous relay list into a bounded discovery set
// when the panel config changes, keeping old/bootstrap relays reachable until
// nodes acknowledge the new revision.
export function retainDiscovery(
  discovery,
  previousRelays,
  currentRelays,
  now = Date.now(),
  options = {},
) {
  const max = options.max ?? DISCOVERY_MAX
  const ttlMs = options.ttlMs ?? DISCOVERY_TTL_MS
  const current = normalizeRelayList(currentRelays)
  const currentSet = new Set(current)
  const entries = pruneDiscoveryEntries(discovery, current, now, max, ttlMs)
  const byUrl = new Map(entries.map((entry) => [entry.url, entry]))
  for (const url of normalizeRelayList(previousRelays)) {
    if (currentSet.has(url) || byUrl.has(url)) continue
    byUrl.set(url, { url, addedAt: now })
  }
  return [...byUrl.values()]
    .sort((a, b) => b.addedAt - a.addedAt || a.url.localeCompare(b.url))
    .slice(0, max)
}

export function pruneDiscovery(
  discovery,
  currentRelays,
  machines,
  snapshots,
  relayRev,
  now = Date.now(),
  options = {},
) {
  const current = normalizeRelayList(currentRelays)
  const remaining = pruneDiscoveryEntries(
    discovery,
    current,
    now,
    options.max ?? DISCOVERY_MAX,
    options.ttlMs ?? DISCOVERY_TTL_MS,
  )
  if (!machines?.length) return []
  const allAcked = machines.every((machine) => {
    const snapshot = snapshots?.[machine.publicKey]
    return (
      snapshot &&
      Number(snapshot.relay_rev) === Number(relayRev) &&
      sameRelayList(snapshot.relays, current)
    )
  })
  return allAcked ? [] : remaining
}

export function decodeDiscovery(raw) {
  if (!raw) return []
  try {
    const parsed = JSON.parse(raw)
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

export function discoveryUrls(discovery) {
  return normalizeRelayList((discovery || []).map((entry) => entry?.url))
}

// Relays the panel polls for discovery: current config first, then bounded
// old/bootstrap relays kept for transition.
export function pollRelays(rawRelays, discovery) {
  return normalizeRelayList([...parseRelays(rawRelays), ...discoveryUrls(discovery)])
}

// Relays used to publish commands and fetch results for one node: the node's
// reported active relay first, then the current and discovery sets.
export function commandRelays(machineRelay, rawRelays, discovery) {
  return normalizeRelayList([
    machineRelay,
    ...parseRelays(rawRelays),
    ...discoveryUrls(discovery),
  ])
}

export function needsRelaySync(snapshot, relayRev, rawRelays) {
  const relays = normalizeRelayList(rawRelays)
  if (!relays.length) return false
  if (!snapshot) return true
  if (Number(snapshot.relay_rev) !== Number(relayRev)) return true
  return !sameRelayList(snapshot.relays, relays)
}

export function relaySyncState(snapshot, relayRev, rawRelays) {
  if (!snapshot) return 'unknown'
  return needsRelaySync(snapshot, relayRev, rawRelays) ? 'pending' : 'synced'
}
export function relaySyncBackoff(attempts, options = {}) {
  const base = options.baseMs ?? 5000
  const max = options.maxMs ?? 5 * 60 * 1000
  const exponent = Math.min(Math.max(0, Number(attempts) || 0), 8)
  const delay = Math.min(max, base * 2 ** exponent)
  return jitterDelay(delay, options.fraction ?? 0.3, options.random ?? Math.random)
}

// planRelaySync returns the machines due for a relay.set right now. Machines
// that already acked this revision/list are skipped, in-flight syncs are not
// duplicated and failed attempts wait for their backoff window unless forced.
export function planRelaySync(
  machines,
  snapshots,
  bookkeeping,
  relayRev,
  rawRelays,
  now = Date.now(),
  options = {},
) {
  const relays = normalizeRelayList(rawRelays)
  if (!relays.length) return []
  const due = []
  for (const machine of Array.isArray(machines) ? machines : []) {
    const key = machine?.publicKey
    if (!key) continue
    const snapshot = snapshots?.[key]
    const book = bookkeeping?.get?.(key)
    if (
      !snapshot &&
      book &&
      Number(book.ackedRev) === Number(relayRev) &&
      sameRelayList(book.ackedRelays, relays)
    ) {
      continue
    }
    if (!needsRelaySync(snapshot, relayRev, relays)) continue
    if (book?.sending) continue
    if (!options.force && now < (Number(book?.nextAt) || 0)) continue
    due.push(machine)
  }
  return due
}

// relayTransitionSummary describes retained discovery relays during a panel
// list change: TTL progress, which nodes still report each old relay active,
// and which nodes have not yet acknowledged the current revision.
export function relayTransitionSummary(
  rawRelays,
  discovery,
  machines,
  snapshots,
  relayRev,
  now = Date.now(),
  options = {},
) {
  const current = normalizeRelayList(rawRelays)
  const ttlMs = options.ttlMs ?? DISCOVERY_TTL_MS
  const machineList = Array.isArray(machines) ? machines : []
  const entries = []
  for (const raw of Array.isArray(discovery) ? discovery : []) {
    const url = normalizeRelayUrl(raw?.url)
    if (!url || current.includes(url)) continue
    const addedAt = Number(raw?.addedAt) || now
    const expiresAt = addedAt + ttlMs
    if (expiresAt <= now) continue
    const activeNodes = machineList.filter(
      (machine) => snapshots?.[machine?.publicKey]?.active_relay === url,
    )
    entries.push({
      url,
      addedAt,
      expiresAt,
      remainingMs: expiresAt - now,
      ratio: Math.max(0, Math.min(1, (expiresAt - now) / ttlMs)),
      activeNodes,
    })
  }
  const pending = []
  for (const machine of machineList) {
    const snapshot = snapshots?.[machine?.publicKey]
    if (!snapshot || needsRelaySync(snapshot, relayRev, current)) {
      pending.push({ machine, snapshot: snapshot || null })
    }
  }
  return {
    entries,
    pending,
    active: entries.some((entry) => entry.activeNodes.length > 0),
  }
}
