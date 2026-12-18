// A machine card leaves the Nodes list once the node has been quiet for the
// retention window. Nothing is deleted: the next check-in makes it current
// again, and Settings still lists it after a manual removal.
export const OFFLINE_RETENTION_MS = 30 * 24 * 60 * 60 * 1000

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
