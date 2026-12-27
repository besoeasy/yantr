// Pure helpers for the /nodes fleet console: host identity, capacity lines,
// health triage, fleet-wide aggregation, search filtering, and sorting.
import { diskPercent, formatBytes, formatKb, formatLoad, memoryPercent, memoryUsedKb } from './machineMetrics.js'

export const FLEET_SORT_OPTIONS = Object.freeze([
  'lastSeen',
  'health',
  'cpu',
  'memory',
  'disk',
  'containers',
  'name',
])

export const FLEET_VIEW_MODES = Object.freeze(['cards', 'table'])

export function clampPercent(value) {
  if (value == null || value === '' || !Number.isFinite(Number(value))) return null
  return Math.max(0, Math.min(100, Number(value)))
}

export function meterTone(value, warnAt = 75, criticalAt = 90) {
  if (value == null || !Number.isFinite(Number(value))) return ''
  if (value >= criticalAt) return 'danger'
  if (value >= warnAt) return 'warn'
  return ''
}

export function nodeHostObject(snapshot, summary) {
  return snapshot?.host || summary?.host || null
}

export function nodeHostLabel(snapshot, summary) {
  const host = nodeHostObject(snapshot, summary)
  if (!host) return ''
  return String(host.hostname_override || host.detected_hostname || host.hostname || '').trim()
}

export function nodeIpLabel(snapshot, summary) {
  const host = nodeHostObject(snapshot, summary)
  if (!host) return ''
  return String(host.lan_ip || host.detected_lan_ip || host.internet_ip || '').trim()
}

export function nodeOsLabel(snapshot, summary) {
  const host = nodeHostObject(snapshot, summary)
  if (!host) return ''
  return String(host.os_name || host.os || '').trim()
}

export function nodeCapacityParts(snapshot, summary) {
  const host = nodeHostObject(snapshot, summary)
  if (!host) return []
  const parts = []
  const cpus = Number(host.cpus)
  if (Number.isFinite(cpus) && cpus > 0) parts.push(`${Math.round(cpus)}c`)
  const memTotal = Number(host.mem_total_kb)
  if (Number.isFinite(memTotal) && memTotal > 0) parts.push(formatKb(memTotal, memTotal >= 1024 * 1024 ? 0 : 1))
  const diskTotal = Number(host.disk_total_bytes)
  if (Number.isFinite(diskTotal) && diskTotal > 0) parts.push(formatBytes(diskTotal, 0))
  return parts
}

export function nodeMeters(snapshot, summary) {
  const host = nodeHostObject(snapshot, summary)
  if (!host) return []
  const sample = snapshot || (summary?.host ? { host: summary.host } : null)
  const items = []

  const cpuVal = clampPercent(host.cpu_percent)
  if (cpuVal != null) {
    const load = Number.isFinite(Number(host.load1)) ? `load ${formatLoad(host.load1)}` : ''
    const cores = Number(host.cpus) > 0 ? `${Math.round(Number(host.cpus))}c` : ''
    items.push({
      key: 'cpu',
      percent: cpuVal,
      tone: meterTone(cpuVal, 80, 90),
      detail: load || cores,
    })
  }

  const memTotal = Number(host.mem_total_kb)
  if (Number.isFinite(memTotal) && memTotal > 0 && sample) {
    const memVal = clampPercent(memoryPercent(sample))
    if (memVal != null) {
      const used = memoryUsedKb(sample)
      items.push({
        key: 'memory',
        percent: memVal,
        tone: meterTone(memVal, 75, 90),
        detail: `${formatKb(used, 1)} / ${formatKb(memTotal, 0)}`,
      })
    }
  }

  const diskTotal = Number(host.disk_total_bytes)
  if (Number.isFinite(diskTotal) && diskTotal > 0 && sample) {
    const diskVal = clampPercent(diskPercent(sample))
    if (diskVal != null) {
      const used = Math.max(0, Number(host.disk_used_bytes) || 0)
      items.push({
        key: 'disk',
        percent: diskVal,
        tone: meterTone(diskVal, 75, 90),
        detail: `${formatBytes(used, 1)} / ${formatBytes(diskTotal, 0)}`,
      })
    }
  }

  return items
}

export function nodeHealth({
  online = false,
  snapshot = null,
  summary = null,
  relayStatus = 'unknown',
  updateLevel = '',
} = {}) {
  const issues = []
  const host = nodeHostObject(snapshot, summary)

  if (!online) {
    issues.push({ kind: 'offline', tone: 'offline' })
    if (updateLevel === 'stale') issues.push({ kind: 'image_stale', tone: 'warn' })
    return { status: 'offline', rank: 2, issues }
  }

  if (host && host.podman_ok === false) {
    issues.push({ kind: 'podman_down', tone: 'danger' })
  }

  const meters = nodeMeters(snapshot, summary)
  const cpu = meters.find((m) => m.key === 'cpu')
  const mem = meters.find((m) => m.key === 'memory')
  const disk = meters.find((m) => m.key === 'disk')

  if (disk && disk.percent >= 90) {
    issues.push({ kind: 'disk_high', tone: 'danger', value: Math.round(disk.percent) })
  } else if (disk && disk.percent >= 75) {
    issues.push({ kind: 'disk_warn', tone: 'warn', value: Math.round(disk.percent) })
  }

  if (mem && mem.percent >= 90) {
    issues.push({ kind: 'memory_high', tone: 'danger', value: Math.round(mem.percent) })
  } else if (mem && mem.percent >= 75) {
    issues.push({ kind: 'memory_warn', tone: 'warn', value: Math.round(mem.percent) })
  }

  if (cpu && cpu.percent >= 90) {
    issues.push({ kind: 'cpu_high', tone: 'danger', value: Math.round(cpu.percent) })
  } else if (cpu && cpu.percent >= 80) {
    issues.push({ kind: 'cpu_warn', tone: 'warn', value: Math.round(cpu.percent) })
  }

  const temp = Number(host?.temp_c)
  if (host?.temp_c != null && Number.isFinite(temp)) {
    if (temp >= 85) issues.push({ kind: 'temp_high', tone: 'danger', value: Math.round(temp) })
    else if (temp >= 75) issues.push({ kind: 'temp_warn', tone: 'warn', value: Math.round(temp) })
  }

  const partialStacks = Array.isArray(snapshot?.stacks)
    ? snapshot.stacks.filter((s) => s?.status === 'partial').length
    : 0
  if (partialStacks > 0) {
    issues.push({ kind: 'stack_partial', tone: 'warn', value: partialStacks })
  }

  if (relayStatus === 'pending') {
    issues.push({ kind: 'relay_pending', tone: 'warn' })
  }

  if (updateLevel === 'stale') {
    issues.push({ kind: 'image_stale', tone: 'warn' })
  } else if (updateLevel === 'outdated') {
    issues.push({ kind: 'image_outdated', tone: 'info' })
  }

  const hasDanger = issues.some((i) => i.tone === 'danger')
  const hasWarn = issues.some((i) => i.tone === 'warn')
  if (hasDanger) return { status: 'critical', rank: 0, issues }
  if (hasWarn) return { status: 'warn', rank: 1, issues }
  return { status: 'healthy', rank: 3, issues }
}

export function needsAttention(entry) {
  return Boolean(entry?.health && entry.health.status !== 'healthy')
}

export const FLEET_GROUPS = Object.freeze(['attention', 'healthy', 'offline'])

export function fleetGroupKey(entry) {
  if (!entry?.online) return 'offline'
  return entry.health?.status === 'healthy' ? 'healthy' : 'attention'
}

// Partition entries for the grouped card view, preserving incoming order
// within each group and dropping empty groups.
export function groupFleetEntries(entries = []) {
  const groups = { attention: [], healthy: [], offline: [] }
  for (const entry of entries) groups[fleetGroupKey(entry)].push(entry)
  return FLEET_GROUPS.map((key) => ({ key, entries: groups[key] })).filter(
    (group) => group.entries.length > 0,
  )
}

export function computeFleetSummary(entries = []) {
  let online = 0
  let offline = 0
  let healthy = 0
  let warn = 0
  let critical = 0
  let stacks = 0
  let containers = 0
  let running = 0
  let totalCores = 0
  let totalMemKb = 0
  let usedMemKb = 0
  let totalDiskBytes = 0
  let usedDiskBytes = 0
  const cpuValues = []

  for (const entry of entries) {
    const status = entry.health?.status || (entry.online ? 'healthy' : 'offline')
    if (entry.online) online++
    else offline++

    if (status === 'healthy') healthy++
    else if (status === 'critical') critical++
    else if (status === 'warn') warn++

    stacks += Number(entry.stat?.stacks) || 0
    containers += Number(entry.stat?.containers) || 0
    running += Number(entry.stat?.running) || 0

    const host = nodeHostObject(entry.snapshot, entry.summary)
    if (entry.online && host) {
      const cpu = clampPercent(host.cpu_percent)
      if (cpu != null) cpuValues.push(cpu)
      const cores = Number(host.cpus)
      if (Number.isFinite(cores) && cores > 0) totalCores += Math.round(cores)
      const memTotal = Number(host.mem_total_kb)
      if (Number.isFinite(memTotal) && memTotal > 0) {
        totalMemKb += memTotal
        usedMemKb += memoryUsedKb({ host })
      }
      const diskTotal = Number(host.disk_total_bytes)
      if (Number.isFinite(diskTotal) && diskTotal > 0) {
        totalDiskBytes += diskTotal
        usedDiskBytes += Math.max(0, Number(host.disk_used_bytes) || 0)
      }
    }
  }

  const total = entries.length
  const attention = warn + critical + offline
  const avgCpu = cpuValues.length
    ? cpuValues.reduce((sum, value) => sum + value, 0) / cpuValues.length
    : null
  const memPercent = totalMemKb > 0 ? clampPercent((usedMemKb / totalMemKb) * 100) : null
  const diskPercentTotal =
    totalDiskBytes > 0 ? clampPercent((usedDiskBytes / totalDiskBytes) * 100) : null

  return {
    total,
    online,
    offline,
    healthy,
    warn,
    critical,
    attention,
    stacks,
    containers,
    running,
    totalCores,
    totalMemKb,
    usedMemKb,
    totalDiskBytes,
    usedDiskBytes,
    avgCpu,
    memPercent,
    diskPercent: diskPercentTotal,
  }
}

export function filterFleetEntries(entries = [], { query = '', status = 'all' } = {}) {
  const q = String(query || '').trim().toLowerCase()
  return entries.filter((entry) => {
    if (status === 'online' && !entry.online) return false
    if (status === 'offline' && entry.online) return false
    if (status === 'healthy' && entry.health?.status !== 'healthy') return false
    if (status === 'attention' && !needsAttention(entry)) return false
    if (!q) return true
    const host = nodeHostObject(entry.snapshot, entry.summary)
    const haystack = [
      entry.machine?.name,
      entry.machine?.publicKey,
      entry.hostLabel,
      entry.ip,
      entry.osLabel,
      host?.os,
      host?.arch,
      host?.hostname,
      host?.hostname_override,
      host?.podman_version,
      entry.relay?.label,
    ]
    return haystack.some((field) => field && String(field).toLowerCase().includes(q))
  })
}

function metricValue(entry, key) {
  const meter = entry.meters?.find((m) => m.key === key)
  return meter ? meter.percent : -1
}

export function sortFleetEntries(entries = [], sortBy = 'lastSeen') {
  const list = [...entries]
  const byLastSeen = (a, b) =>
    (b.machine?.lastSeen || 0) - (a.machine?.lastSeen || 0) ||
    (b.machine?.addedAt || 0) - (a.machine?.addedAt || 0)

  list.sort((a, b) => {
    switch (sortBy) {
      case 'health': {
        const diff = (a.health?.rank ?? 3) - (b.health?.rank ?? 3)
        if (diff !== 0) return diff
        return byLastSeen(a, b)
      }
      case 'cpu': {
        const diff = metricValue(b, 'cpu') - metricValue(a, 'cpu')
        return diff !== 0 ? diff : byLastSeen(a, b)
      }
      case 'memory': {
        const diff = metricValue(b, 'memory') - metricValue(a, 'memory')
        return diff !== 0 ? diff : byLastSeen(a, b)
      }
      case 'disk': {
        const diff = metricValue(b, 'disk') - metricValue(a, 'disk')
        return diff !== 0 ? diff : byLastSeen(a, b)
      }
      case 'containers': {
        const diff = (Number(b.stat?.containers) || 0) - (Number(a.stat?.containers) || 0)
        return diff !== 0 ? diff : byLastSeen(a, b)
      }
      case 'name':
        return String(a.machine?.name || '').localeCompare(String(b.machine?.name || ''))
      case 'lastSeen':
      default:
        return byLastSeen(a, b)
    }
  })
  return list
}
