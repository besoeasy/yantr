// Retains published events until their TTL expires so relays that were down
// (or added later) receive every event without blocking the caller.
export const MAX_OUTBOX_ENTRIES = 512
export const MAX_OUTBOX_BYTES = 16 * 1024 * 1024

export function createRelayOutbox(options = {}) {
  const now = options.now || (() => Date.now())
  const entries = new Map()
  const order = []
  let bytes = 0
  let counter = 0

  function deleteEntry(entry) {
    if (!entries.delete(entry.id)) return
    const index = order.indexOf(entry)
    if (index >= 0) order.splice(index, 1)
    bytes -= entry.size
  }

  function prune(at = now()) {
    for (const entry of [...order]) {
      if (!(entry.expiresAt > at)) deleteEntry(entry)
    }
    while (order.length > MAX_OUTBOX_ENTRIES || (order.length > 1 && bytes > MAX_OUTBOX_BYTES)) {
      deleteEntry(order[0])
    }
  }

  function add(ev, body, expiresAt, byteLength) {
    prune()
    const id = ev?.id ? `id:${ev.id}` : `anon:${++counter}`
    const size = Number(byteLength) || body.length
    let entry = entries.get(id)
    if (entry) {
      bytes += size - entry.size
      entry.body = body
      entry.size = size
      entry.expiresAt = expiresAt
      entry.event = ev
      return entry
    }
    entry = {
      id,
      event: ev,
      body,
      size,
      expiresAt,
      delivered: new Set(),
      inFlight: new Set(),
    }
    entries.set(id, entry)
    order.push(entry)
    bytes += size
    prune()
    return entry
  }

  function beginDelivery(entry, relays) {
    const targets = []
    for (const relay of relays) {
      if (entry.delivered.has(relay) || entry.inFlight.has(relay)) continue
      entry.inFlight.add(relay)
      targets.push(relay)
    }
    return targets
  }

  function markDelivered(entry, relay) {
    entry.delivered.add(relay)
    entry.inFlight.delete(relay)
  }

  function clearInFlight(entry, relay) {
    entry.inFlight.delete(relay)
  }

  return {
    add,
    prune,
    delete: deleteEntry,
    beginDelivery,
    markDelivered,
    clearInFlight,
    entries: () => [...order],
    size: () => order.length,
    bytes: () => bytes,
  }
}
