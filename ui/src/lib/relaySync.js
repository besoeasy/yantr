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
    const url = normalizeRelayUrl(entry?.url ?? entry)
    if (!url || currentSet.has(url) || byUrl.has(url)) continue
    const addedAt = Number(entry?.addedAt) || now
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
  return normalizeRelayList((discovery || []).map((entry) => entry?.url ?? entry))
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
