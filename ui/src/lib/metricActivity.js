import { num, formatBytes, formatTemperature, formatRate } from './metricFormat.js'

export function deriveActivity(samples, limit = 40) {
  const events = []
  let prev = null
  for (const s of samples || []) {
    if (prev) {
      const prevStacks = new Map((prev.stacks || []).map((x) => [x.id, x]))
      const curStacks = new Map((s.stacks || []).map((x) => [x.id, x]))
      for (const [id, st] of curStacks) {
        const old = prevStacks.get(id)
        if (!old) {
          events.push({
            key: `stack-new:${id}:${s.t}`,
            t: s.t,
            tone: 'ok',
            title: `${st.name} deployed`,
            detail: `Stack is ${st.status}`,
          })
        } else if (old.status !== st.status) {
          events.push({
            key: `stack:${id}:${s.t}`,
            t: s.t,
            tone: st.status === 'running' ? 'ok' : st.status === 'partial' ? 'warn' : 'neutral',
            title: `${st.name} · ${st.status}`,
            detail: `Status changed from ${old.status}`,
          })
        }
      }
      for (const [id, st] of prevStacks) {
        if (!curStacks.has(id)) {
          events.push({
            key: `stack-rm:${id}:${s.t}`,
            t: s.t,
            tone: 'neutral',
            title: `${st.name} removed`,
            detail: 'Stack files were deleted',
          })
        }
      }

      const prevContainers = new Map((prev.containers || []).map((x) => [x.id, x]))
      const curContainers = new Map((s.containers || []).map((x) => [x.id, x]))
      for (const [id, c] of curContainers) {
        const old = prevContainers.get(id)
        if (!old) {
          if (c.state === 'running') {
            events.push({
              key: `container-new:${id}:${s.t}`,
              t: s.t,
              tone: 'ok',
              title: `Container started`,
              detail: c.name,
            })
          }
        } else if (old.state !== c.state) {
          const tone =
            c.state === 'running' ? 'ok' : c.state === 'exited' || c.state === 'stopped' ? 'neutral' : 'warn'
          events.push({
            key: `container:${id}:${s.t}`,
            t: s.t,
            tone,
            title: `Container ${c.state === 'exited' ? 'stopped' : c.state}`,
            detail: c.name,
          })
        }
      }
      for (const [id, c] of prevContainers) {
        if (!curContainers.has(id)) {
          events.push({
            key: `container-rm:${id}:${s.t}`,
            t: s.t,
            tone: 'neutral',
            title: 'Container removed',
            detail: c.name,
          })
        }
      }
    }
    prev = s
  }
  const seen = new Set()
  const deduped = []
  for (let i = events.length - 1; i >= 0; i--) {
    const ev = events[i]
    if (seen.has(ev.key)) continue
    seen.add(ev.key)
    deduped.push(ev)
    if (deduped.length >= limit) break
  }
  return deduped.sort((a, b) => b.t - a.t)
}

// PSI percentages are usually tiny; a fraction of a percent of "full" time is
// measurement noise, not a stall worth an alert. These thresholds are shared
// by the attention list and the pressure card so both agree.
export const PRESSURE_FULL_PCT = 5
export const PRESSURE_FULL_CRITICAL_PCT = 20
export const PRESSURE_SOME_PCT = 50

export function pressureSeverity(entries) {
  const list = (Array.isArray(entries) ? entries : []).filter((entry) => entry?.ready)
  const peak = (key) => list.reduce((max, entry) => Math.max(max, Number(entry?.[key]) || 0), 0)
  const full = peak('full_avg10')
  const some = peak('some_avg10')
  if (full >= PRESSURE_FULL_CRITICAL_PCT) return { key: 'full', tone: 'error', full, some }
  if (full >= PRESSURE_FULL_PCT) return { key: 'full', tone: 'warn', full, some }
  if (some >= PRESSURE_SOME_PCT) return { key: 'some', tone: 'warn', full, some }
  return { key: 'ok', tone: 'ok', full, some }
}

export function attentionItems(snapshot, online = true) {
  const items = []
  if (!snapshot) return items
  const host = snapshot.host || {}
  if (!online) {
    items.push({
      tone: 'warn',
      title: 'Node is offline',
      detail: 'No fresh state has arrived from this node in the last few seconds.',
    })
  }
  if (!host.podman_ok) {
    items.push({
      tone: 'error',
      title: 'Podman is unavailable',
      detail: host.podman_error || 'The Podman socket did not respond.',
    })
  }
  const partial = (snapshot.stacks || []).filter((s) => s.status === 'partial')
  if (partial.length) {
    items.push({
      tone: 'warn',
      title: `${partial.length} stack${partial.length === 1 ? '' : 's'} partially running`,
      detail: partial.map((s) => s.metadata?.name || s.id).join(', '),
      link: { kind: 'stacks' },
    })
  }
  const diskPct = num(host.disk_total_bytes) > 0 ? (num(host.disk_used_bytes) / num(host.disk_total_bytes)) * 100 : 0
  if (diskPct >= 90) {
    items.push({
      tone: 'warn',
      title: 'Disk usage is high',
      detail: `${Math.round(diskPct)}% of ${formatBytes(host.disk_total_bytes)} is used.`,
      link: { kind: 'metric', domain: 'disk' },
    })
  }
  const memPct =
    num(host.mem_total_kb) > 0
      ? ((num(host.mem_total_kb) - num(host.mem_available_kb)) / num(host.mem_total_kb)) * 100
      : 0
  if (memPct >= 95) {
    items.push({
      tone: 'warn',
      title: 'Memory usage is high',
      detail: `${Math.round(memPct)}% of host memory is in use.`,
      link: { kind: 'metric', domain: 'memory' },
    })
  }
  if (host.temp_c != null && Number(host.temp_c) >= 85) {
    items.push({
      tone: 'warn',
      title: 'Host temperature is high',
      detail: `Hottest sensor reads ${formatTemperature(host.temp_c, 1)}.`,
      link: { kind: 'metric', domain: 'thermal' },
    })
  }
  const fullDisks = (host.disks || []).filter(
    (d) => d && d.mount !== '/' && Number(d.used_pct) >= 90,
  )
  if (fullDisks.length) {
    items.push({
      tone: 'warn',
      title: `${fullDisks.length} filesystem${fullDisks.length === 1 ? '' : 's'} nearly full`,
      detail: fullDisks
        .map((d) => `${d.mount} at ${Math.round(Number(d.used_pct))}%`)
        .join(', '),
      link: { kind: 'metric', domain: 'disk' },
    })
  }
  const pressure = host.pressure?.ready ? host.pressure : null
  if (pressure) {
    const rows = [
      ['CPU', pressure.cpu],
      ['memory', pressure.mem],
      ['I/O', pressure.io],
    ]
    const stalled = rows.filter(
      ([, entry]) => entry?.ready && Number(entry.full_avg10) >= PRESSURE_FULL_PCT,
    )
    if (stalled.length) {
      items.push({
        tone: pressureSeverity(rows.map(([, entry]) => entry)).tone,
        title: 'Full pressure stalls',
        detail: stalled
          .map(([label, entry]) => `${label} ${Number(entry.full_avg10).toFixed(2)}%`)
          .join(' · '),
        link: { kind: 'metric', domain: 'pressure' },
      })
    }
  }
  if (host.vm?.ready) {
    const swapIn = Number(host.vm.swap_in_bps || 0)
    const swapOut = Number(host.vm.swap_out_bps || 0)
    if (swapIn > 0 || swapOut > 0) {
      items.push({
        tone: 'warn',
        title: 'Host is swapping',
        detail: `In ${formatRate(swapIn)} · out ${formatRate(swapOut)}.`,
        link: { kind: 'metric', domain: 'memory' },
      })
    }
  }
  return items
}

export function filterContainers(containers, query = '', status = 'all') {
  const q = String(query || '').trim().toLowerCase()
  return (containers || []).filter((c) => {
    const running = String(c.state || '').toLowerCase() === 'running'
    if (status === 'running' && !running) return false
    if (status === 'stopped' && running) return false
    if (!q) return true
    return [c.name, c.image, c.stack, c.service].some((v) =>
      String(v || '').toLowerCase().includes(q),
    )
  })
}

export function containerCounts(containers) {
  const list = containers || []
  const running = list.filter((c) => String(c.state || '').toLowerCase() === 'running').length
  return { all: list.length, running, stopped: list.length - running }
}

export function topConsumers(snapshot, metric = 'cpu', limit = 5) {
  const containers = (snapshot?.containers || []).filter((c) => c.stats)
  const rows = containers.map((c) => ({
    id: c.id,
    name: c.name || c.id,
    stack: c.stack || '',
    service: c.service || '',
    state: c.state || '',
    cpu: num(c.stats.cpu_percent),
    memBytes: num(c.stats.mem_usage_bytes),
    memPercent: num(c.stats.mem_percent),
  }))
  rows.sort((a, b) =>
    metric === 'mem'
      ? b.memBytes - a.memBytes || b.cpu - a.cpu
      : b.cpu - a.cpu || b.memBytes - a.memBytes,
  )
  const top = rows.slice(0, limit)
  const maxValue = top.reduce((m, r) => Math.max(m, metric === 'mem' ? r.memBytes : r.cpu), 0)
  return top.map((r) => ({
    ...r,
    barPercent: maxValue > 0 ? ((metric === 'mem' ? r.memBytes : r.cpu) / maxValue) * 100 : 0,
  }))
}

// Podman reports securityOptions as raw "name=..." strings. Seccomp,
// AppArmor, SELinux and rootless already have summary pills, so only surface
// extra or non-default profiles as chips.
export function podmanSecurityChips(options) {
  const chips = []
  for (const raw of options || []) {
    const value = String(raw || '').trim()
    if (!value) continue
    const normalized = value.replace(/^name=/i, '')
    const lower = normalized.toLowerCase()
    if (/^(apparmor|selinux|rootless)$/.test(lower)) continue
    if (lower === 'seccomp' || /^seccomp,profile=default$/.test(lower)) continue
    const seccomp = lower.match(/^seccomp,profile=(.+)$/)
    if (seccomp) {
      chips.push(`seccomp ${seccomp[1]}`)
      continue
    }
    chips.push(normalized)
  }
  return [...new Set(chips)]
}
