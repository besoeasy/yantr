// Parse the ports a compose file publishes so the deploy form can remap host
// ports before the stack reaches the node. Mirrors daemon/compose/deploy.go's
// scalar/long syntax handling for single ports; ranges are left untouched.
import { parseDocument } from 'yaml'

const PORT_PROTOCOLS = new Set(['tcp', 'udp'])
export const SUGGESTED_PORT_START = 5255

function validPort(value) {
  const n = Number(value)
  return Number.isInteger(n) && n >= 1 && n <= 65535 ? n : 0
}

function normalizeProtocol(value) {
  const proto = String(value ?? '').trim().toLowerCase()
  if (!proto) return 'tcp'
  return PORT_PROTOCOLS.has(proto) ? proto : ''
}

export function parsePortScalar(raw) {
  let s = String(raw ?? '').trim()
  if (!s) return null
  let protocol = 'tcp'
  let hadProtocol = false
  const slash = s.lastIndexOf('/')
  if (slash >= 0) {
    protocol = normalizeProtocol(s.slice(slash + 1))
    if (!protocol) return null
    hadProtocol = true
    s = s.slice(0, slash)
  }
  let hostIP = ''
  if (s.startsWith('[')) {
    const end = s.indexOf(']')
    if (end < 0) return null
    hostIP = s.slice(0, end + 1)
    const rest = s.slice(end + 1)
    if (!rest.startsWith(':')) return null
    s = rest.slice(1)
  }
  const parts = s.split(':')
  let hostPort = 0
  let containerTarget = 0
  if (parts.length === 1) {
    containerTarget = validPort(parts[0])
  } else if (parts.length === 2) {
    if (parts[0].includes('-') || parts[1].includes('-')) return null
    containerTarget = validPort(parts[1])
    hostPort = parts[0] ? validPort(parts[0]) : 0
  } else if (parts.length === 3) {
    if (hostIP) return null
    if (parts[1].includes('-') || parts[2].includes('-')) return null
    hostIP = parts[0]
    hostPort = parts[1] ? validPort(parts[1]) : 0
    containerTarget = validPort(parts[2])
  } else {
    return null
  }
  if (!containerTarget) return null
  return { hostIP, hostPort, containerPort: containerTarget, protocol, hadProtocol }
}

export function portKeyFor(service, containerPort, protocol = 'tcp') {
  return `${service || ''}:${Number(containerPort) || 0}/${normalizeProtocol(protocol) || 'tcp'}`
}

// Returns the compose file's service ports in document order with their
// current host bindings (hostPort 0 for ephemeral/container-only ports).
export function parseComposePorts(composeText) {
  const text = String(composeText ?? '')
  if (!text.trim()) return []
  let data
  try {
    const doc = parseDocument(text)
    if (doc.errors?.length) return []
    data = doc.toJS()
  } catch {
    return []
  }
  const services = data?.services
  if (!services || typeof services !== 'object' || Array.isArray(services)) return []

  const seen = new Map()
  for (const [service, svc] of Object.entries(services)) {
    if (!svc || typeof svc !== 'object' || !Array.isArray(svc.ports)) continue
    for (const entry of svc.ports) {
      let parsed = null
      if (typeof entry === 'string' || typeof entry === 'number') {
        parsed = parsePortScalar(entry)
      } else if (entry && typeof entry === 'object') {
        const containerPort = validPort(entry.target)
        const protocol = normalizeProtocol(entry.protocol)
        if (!containerPort || !protocol) continue
        let hostPort = 0
        if (entry.published != null && entry.published !== '') {
          if (String(entry.published).includes('-')) continue
          hostPort = validPort(entry.published)
        }
        parsed = {
          hostIP: String(entry.host_ip || ''),
          hostPort,
          containerPort,
          protocol,
          hadProtocol: entry.protocol != null,
        }
      }
      if (!parsed) continue
      const key = portKeyFor(service, parsed.containerPort, parsed.protocol)
      seen.set(key, {
        key,
        service,
        containerPort: parsed.containerPort,
        protocol: parsed.protocol,
        hostPort: parsed.hostPort || 0,
        originalHostPort: parsed.hostPort || 0,
        hostIP: parsed.hostIP || '',
        hadProtocol: !!parsed.hadProtocol,
      })
    }
  }
  return [...seen.values()]
}

export function parseHostPort(value) {
  const raw = String(value ?? '').trim()
  if (!raw) return 0
  if (!/^\d+$/.test(raw)) return 0
  return validPort(raw)
}

// Builds the typed override list the node expects. Rows left equal to their
// original compose binding are omitted; a filled host port on an ephemeral
// row becomes an override so compose binds it.
export function buildPortOverrides(ports, draft) {
  const out = []
  for (const port of ports || []) {
    const raw = draft?.[port.key]
    if (raw === undefined || raw === null || raw === '') {
      if (port.originalHostPort > 0) {
        // No override entry means the original mapping stays; validation
        // decides whether an empty value is allowed here.
      }
      continue
    }
    const hostPort = parseHostPort(raw)
    if (!hostPort || hostPort === port.originalHostPort) continue
    out.push({
      service: port.service,
      container_port: port.containerPort,
      protocol: port.protocol,
      host_port: hostPort,
    })
  }
  return out
}

export function effectiveHostPort(port, draft) {
  const raw = draft?.[port.key]
  if (raw !== undefined) return parseHostPort(raw)
  return port.originalHostPort || 0
}

export function nextFreePort(used, start = SUGGESTED_PORT_START) {
  const taken = used instanceof Set ? used : new Set(used || [])
  let port = Number(start) || SUGGESTED_PORT_START
  while (port <= 65535 && taken.has(port)) port++
  return port <= 65535 ? port : 0
}
