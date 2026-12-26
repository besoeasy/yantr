import { HISTORY_WINDOW_MS, MAX_HISTORY_POINTS, num, clamp, formatRate, formatTemperature, formatRpm, formatPercent } from './metricFormat.js'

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
