// A machine card leaves the Nodes list once the node has been quiet for the
// retention window. Past that window the record and its local data are pruned
// so the stored node list can never grow without bound.
import { MAX_PERSISTED_AGE_MS } from './persistence.js'

export const OFFLINE_RETENTION_MS = MAX_PERSISTED_AGE_MS

// lastSeen is the node's own check-in time. A never-connected card only has
// addedAt, and the persisted summary covers a reload before the next poll.
export function lastActivityAt(machine) {
  return Math.max(
    Number(machine?.lastSeen) || 0,
    Number(machine?.summary?.at) || 0,
    Number(machine?.addedAt) || 0,
  )
}

export function isExpired(machine, now = Date.now(), retentionMs = OFFLINE_RETENTION_MS) {
  const at = lastActivityAt(machine)
  return at > 0 && now - at > retentionMs
}

// Hidden-node records and their undo metadata expire after the same 7-day cap.
export function pruneIgnoredEntries(entries, now = Date.now(), maxAgeMs = MAX_PERSISTED_AGE_MS) {
  return (Array.isArray(entries) ? entries : []).filter((entry) => {
    const at = Number(entry?.removedAt) || Number(entry?.lastSeen) || 0
    return at > 0 && now - at <= maxAgeMs
  })
}
