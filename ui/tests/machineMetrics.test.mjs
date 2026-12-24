import test from 'node:test'
import assert from 'node:assert/strict'
import {
  attentionItems,
  compactSample,
  containerCounts,
  currentRates,
  deriveActivity,
  diskPercent,
  downsampleSeries,
  filterContainers,
  formatBytes,
  formatKb,
  formatMetricValue,
  formatPercent,
  formatRate,
  formatRpm,
  formatTemperature,
  formatWatts,
  formatUptime,
  HISTORY_WINDOW_MS,
  mapSeriesPoints,
  memoryPercent,
  memoryUsedKb,
  pressureSeverity,
  mergeHistory,
  networkRateSeries,
  podmanSecurityChips,
  seriesForMetric,
  seriesSummary,
  topConsumers,
} from '../src/lib/machineMetrics.js'

const now = 1_800_000_000_000

function snapshotAt(ts, overrides = {}) {
  const host = {
    hostname: 'node',
    mem_total_kb: 16 * 1024 * 1024,
    mem_available_kb: 8 * 1024 * 1024,
    disk_total_bytes: 100 * 1024 ** 3,
    disk_used_bytes: 40 * 1024 ** 3,
    cpu_percent: 12.5,
    net_rx_bytes: 1000,
    net_tx_bytes: 2000,
    disk_read_bytes: 3000,
    disk_write_bytes: 4000,
    ...(overrides.host || {}),
  }
  return {
    updated_at: Math.floor(ts / 1000),
    host,
    stacks: overrides.stacks || [{ id: 's1', metadata: { name: 'App' }, status: 'running' }],
    containers:
      overrides.containers || [
        { id: 'c1', name: 'web', state: 'running', stats: { cpu_percent: 12, mem_usage_bytes: 1024 } },
      ],
  }
}

test('formats byte, rate, percent and uptime values', () => {
  assert.equal(formatBytes(0), '0 B')
  assert.equal(formatKb(1024 * 1024, 1), '1.0 GB')
  assert.equal(formatRate(1536), '1.5 KB/s')
  assert.equal(formatRate(null), '—')
  assert.equal(formatPercent(12.345, 1), '12.3%')
  assert.equal(formatUptime(90061), '1d 1h')
  assert.equal(formatUptime(0), '—')
  assert.equal(formatMetricValue('network', 2048), '2.0 KB/s')
  assert.equal(formatMetricValue('memory', 50, 1), '50.0%')
  assert.equal(formatTemperature(61.25, 1), '61.3°C')
  assert.equal(formatTemperature(null), '—')
  assert.equal(formatRpm(1234), '1234 RPM')
  assert.equal(formatWatts(7.25), '7.3 W')
  assert.equal(formatWatts(42.4), '42 W')
  assert.equal(formatMetricValue('temperature', 55, 1), '55.0°C')
  assert.equal(formatMetricValue('fan', 900, 1), '900 RPM')
  assert.equal(formatMetricValue('pressure', 1.234, 2), '1.23%')
  assert.equal(formatMetricValue('swap', 2048), '2.0 KB/s')
})

test('compactSample handles snapshot and compact history shapes', () => {
  const full = compactSample(snapshotAt(now), { t: now })
  assert.equal(full.t, now)
  assert.equal(full.cpu, 12.5)
  assert.equal(full.memTotalKb, 16 * 1024 * 1024)
  assert.equal(memoryPercent(full), 50)
  assert.equal(memoryUsedKb(full), 8 * 1024 * 1024)
  assert.equal(diskPercent(full), 40)
  assert.equal(full.stacks[0].name, 'App')
  assert.equal(full.containers[0].name, 'web')

  const compact = { t: 100_000, memTotalKb: 100, memAvailKb: 25, diskTotal: 200, diskUsed: 50 }
  assert.equal(memoryPercent(compact), 75)
  assert.equal(diskPercent(compact), 25)
  assert.equal(compactSample(null), null)
})

test('mergeHistory sorts, dedupes by timestamp and trims the hour window', () => {
  const existing = [
    { t: now - 3 * 3600 * 1000, cpu: 1 },
    { t: now - 2000, cpu: 2 },
  ]
  const incoming = [
    { t: now - 2000, cpu: 3 },
    { t: now - 1000, cpu: 4 },
    { t: now + 3600 * 1000, cpu: 5 },
  ]
  const merged = mergeHistory(existing, incoming, { now, windowMs: 3600 * 1000 })
  assert.deepEqual(
    merged.map((s) => s.cpu),
    [3, 4],
  )
  const capped = mergeHistory(
    Array.from({ length: 10 }, (_, i) => ({ t: now - (10 - i) * 1000, cpu: i })),
    [],
    { now, maxPoints: 5 },
  )
  assert.deepEqual(
    capped.map((s) => s.cpu),
    [5, 6, 7, 8, 9],
  )
})

test('network rates and current rate handles counter resets and short series', () => {
  const samples = [
    { t: 0, netRx: 1000, netTx: 500, diskRead: 10, diskWrite: 20 },
    { t: 1000, netRx: 3000, netTx: 1500, diskRead: 110, diskWrite: 120 },
    { t: 2000, netRx: 100, netTx: 100, diskRead: 10, diskWrite: 20 },
    { t: 3000, netRx: 500, netTx: 300, diskRead: 10, diskWrite: 20 },
  ]
  const rates = networkRateSeries(samples)
  assert.equal(rates.length, 3)
  assert.equal(rates[0].rx, 2000)
  assert.equal(rates[0].tx, 1000)
  assert.equal(rates[0].total, 3000)
  // Counter reset yields zero instead of negative throughput.
  assert.equal(rates[1].rx, 0)
  assert.equal(rates[1].tx, 0)
  const cur = currentRates(samples)
  assert.equal(cur.netRxBps, 400)
  assert.equal(cur.netTxBps, 200)
  assert.equal(cur.netBps, 600)
  assert.equal(currentRates(samples.slice(0, 1)).netBps, null)
})

test('seriesForMetric filters to the hour window and maps values', () => {
  const raw = [
    { t: now - 2 * HISTORY_WINDOW_MS, cpu: 90, memTotalKb: 100, memAvailKb: 50, netRx: 0, netTx: 0 },
    { t: now - 50_000, cpu: 25, memTotalKb: 100, memAvailKb: 25, netRx: 1000, netTx: 500 },
    { t: now - 10_000, cpu: 50, memTotalKb: 100, memAvailKb: 10, netRx: 3000, netTx: 1500 },
  ]
  const cpu = seriesForMetric(raw, 'cpu', { now })
  assert.equal(cpu.length, 2)
  assert.deepEqual(cpu.map((p) => p.value), [25, 50])
  const mem = seriesForMetric(raw, 'memory', { now })
  assert.deepEqual(mem.map((p) => p.value), [75, 90])
  const net = seriesForMetric(raw, 'network', { now })
  assert.equal(net.length, 2)
  assert.equal(net[0].t, now - 50_000)
  assert.ok(net[0].value >= 0 && net[0].value < 1)
  assert.equal(net[1].value, 3000 / 40)
})

test('compactSample and seriesForMetric carry thermal, pressure and VM telemetry', () => {
  const snap = snapshotAt(now, {
    host: {
      temp_c: 58.5,
      fan_rpm: 1400,
      pressure: {
        ready: true,
        cpu: { ready: true, some_avg10: 1.5 },
        mem: { ready: true, some_avg10: 0.25 },
        io: { ready: false, some_avg10: 0 },
      },
      vm: { ready: true, swap_in_bps: 1024, swap_out_bps: 2048 },
    },
  })
  const sample = compactSample(snap, { t: now - 1000 })
  assert.equal(sample.tempC, 58.5)
  assert.equal(sample.fanRpm, 1400)
  assert.equal(sample.psiCpu, 1.5)
  assert.equal(sample.psiMem, 0.25)
  assert.equal(sample.psiIo, 0)
  assert.equal(sample.swapInBps, 1024)
  assert.equal(sample.swapOutBps, 2048)

  const unready = compactSample(
    snapshotAt(now, { host: { pressure: { ready: false }, vm: { ready: false } } }),
    { t: now - 500 },
  )
  assert.equal(unready.psiCpu, null)
  assert.equal(unready.swapInBps, null)

  const history = [
    { t: now - 60_000, tempC: 52, fanRpm: 900, psiCpu: 0.5, psiMem: 0.2, psiIo: 0, swapInBps: 0, swapOutBps: 100 },
    { t: now - 30_000, psiCpu: 1.2, psiMem: 3.4, psiIo: 0, swapInBps: 500, swapOutBps: 700 },
    { t: now - 10_000, tempC: 55, fanRpm: 1200 },
  ]
  assert.deepEqual(seriesForMetric(history, 'temperature', { now }).map((p) => p.value), [52, 55])
  assert.deepEqual(seriesForMetric(history, 'fan', { now }).map((p) => p.value), [900, 1200])
  assert.deepEqual(seriesForMetric(history, 'pressure', { now }).map((p) => p.value), [0.5, 3.4])
  assert.deepEqual(seriesForMetric(history, 'swap', { now }).map((p) => p.value), [100, 1200])
})

test('downsampleSeries bounds point count while keeping endpoints and spikes', () => {
  const points = Array.from({ length: 900 }, (_, i) => ({
    t: i * 1000,
    value: i === 451 ? 100 : Math.sin(i / 20) * 10,
  }))
  const down = downsampleSeries(points, 120)
  assert.ok(down.length <= 120 && down.length > 80)
  assert.equal(down[0], points[0])
  assert.equal(down[down.length - 1], points[points.length - 1])
  assert.ok(down.some((p) => p.value === 100))
  // Sorted by timestamp with no duplicates.
  for (let i = 1; i < down.length; i++) assert.ok(down[i].t > down[i - 1].t)
  assert.equal(downsampleSeries(points.slice(0, 10), 120).length, 10)
  assert.deepEqual(downsampleSeries(points, 3), [points[0], points[points.length - 1]])
})

test('mapSeriesPoints keeps coordinates in bounds and summary computes stats', () => {
  const points = [
    { t: now - 1000, value: 1 },
    { t: now, value: 3 },
  ]
  const mapped = mapSeriesPoints(points, {
    width: 100,
    height: 50,
    padX: 10,
    padY: 5,
    min: 0,
    max: 4,
    windowStart: now - 1000,
    windowEnd: now,
  })
  assert.equal(mapped.coords[0].x, 10)
  assert.equal(mapped.coords[1].x, 90)
  assert.equal(mapped.coords[1].y, 15)
  const summary = seriesSummary(points)
  assert.equal(summary.current, 3)
  assert.equal(summary.average, 2)
  assert.equal(summary.peak, 3)
  assert.equal(summary.min, 1)
  assert.deepEqual(seriesSummary([]), { current: null, average: null, peak: null, min: null })
})

test('deriveActivity emits stack and container transitions newest first', () => {
  const s1 = compactSample(snapshotAt(now - 5000), { t: now - 5000 })
  const s2 = compactSample(
    snapshotAt(now - 3000, {
      stacks: [{ id: 's1', metadata: { name: 'App' }, status: 'partial' }],
      containers: [
        { id: 'c1', name: 'web', state: 'running' },
        { id: 'c2', name: 'db', state: 'exited' },
      ],
    }),
    { t: now - 3000 },
  )
  const s3 = compactSample(
    snapshotAt(now - 1000, {
      stacks: [{ id: 's1', metadata: { name: 'App' }, status: 'running' }],
      containers: [{ id: 'c1', name: 'web', state: 'exited' }],
    }),
    { t: now - 1000 },
  )
  const events = deriveActivity([s1, s2, s3], 20)
  assert.equal(events[0].title, 'Container removed')
  assert.equal(events[0].detail, 'db')
  assert.equal(events[0].t, now - 1000)
  assert.ok(events.some((e) => e.title === 'Container stopped' && e.detail === 'web'))
  assert.ok(events.some((e) => e.title === 'App · partial'))
  assert.ok(events.some((e) => e.title === 'App · running'))
  assert.ok(events.every((e, i) => i === 0 || events[i - 1].t >= e.t))
})

test('attentionItems flags offline, podman failure, partial stacks and high usage', () => {
  const snap = snapshotAt(now, {
    host: {
      podman_ok: false,
      podman_error: 'socket missing',
      disk_used_bytes: 95 * 1024 ** 3,
      mem_available_kb: 0,
    },
    stacks: [
      { id: 's1', metadata: { name: 'App' }, status: 'running' },
      { id: 's2', metadata: { name: 'Broken' }, status: 'partial' },
    ],
  })
  const items = attentionItems(snap, false)
  assert.deepEqual(
    items.map((i) => i.title),
    ['Node is offline', 'Podman is unavailable', '1 stack partially running', 'Disk usage is high', 'Memory usage is high'],
  )
  assert.equal(items[1].tone, 'error')
  assert.deepEqual(attentionItems(null, false), [])
})

test('attentionItems surfaces full PSI stalls, mount fill and swap traffic', () => {
  const snap = snapshotAt(now, {
    host: {
      podman_ok: true,
      temp_c: 91,
      disks: [
        { mount: '/', used_pct: 40 },
        { mount: '/data', used_pct: 93 },
      ],
      pressure: {
        ready: true,
        cpu: { ready: true, full_avg10: 6.2 },
        mem: { ready: true, full_avg10: 0 },
        io: { ready: false, full_avg10: 9 },
      },
      vm: { ready: true, swap_in_bps: 1024, swap_out_bps: 0 },
    },
    stacks: [{ id: 's1', metadata: { name: 'App' }, status: 'running' }],
  })
  const titles = attentionItems(snap, true).map((i) => i.title)
  assert.deepEqual(titles, [
    'Host temperature is high',
    '1 filesystem nearly full',
    'Full pressure stalls',
    'Host is swapping',
  ])
  assert.ok(attentionItems(snap, true)[2].detail.startsWith('CPU 6.20%'))
})

test('pressure severity ignores noise and escalates real full stalls', () => {
  const io = { ready: true, some_avg10: 12, full_avg10: 0.34 }
  assert.deepEqual(pressureSeverity([io]), { key: 'ok', tone: 'ok', full: 0.34, some: 12 })
  assert.equal(pressureSeverity([{ ready: true, full_avg10: 5 }]).tone, 'warn')
  assert.equal(pressureSeverity([{ ready: true, full_avg10: 20 }]).tone, 'error')
  assert.equal(pressureSeverity([{ ready: true, some_avg10: 50 }]).key, 'some')
  // Entries the kernel did not expose are ignored.
  assert.equal(pressureSeverity([{ ready: false, full_avg10: 99 }]).key, 'ok')
  assert.equal(pressureSeverity([]).key, 'ok')

  const snap = snapshotAt(now, {
    host: { podman_ok: true, pressure: { ready: true, io } },
    stacks: [],
  })
  assert.equal(
    attentionItems(snap, true).some((item) => item.title === 'Full pressure stalls'),
    false,
  )
})

test('container filtering, counts and top consumers', () => {
  const containers = [
    { id: 'a', name: 'web', state: 'running', image: 'nginx', stats: { cpu_percent: 10, mem_usage_bytes: 500, mem_percent: 5 } },
    { id: 'b', name: 'db', state: 'running', image: 'postgres', stats: { cpu_percent: 60, mem_usage_bytes: 100, mem_percent: 50 } },
    { id: 'c', name: 'job', state: 'exited', image: 'alpine' },
  ]
  assert.deepEqual(containerCounts(containers), { all: 3, running: 2, stopped: 1 })
  assert.equal(filterContainers(containers, 'post', 'all')[0].name, 'db')
  assert.equal(filterContainers(containers, '', 'stopped')[0].name, 'job')
  assert.equal(filterContainers(containers, '', 'running').length, 2)

  const topCpu = topConsumers({ containers }, 'cpu', 2)
  assert.equal(topCpu[0].name, 'db')
  assert.equal(topCpu[0].barPercent, 100)
  assert.equal(topCpu[1].name, 'web')
  assert.ok(Math.abs(topCpu[1].barPercent - 100 / 6) < 0.01)
  const topMem = topConsumers({ containers }, 'mem', 2)
  assert.equal(topMem[0].name, 'web')
  assert.equal(topMem[0].barPercent, 100)
  assert.deepEqual(topConsumers({ containers: [] }, 'cpu'), [])
})

test('podman security chips drop options already shown as pills', () => {
  assert.deepEqual(
    podmanSecurityChips([
      'name=apparmor',
      'name=seccomp,profile=default',
      'name=rootless',
      'name=cgroupns',
    ]),
    ['cgroupns'],
  )
  assert.deepEqual(
    podmanSecurityChips(['name=seccomp,profile=unconfined', 'name=selinux', 'name=apparmor', 'name=cgroupns', 'name=cgroupns']),
    ['seccomp unconfined', 'cgroupns'],
  )
  assert.deepEqual(podmanSecurityChips(null), [])
})
