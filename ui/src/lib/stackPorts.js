// Resolve the ports a stack exposes to the panel and node page.
// x-yantr.ports describes container ports; the actual public host port comes
// from Podman's container port mappings (compose may assign an ephemeral one).

export function normalizeScheme(protocol) {
  const cleaned = String(protocol ?? '')
    .replace('://', '')
    .replace(':', '')
    .trim()
    .toLowerCase()
  return cleaned === 'https' ? 'https' : 'http'
}

export function isNavigableProtocol(protocol) {
  const cleaned = String(protocol ?? '')
    .replace('://', '')
    .replace(':', '')
    .trim()
    .toLowerCase()
  return cleaned === 'http' || cleaned === 'https'
}

export function stackProjectName(stack) {
  return stack?.id ? `yantr-${stack.id}` : ''
}

export function containersForStack(snapshot, stack) {
  if (!snapshot || !stack) return []
  const project = stackProjectName(stack)
  return (snapshot.containers || []).filter(
    (c) => c.stack && (c.stack === project || c.stack === stack.id),
  )
}

function currentPanelHost() {
  return typeof window !== 'undefined' && window.location ? window.location.hostname : ''
}

function stripBrackets(host) {
  const value = String(host ?? '').trim()
  if (value.startsWith('[') && value.endsWith(']')) return value.slice(1, -1)
  return value
}

// Host to put in URLs: bracket raw IPv6 addresses and trim whitespace.
export function normalizeHost(raw) {
  let host = String(raw ?? '').trim()
  if (!host) return ''
  if (host.startsWith('[') && host.endsWith(']')) return host
  if (host.includes(':') && !host.startsWith('[')) host = `[${host}]`
  return host
}

// Whether the panel is being viewed from localhost or a private/LAN address.
export function isPrivateOriginHost(raw) {
  const host = stripBrackets(String(raw ?? '').trim().toLowerCase())
  if (!host || host === 'localhost' || host.endsWith('.localhost') || host.endsWith('.local')) {
    return true
  }
  if (host === '::1' || host === '0:0:0:0:0:0:0:1') return true
  if (host.startsWith('fe80:') || host.startsWith('fc') || host.startsWith('fd')) return true
  const match = host.match(/^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/)
  if (!match) return false
  const a = Number(match[1])
  const b = Number(match[2])
  return (
    a === 10 ||
    a === 127 ||
    (a === 172 && b >= 16 && b <= 31) ||
    (a === 192 && b === 168) ||
    (a === 169 && b === 254) ||
    (a === 100 && b >= 64 && b <= 127)
  )
}

// nodeNetworkHosts resolves the preferred address for a node from its
// admin-set network identity. The panel origin decides whether the LAN or
// internet address is reachable; hostname is the fallback.
export function nodeNetworkHosts(snapshot, originHost = currentPanelHost()) {
  const h = snapshot?.host || {}
  const hostname = normalizeHost(h.hostname)
  const lan = normalizeHost(h.lan_ip || h.detected_lan_ip)
  const internet = normalizeHost(h.internet_ip)
  const windowHost = normalizeHost(originHost)
  const local = isPrivateOriginHost(originHost)
  let host = ''
  let source = ''
  if (local && lan) {
    host = lan
    source = 'lan'
  } else if (!local && internet) {
    host = internet
    source = 'internet'
  } else if (hostname) {
    host = hostname
    source = 'hostname'
  } else if (windowHost) {
    host = windowHost
    source = 'window'
  } else {
    host = 'localhost'
    source = 'localhost'
  }
  return {
    host,
    source,
    local,
    hostname,
    lan,
    internet,
    detected: String(h.detected_hostname || '').trim(),
  }
}

export function hostFor(snapshot, originHost) {
  return nodeNetworkHosts(snapshot, originHost).host
}

// Client-side validation mirrors the node's network.set rules so bad input is
// caught before a round-trip.
export function isValidHostname(raw) {
  const host = String(raw ?? '').trim().toLowerCase().replace(/\.$/, '')
  if (!host || host.length > 253) return false
  if (/[:\/\\?#@\s]/.test(host)) return false
  return host.split('.').every((label) => {
    if (!label || label.length > 63) return false
    if (label.startsWith('-') || label.endsWith('-')) return false
    return /^[a-z0-9-]+$/.test(label)
  })
}

export function isValidIPv4(raw) {
  const parts = String(raw ?? '').trim().split('.')
  if (parts.length !== 4) return false
  return parts.every((part) => {
    if (!/^\d{1,3}$/.test(part)) return false
    if (part.length > 1 && part.startsWith('0')) return false
    return Number(part) <= 255
  })
}

export function isValidIPv6(raw) {
  const value = String(raw ?? '').trim()
  if (!value || !value.includes(':') || !/^[0-9a-fA-F:.]+$/.test(value)) return false
  if ((value.match(/::/g) || []).length > 1) return false
  try {
    const url = new URL(`http://[${value}]/`)
    return url.hostname.startsWith('[') && url.hostname.endsWith(']')
  } catch {
    return false
  }
}

export function isValidIPAddress(raw) {
  const value = String(raw ?? '').trim()
  return isValidIPv4(value) || isValidIPv6(value)
}

export function validateNetworkIdentity({ hostname = '', lanIp = '', internetIp = '' } = {}) {
  const errors = {}
  const host = String(hostname).trim()
  if (host && !isValidHostname(host)) errors.hostname = true
  const lan = String(lanIp).trim()
  if (lan && !isValidIPAddress(lan)) errors.lanIp = true
  const internet = String(internetIp).trim()
  if (internet && !isValidIPAddress(internet) && !isValidHostname(internet)) {
    errors.internetIp = true
  }
  return errors
}

export function appUrl(host, port, protocol = 'http') {
  const scheme = normalizeScheme(protocol)
  const p = Number(port)
  if (!p || p <= 0) return ''
  return `${scheme}://${host}:${p}`
}

function mappingKey(container, pm) {
  return `${container.id || container.name}:${pm.protocol || 'tcp'}:${pm.container_port}:${pm.host_port}`
}

export function resolveStackPorts(snapshot, stack) {
  if (!stack) return []
  const containers = containersForStack(snapshot, stack)
  const host = hostFor(snapshot)
  const metaPorts = stack.metadata?.ports || []
  const used = new Set()
  const out = []

  for (const p of metaPorts) {
    const protocol = String(p.protocol || 'HTTP').toUpperCase()
    const containerPort = Number(p.port) || 0
    let match = null
    for (const c of containers) {
      for (const pm of c.ports || []) {
        if (!pm || Number(pm.host_port) <= 0) continue
        if (String(c.service || '') !== String(p.service || '')) continue
        if (Number(pm.container_port) !== containerPort) continue
        const pmProto = String(pm.protocol || 'tcp').toLowerCase()
        if ((protocol === 'TCP' || protocol === 'UDP') && pmProto !== protocol.toLowerCase()) {
          continue
        }
        match = { container: c, mapping: pm }
        break
      }
      if (match) break
    }
    if (match) used.add(mappingKey(match.container, match.mapping))

    const hostPort = match ? Number(match.mapping.host_port) : 0
    const running = match ? String(match.container.state || '').toLowerCase() === 'running' : false
    const openable =
      !!p.show && isNavigableProtocol(protocol) && hostPort > 0 && running
    // An active internet-sharing tunnel is the only working address: the
    // direct mapping is loopback-bound while shared.
    const proxy = stack.proxy || null
    const proxied = !!(
      proxy &&
      proxy.status === 'active' &&
      proxy.public_url &&
      String(proxy.service || '') === String(p.service || '') &&
      Number(proxy.container_port) === containerPort
    )
    out.push({
      key: `metadata:${protocol}/${containerPort}/${p.service || ''}`,
      source: 'metadata',
      label: (p.label || p.service || `Port ${containerPort}`).trim(),
      protocol,
      service: p.service || '',
      containerPort,
      hostPort,
      mapped: !!match,
      running,
      show: !!p.show,
      proxied,
      openable: openable || (proxied && running),
      url: proxied && running ? proxy.public_url : openable ? appUrl(host, hostPort, protocol) : '',
      address: hostPort > 0 ? `${host}:${hostPort}` : '',
      containerName: match?.container?.name || '',
    })
  }

  const extras = []
  for (const c of containers) {
    for (const pm of c.ports || []) {
      if (!pm || Number(pm.host_port) <= 0) continue
      const key = mappingKey(c, pm)
      if (used.has(key)) continue
      used.add(key)
      const hostPort = Number(pm.host_port)
      const containerPort = Number(pm.container_port) || 0
      const protocol = String(pm.protocol || 'tcp').toUpperCase() === 'UDP' ? 'UDP' : 'TCP'
      extras.push({
        key: `container:${key}`,
        source: 'container',
        label: `${c.service || c.name || 'container'} :${containerPort || hostPort}`,
        protocol,
        service: c.service || '',
        containerPort,
        hostPort,
        mapped: true,
        running: String(c.state || '').toLowerCase() === 'running',
        show: false,
        openable: false,
        url: '',
        address: `${host}:${hostPort}`,
        containerName: c.name || '',
      })
    }
  }
  extras.sort((a, b) => a.hostPort - b.hostPort || a.containerPort - b.containerPort)
  return [...out, ...extras]
}

// Every port belonging to one container: the stack's resolved ports (so web
// ports keep their openable URL and hidden/unpublished metadata stays listed)
// plus any raw Podman mapping resolveStackPorts did not cover, including
// exposed-only ports with no host port. Used by the node Containers list and
// the stack Ports & services section so neither hides a published port.
export function containerPorts(snapshot, container) {
  if (!container) return []
  const host = hostFor(snapshot)
  const project = String(container.stack || '')
  const stack = (snapshot?.stacks || []).find(
    (s) => project && (s.id === project || `yantr-${s.id}` === project),
  )
  const resolved = stack
    ? resolveStackPorts(snapshot, stack).filter((p) => {
        if (p.containerName && container.name) return p.containerName === container.name
        return !!p.service && p.service === container.service
      })
    : []
  const covered = new Set(
    resolved.filter((p) => p.mapped).map((p) => `${p.hostPort}/${p.containerPort}`),
  )
  const extras = []
  for (const pm of container.ports || []) {
    if (!pm) continue
    const hostPort = Number(pm.host_port) || 0
    const containerPort = Number(pm.container_port) || 0
    if (!hostPort && !containerPort) continue
    if (hostPort > 0 && covered.has(`${hostPort}/${containerPort}`)) continue
    const protocol = String(pm.protocol || 'tcp').toUpperCase() === 'UDP' ? 'UDP' : 'TCP'
    extras.push({
      key: `container:${container.id || container.name}:${protocol.toLowerCase()}:${containerPort}:${hostPort}`,
      source: 'container',
      label: `${container.service || container.name || 'container'} :${containerPort || hostPort}`,
      protocol,
      service: container.service || '',
      containerPort,
      hostPort,
      mapped: hostPort > 0,
      running: String(container.state || '').toLowerCase() === 'running',
      show: false,
      openable: false,
      url: '',
      address: hostPort > 0 ? `${host}:${hostPort}` : '',
      containerName: container.name || '',
    })
  }
  return [...resolved, ...extras]
}

export function openablePortCount(ports) {
  return (ports || []).filter((p) => p.openable).length
}

export function publishedPortCount(ports) {
  return (ports || []).filter((p) => p.hostPort > 0).length
}

export function portChipLabel(port) {
  if (!port) return ''
  const label = port.label || port.service || port.protocol
  const hidden = port.source === 'metadata' && !port.show ? ' · hidden' : ''
  if (port.hostPort > 0) {
    return `${label} · ${port.protocol} :${port.hostPort} → ${port.containerPort}${hidden}`
  }
  return `${label} · ${port.protocol} :${port.containerPort} · not published${hidden}`
}
