// Stack routes are nested under their owning node:
// /nodes/:id/stacks/:stackId[/files]

export function stackPath(machineId, stackId) {
  const node = String(machineId ?? '').trim()
  const stack = String(stackId ?? '').trim()
  if (!node || !stack) return node ? `/nodes/${encodeURIComponent(node)}/stacks` : '/nodes'
  return `/nodes/${encodeURIComponent(node)}/stacks/${encodeURIComponent(stack)}`
}

export function stackFilesPath(machineId, stackId) {
  const base = stackPath(machineId, stackId)
  return base === '/nodes' || base.endsWith('/stacks') ? base : `${base}/files`
}
