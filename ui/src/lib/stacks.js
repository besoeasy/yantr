// Stack routes are top-level: a stack id is the handle in the URL, while the
// node it belongs to is resolved from the live snapshots.

export function stackPath(stackId) {
  const id = String(stackId ?? '').trim()
  return id ? `/stacks/${encodeURIComponent(id)}` : '/nodes'
}

function hasStack(machine, snapshots, stackId) {
  if (!machine || !stackId) return false
  const snapshot = snapshots?.[machine.publicKey]
  return Array.isArray(snapshot?.stacks) && snapshot.stacks.some((s) => s.id === stackId)
}

// Prefer the node currently selected in the panel when two nodes happen to
// use the same stack slug, then fall back to the first node that reports it.
export function findMachineForStack(machines, snapshots, stackId, selectedId = '') {
  const id = String(stackId ?? '').trim()
  if (!Array.isArray(machines) || !id) return null
  const matches = machines.filter((machine) => hasStack(machine, snapshots, id))
  if (!matches.length) return null
  return matches.find((machine) => machine.id === selectedId) || matches[0]
}
