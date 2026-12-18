// Live host-port conflict checks for the deploy form. Reads yantr's
// snapshot container shape (ports[].host_port / protocol, name) and checks
// both running containers and duplicates inside the form itself.

function containerList(containers) {
  if (Array.isArray(containers)) return containers
  const value = containers?.value
  return Array.isArray(value) ? value : []
}

function normalizeProtocol(protocol) {
  return String(protocol ?? '').trim().toLowerCase()
}

export function usePortConflict(containers) {
  function portBindingsOf(container) {
    return container?.ports || []
  }

  function containerName(container) {
    const name = container?.name || container?.service || 'Container'
    return String(name).replace(/^\//, '')
  }

  function checkPortConflict(hostPort, protocol, excludeContainerId = null) {
    const wanted = Number.parseInt(hostPort, 10)
    if (!wanted) return null
    const proto = normalizeProtocol(protocol)
    return (
      containerList(containers).find((container) => {
        if (excludeContainerId && container.id === excludeContainerId) return false
        return portBindingsOf(container).some((binding) => {
          if (Number(binding?.host_port) !== wanted) return false
          if (!proto) return true
          return normalizeProtocol(binding?.protocol || 'tcp') === proto
        })
      }) || null
    )
  }

  // mappings is keyed "<service>:<containerPort>/<protocol>" and holds the
  // effective host port of every row; the current row is skipped by key so a
  // field never collides with itself.
  function checkInFormDuplicate(mappings, currentKey, protocol, wantedPort) {
    if (!mappings || typeof mappings !== 'object') return null
    const wanted = Number.parseInt(wantedPort, 10)
    if (!wanted) return null
    const proto = normalizeProtocol(protocol)
    for (const [key, value] of Object.entries(mappings)) {
      if (key === currentKey) continue
      const slash = key.lastIndexOf('/')
      const keyProtocol = slash >= 0 ? normalizeProtocol(key.slice(slash + 1)) : 'tcp'
      if (proto && keyProtocol && keyProtocol !== proto) continue
      if (Number.parseInt(value, 10) === wanted) return key
    }
    return null
  }

  function getPortStatus(port, customPortMappings) {
    const mappings = customPortMappings || {}
    const key =
      port.key || `${port.service || ''}:${port.containerPort}/${normalizeProtocol(port.protocol) || 'tcp'}`
    const raw =
      mappings[key] !== undefined
        ? mappings[key]
        : port.originalHostPort !== undefined
          ? port.originalHostPort
          : port.hostPort
    const trimmed = String(raw ?? '').trim()
    const hostPort = Number.parseInt(trimmed, 10)

    if (!trimmed) {
      if (Number(port.originalHostPort) > 0) {
        return {
          status: 'invalid',
          color: 'red',
          reason: 'required',
          message: 'Host port is required',
        }
      }
      return {
        status: 'auto',
        color: 'gray',
        reason: 'ephemeral',
        message: 'Ephemeral host port',
      }
    }
    if (!/^\d+$/.test(trimmed) || !Number.isInteger(hostPort) || hostPort < 1 || hostPort > 65535) {
      return {
        status: 'invalid',
        color: 'red',
        reason: 'range',
        message: 'Enter a port between 1 and 65535',
      }
    }

    const conflict = checkPortConflict(hostPort, port.protocol)
    if (conflict) {
      return {
        status: 'conflict',
        color: 'red',
        reason: 'inUse',
        params: { name: containerName(conflict) },
        message: `In use by ${containerName(conflict)}`,
      }
    }

    const duplicate = checkInFormDuplicate(mappings, key, port.protocol, hostPort)
    if (duplicate) {
      return {
        status: 'conflict',
        color: 'red',
        reason: 'duplicate',
        message: 'Already used by another port in this stack',
      }
    }

    if (hostPort < 1024) {
      return {
        status: 'warning',
        color: 'yellow',
        reason: 'privileged',
        message: 'Privileged port (<1024)',
      }
    }

    return {
      status: 'available',
      color: 'green',
      reason: 'available',
      message: 'Available',
    }
  }

  return {
    checkPortConflict,
    checkInFormDuplicate,
    getPortStatus,
  }
}
