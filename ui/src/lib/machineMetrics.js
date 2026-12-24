// Pure helpers behind the machine page charts, vitals, activity and filtering.
// History is rebuilt from the node's six-hour vitals ring (falling back to retained relay state).
import { activeLocale } from '../i18n/translate.js'
import { compactUnit } from './time.js'

export const HISTORY_WINDOW_MS = 6 * 60 * 60 * 1000
export const HISTORY_MAX_WINDOW_MS = 7 * 24 * 60 * 60 * 1000
export const MAX_HISTORY_POINTS = 900
export const HISTORY_MAX_POINTS = 12000
// Range views share one cache; each uses the coarsest step that still fits a
// readable chart, so the daemon returns only the resolution the UI needs.
export const HISTORY_RANGES = Object.freeze([
  Object.freeze({ key: '6h', windowMs: 6 * 60 * 60 * 1000, stepSec: 60 }),
  Object.freeze({ key: '24h', windowMs: 24 * 60 * 60 * 1000, stepSec: 300 }),
  Object.freeze({ key: '7d', windowMs: 7 * 24 * 60 * 60 * 1000, stepSec: 900 }),
])

export function historyRange(key) {
  return HISTORY_RANGES.find((range) => range.key === key) || HISTORY_RANGES[0]
}

function num(v) {
  const n = Number(v)
  return Number.isFinite(n) ? n : 0
}

function clamp(v, lo, hi) {
  return Math.min(hi, Math.max(lo, v))
}

export function formatBytes(n, digits) {
  const value = num(n)
  if (!value) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  const sign = value < 0 ? '-' : ''
  let v = Math.abs(value)
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  const places = digits ?? (i === 0 ? 0 : 1)
  return `${sign}${v.toFixed(places)} ${units[i]}`
}

export function formatKb(kb, digits) {
  return formatBytes(num(kb) * 1024, digits)
}

export function formatRate(bytesPerSec) {
  if (bytesPerSec == null || !Number.isFinite(Number(bytesPerSec))) return '—'
  return `${formatBytes(Math.max(0, Number(bytesPerSec)))}/s`
}

export function formatUptime(sec) {
  const total = Math.max(0, Math.floor(num(sec)))
  if (!total) return '—'
  const d = Math.floor(total / 86400)
  const h = Math.floor((total % 86400) / 3600)
  const m = Math.floor((total % 3600) / 60)
  if (d) return `${compactUnit('day', d)} ${compactUnit('hour', h)}`
  if (h) return `${compactUnit('hour', h)} ${compactUnit('minute', m)}`
  return compactUnit('minute', m)
}

export function formatPercent(value, digits = 0) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  return `${Number(value).toFixed(digits)}%`
}

export function formatLoad(value) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  return Number(value).toFixed(2)
}

export function formatTemperature(value, digits = 1) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  return `${Number(value).toFixed(digits)}°C`
}

export function formatRpm(value) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  return `${Math.round(Number(value))} RPM`
}

export function formatWatts(value) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  const n = Number(value)
  return n < 10 ? `${n.toFixed(1)} W` : `${Math.round(n)} W`
}

export function formatClock(ts, withSeconds = false) {
  try {
    return new Date(ts).toLocaleTimeString(
      activeLocale(),
      withSeconds
        ? { hour: '2-digit', minute: '2-digit', second: '2-digit' }
        : { hour: '2-digit', minute: '2-digit' },
    )
  } catch {
    return ''
  }
}

export function memoryUsedKb(sample) {
  if (!sample) return 0
  if (sample.host) {
    return Math.max(0, num(sample.host.mem_total_kb) - num(sample.host.mem_available_kb))
  }
  return Math.max(0, num(sample.memTotalKb) - num(sample.memAvailKb))
}

export function memoryPercent(sample) {
  if (!sample) return 0
  const total = sample.host ? num(sample.host.mem_total_kb) : num(sample.memTotalKb)
  if (total <= 0) return 0
  return clamp((memoryUsedKb(sample) / total) * 100, 0, 100)
}

export function diskPercent(sample) {
  if (!sample) return 0
  const total = sample.host ? num(sample.host.disk_total_bytes) : num(sample.diskTotal)
  const used = sample.host ? num(sample.host.disk_used_bytes) : num(sample.diskUsed)
  if (total <= 0) return 0
  return clamp((used / total) * 100, 0, 100)
}

export function summarizeSnapshot(snapshot) {
  if (!snapshot) return { stacks: [], containers: [] }
  return {
    stacks: (snapshot.stacks || []).map((s) => ({
      id: s.id,
      name: s.metadata?.name || s.id,
      status: s.status || 'unknown',
    })),
    containers: (snapshot.containers || []).map((c) => ({
      id: c.id,
      name: c.name || c.id,
      state: c.state || 'unknown',
    })),
  }
}

export function compactSample(snapshot, options = {}) {
  if (!snapshot) return null
  const host = snapshot.host || {}
  const updated = num(snapshot.updated_at)
  const t =
    options.t != null && Number.isFinite(Number(options.t))
      ? Number(options.t)
      : updated > 0
        ? updated * 1000
        : Date.now()
  const summary = summarizeSnapshot(snapshot)
  const pressure = host.pressure?.ready ? host.pressure : null
  const vm = host.vm?.ready ? host.vm : null
  const opt = (v) => (v == null || !Number.isFinite(Number(v)) ? null : Number(v))
  return {
    t,
    cpu: clamp(num(host.cpu_percent), 0, 100),
    load1: num(host.load1),
    memTotalKb: num(host.mem_total_kb),
    memAvailKb: num(host.mem_available_kb),
    diskTotal: num(host.disk_total_bytes),
    diskUsed: num(host.disk_used_bytes),
    netRx: num(host.net_rx_bytes),
    netTx: num(host.net_tx_bytes),
    diskRead: num(host.disk_read_bytes),
    diskWrite: num(host.disk_write_bytes),
    tempC: opt(host.temp_c),
    fanRpm: opt(host.fan_rpm),
    psiCpu: pressure ? opt(pressure.cpu?.some_avg10) : null,
    psiMem: pressure ? opt(pressure.mem?.some_avg10) : null,
    psiIo: pressure ? opt(pressure.io?.some_avg10) : null,
    swapInBps: vm ? opt(vm.swap_in_bps) : null,
    swapOutBps: vm ? opt(vm.swap_out_bps) : null,
    stacks: summary.stacks,
    containers: summary.containers,
  }
}

export function mergeHistory(existing, incoming, options = {}) {
  const now = options.now ?? Date.now()
  const windowMs = options.windowMs ?? HISTORY_WINDOW_MS
  const maxPoints = options.maxPoints ?? MAX_HISTORY_POINTS
  const futureMs = options.futureMs ?? 5000
  const byT = new Map()
  const add = (sample) => {
    if (!sample || !Number.isFinite(sample.t)) return
    if (sample.t < now - windowMs || sample.t > now + futureMs) return
    byT.set(sample.t, sample)
  }
  for (const sample of existing || []) add(sample)
  for (const sample of incoming || []) add(sample)
  const sorted = [...byT.values()].sort((a, b) => a.t - b.t)
  if (sorted.length > maxPoints) return sorted.slice(sorted.length - maxPoints)
  return sorted
}

function counterRate(prev, cur, key, dt) {
  const a = num(prev?.[key])
  const b = num(cur?.[key])
  if (!prev || dt <= 0 || b < a) return null
  return (b - a) / dt
}

export function networkRateSeries(samples) {
  const out = []
  const list = samples || []
  for (let i = 1; i < list.length; i++) {
    const dt = (list[i].t - list[i - 1].t) / 1000
    if (dt <= 0) continue
    const rx = counterRate(list[i - 1], list[i], 'netRx', dt)
    const tx = counterRate(list[i - 1], list[i], 'netTx', dt)
    const safeRx = rx == null ? 0 : rx
    const safeTx = tx == null ? 0 : tx
    out.push({ t: list[i].t, rx: safeRx, tx: safeTx, total: safeRx + safeTx })
  }
  return out
}

export function currentRates(samples) {
  const list = samples || []
  if (list.length < 2) {
    return {
      netRxBps: null,
      netTxBps: null,
      netBps: null,
      diskReadBps: null,
      diskWriteBps: null,
      diskBps: null,
    }
  }
  const prev = list[list.length - 2]
  const cur = list[list.length - 1]
  const dt = (cur.t - prev.t) / 1000
  if (dt <= 0) {
    return {
      netRxBps: null,
      netTxBps: null,
      netBps: null,
      diskReadBps: null,
      diskWriteBps: null,
      diskBps: null,
    }
  }
  const rate = (key) => {
    const v = counterRate(prev, cur, key, dt)
    return v == null ? 0 : v
  }
  const netRxBps = rate('netRx')
  const netTxBps = rate('netTx')
  const diskReadBps = rate('diskRead')
  const diskWriteBps = rate('diskWrite')
  return {
    netRxBps,
    netTxBps,
    netBps: netRxBps + netTxBps,
    diskReadBps,
    diskWriteBps,
    diskBps: diskReadBps + diskWriteBps,
  }
}

// Reduce a dense series before rendering it. The first/last samples and the
// min/max of each time bucket are kept, so spikes survive while SVG paths and
// DOM attribute updates stay small. Charts refresh every couple of seconds, so
// a full 900-point smooth path per spark adds up quickly.
export function downsampleSeries(points, maxPoints) {
  const list = (points || []).filter((p) => p && Number.isFinite(p.value))
  const limit = Math.floor(Number(maxPoints) || 0)
  if (limit < 3 || list.length <= limit) return list
  if (limit < 4) return [list[0], list[list.length - 1]]
  const buckets = Math.floor((limit - 2) / 2)
  const step = (list.length - 2) / buckets
  const out = [list[0]]
  let lastIndex = 0
  for (let b = 0; b < buckets; b++) {
    const start = 1 + Math.floor(b * step)
    const end = Math.min(list.length - 1, 1 + Math.floor((b + 1) * step))
    if (start >= list.length - 1) break
    let lo = start
    let hi = start
    for (let i = start; i < end; i++) {
      if (list[i].value < list[lo].value) lo = i
      if (list[i].value > list[hi].value) hi = i
    }
    const first = Math.min(lo, hi)
    const second = Math.max(lo, hi)
    for (const index of [first, second]) {
      if (index <= lastIndex || index >= list.length - 1) continue
      out.push(list[index])
      lastIndex = index
    }
  }
  if (lastIndex < list.length - 1) out.push(list[list.length - 1])
  return out
}

export function seriesForMetric(samples, metric, options = {}) {
  const now = options.now ?? Date.now()
  const windowMs = options.windowMs ?? HISTORY_WINDOW_MS
  const start = now - windowMs
  const list = (samples || []).filter((s) => s && s.t >= start && s.t <= now + 2000)
  let points = []
  if (metric === 'cpu') {
    points = list.map((s) => ({ t: s.t, value: clamp(num(s.cpu), 0, 100) }))
  } else if (metric === 'memory') {
    points = list.map((s) => ({ t: s.t, value: memoryPercent(s) }))
  } else if (metric === 'disk') {
    points = list.map((s) => ({ t: s.t, value: diskPercent(s) }))
  } else if (metric === 'network') {
    const rates = networkRateSeries(samples || []).filter((p) => p.t >= start && p.t <= now + 2000)
    points = rates.map((p) => ({ t: p.t, value: p.total }))
  } else if (metric === 'temperature') {
    points = list
      .filter((s) => s.tempC != null && Number.isFinite(Number(s.tempC)))
      .map((s) => ({ t: s.t, value: Number(s.tempC) }))
  } else if (metric === 'fan') {
    points = list
      .filter((s) => s.fanRpm != null && Number.isFinite(Number(s.fanRpm)))
      .map((s) => ({ t: s.t, value: Number(s.fanRpm) }))
  } else if (metric === 'pressure') {
    points = list
      .map((s) => {
        const vals = [s.psiCpu, s.psiMem, s.psiIo]
          .filter((v) => v != null && Number.isFinite(Number(v)))
          .map(Number)
        if (!vals.length) return null
        return { t: s.t, value: Math.max(...vals) }
      })
      .filter(Boolean)
  } else if (metric === 'swap') {
    points = list
      .filter((s) => s.swapInBps != null || s.swapOutBps != null)
      .map((s) => ({ t: s.t, value: num(s.swapInBps) + num(s.swapOutBps) }))
  }
  return options.maxPoints ? downsampleSeries(points, options.maxPoints) : points
}

export function mapSeriesPoints(points, options = {}) {
  const width = options.width ?? 300
  const height = options.height ?? 60
  const padX = options.padX ?? 0
  const padY = options.padY ?? 4
  const list = downsampleSeries(points, options.maxPoints)
  if (!list.length) {
    return { coords: [], min: 0, max: 1, width, height }
  }
  let lo
  let hi
  const values = list.map((p) => p.value)
  if (options.min != null) {
    lo = options.min
  } else {
    lo = Math.min(...values)
  }
  if (options.max != null) {
    hi = options.max
  } else {
    hi = Math.max(...values)
  }
  if (options.min == null || options.max == null) {
    if (hi === lo) {
      if (hi === 0) {
        lo = 0
        hi = 1
      } else {
        const pad = Math.max(Math.abs(hi) * 0.1, 0.5)
        if (options.min == null) lo = hi - pad
        if (options.max == null) hi = hi + pad
      }
    } else {
      const span = hi - lo
      if (options.min == null) lo -= span * 0.08
      if (options.max == null) hi += span * 0.08
    }
  }
  if (lo < 0 && options.min == null) lo = 0
  if (hi <= lo) hi = lo + 1

  const startT = options.windowStart ?? list[0].t
  const endT = options.windowEnd ?? list[list.length - 1].t
  const spanT = endT - startT || 1
  const innerW = Math.max(0, width - padX * 2)
  const innerH = Math.max(0, height - padY * 2)
  const coords = list.map((p) => {
    const ratioT = options.windowStart != null || options.windowEnd != null ? (p.t - startT) / spanT : list.length > 1 ? (p.t - startT) / spanT : 1
    const x = padX + clamp(ratioT, 0, 1) * innerW
    const y = padY + innerH - ((p.value - lo) / (hi - lo)) * innerH
    return { x, y, t: p.t, value: p.value }
  })
  return { coords, min: lo, max: hi, width, height }
}

export function linePath(coords, smooth = true) {
  if (!coords?.length) return ''
  const f = (n) => Number(n.toFixed(2))
  if (coords.length === 1 || !smooth) {
    return coords.map((p, i) => `${i ? 'L' : 'M'}${f(p.x)} ${f(p.y)}`).join(' ')
  }
  let d = `M${f(coords[0].x)} ${f(coords[0].y)}`
  for (let i = 0; i < coords.length - 1; i++) {
    const p0 = coords[i]
    const p1 = coords[i + 1]
    const mx = (p0.x + p1.x) / 2
    d += ` C${f(mx)} ${f(p0.y)} ${f(mx)} ${f(p1.y)} ${f(p1.x)} ${f(p1.y)}`
  }
  return d
}

export function areaPath(coords, baseline = 0, smooth = true) {
  if (!coords?.length) return ''
  const line = linePath(coords, smooth)
  const first = coords[0]
  const last = coords[coords.length - 1]
  const b = Number(baseline.toFixed(2))
  return `${line} L${Number(last.x.toFixed(2))} ${b} L${Number(first.x.toFixed(2))} ${b} Z`
}

export function seriesSummary(points) {
  const list = (points || []).filter((p) => p && Number.isFinite(p.value))
  if (!list.length) return { current: null, average: null, peak: null, min: null }
  let sum = 0
  let peak = -Infinity
  let min = Infinity
  for (const p of list) {
    sum += p.value
    if (p.value > peak) peak = p.value
    if (p.value < min) min = p.value
  }
  return {
    current: list[list.length - 1].value,
    average: sum / list.length,
    peak,
    min,
  }
}

export function formatMetricValue(metric, value, digits) {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  if (metric === 'network') return formatRate(value)
  if (metric === 'temperature') return formatTemperature(value, digits ?? 1)
  if (metric === 'fan') return formatRpm(value)
  if (metric === 'swap') return formatRate(value)
  if (metric === 'pressure') return `${Number(value).toFixed(digits ?? 2)}%`
  return formatPercent(value, digits ?? (metric === 'memory' ? 0 : 1))
}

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
