// Stack routes are nested under their owning node:
// /nodes/:id/stacks/:stackId[/files]. With no stack id the path is the node
// Overview, where the stack cards now live (/nodes/:id#stacks).

export function stackPath(machineId, stackId) {
  const node = String(machineId ?? '').trim()
  const stack = String(stackId ?? '').trim()
  if (!node || !stack) return node ? `/nodes/${encodeURIComponent(node)}` : '/nodes'
  return `/nodes/${encodeURIComponent(node)}/stacks/${encodeURIComponent(stack)}`
}

export function stackFilesPath(machineId, stackId) {
  const base = stackPath(machineId, stackId)
  return base === '/nodes' || !String(stackId ?? '').trim() ? base : `${base}/files`
}

export function containerPath(machineId, containerId) {
  const node = String(machineId ?? '').trim()
  const container = String(containerId ?? '').trim()
  if (!node || !container) return node ? `/nodes/${encodeURIComponent(node)}/containers` : '/nodes'
  return `/nodes/${encodeURIComponent(node)}/containers/${encodeURIComponent(container)}`
}
