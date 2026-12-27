// Centralized route builders for Yantr's Vue Router hash routes.
// Views import these helpers instead of hand-assembling `/nodes/...` strings.

function enc(value) {
  return encodeURIComponent(String(value ?? '').trim())
}

export function nodesPath() {
  return '/nodes'
}

export function templatesPath() {
  return '/templates'
}

export function templatePath(slug) {
  const clean = String(slug ?? '').trim()
  return clean ? `/templates/${enc(clean)}` : '/templates'
}

export function nodePath(machineId) {
  const node = String(machineId ?? '').trim()
  return node ? `/nodes/${enc(node)}` : '/nodes'
}

export function nodeContainersPath(machineId) {
  const node = String(machineId ?? '').trim()
  return node ? `/nodes/${enc(node)}/containers` : '/nodes'
}

export function nodeStoragePath(machineId, tab = '') {
  const node = String(machineId ?? '').trim()
  if (!node) return '/nodes'
  const path = `/nodes/${enc(node)}/storage`
  return tab === 'images' || tab === 'volumes' ? { path, query: { tab } } : path
}

export function nodeBrowsersPath(machineId) {
  const node = String(machineId ?? '').trim()
  return node ? `/nodes/${enc(node)}/browsers` : '/nodes'
}

export function nodeSharingPath(machineId, stackId = '') {
  const node = String(machineId ?? '').trim()
  if (!node) return '/nodes'
  const path = `/nodes/${enc(node)}/sharing`
  const stack = String(stackId ?? '').trim()
  return stack ? { path, query: { stack } } : path
}

export function nodeDeployPath(machineId, slug = '') {
  const node = String(machineId ?? '').trim()
  if (!node) return '/nodes'
  const clean = String(slug ?? '').trim()
  return clean ? `/nodes/${enc(node)}/deploy/${enc(clean)}` : `/nodes/${enc(node)}/deploy`
}

export function nodeMetricPath(machineId, domain) {
  const node = String(machineId ?? '').trim()
  const dom = String(domain ?? '').trim()
  if (!node) return '/nodes'
  return dom ? `/nodes/${enc(node)}/metrics/${enc(dom)}` : `/nodes/${enc(node)}`
}

export function stackPath(machineId, stackId) {
  const node = String(machineId ?? '').trim()
  const stack = String(stackId ?? '').trim()
  if (!node || !stack) return node ? `/nodes/${enc(node)}` : '/nodes'
  return `/nodes/${enc(node)}/stacks/${enc(stack)}`
}

export function stackFilesPath(machineId, stackId) {
  const base = stackPath(machineId, stackId)
  return base === '/nodes' || !String(stackId ?? '').trim() ? base : `${base}/files`
}

export function containerPath(machineId, containerId, tab = '') {
  const node = String(machineId ?? '').trim()
  const container = String(containerId ?? '').trim()
  if (!node || !container) return node ? `/nodes/${enc(node)}/containers` : '/nodes'
  const path = `/nodes/${enc(node)}/containers/${enc(container)}`
  return tab === 'stats' || tab === 'logs' || tab === 'details' ? { path, query: { tab } } : path
}
