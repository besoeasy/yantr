<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { Cpu, HardDrive, MemoryStick, Network } from '@lucide/vue'
import {
  areaPath,
  currentRates,
  diskPercent,
  formatBytes,
  formatKb,
  formatLoad,
  formatPercent,
  formatRate,
  HISTORY_WINDOW_MS,
  linePath,
  mapSeriesPoints,
  memoryPercent,
  memoryUsedKb,
  seriesForMetric,
} from '../lib/machineMetrics.js'
const { t } = useI18n()

const props = defineProps({
  snapshot: { type: Object, default: null },
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
})

const host = computed(() => props.snapshot?.host || {})
const rates = computed(() => currentRates(props.samples))

function sparkFor(metric, min, max) {
  const points = seriesForMetric(props.samples, metric, {
    now: props.now,
    windowMs: HISTORY_WINDOW_MS,
  })
  const chart = mapSeriesPoints(points, {
    width: 160,
    height: 38,
    padX: 1,
    padY: 4,
    min,
    max,
    windowStart: props.now - HISTORY_WINDOW_MS,
    windowEnd: props.now,
  })
  return {
    line: linePath(chart.coords),
    area: chart.coords.length ? areaPath(chart.coords, chart.height - 4) : '',
    points: chart.coords,
  }
}

const cards = computed(() => {
  const h = host.value
  const memUsed = memoryUsedKb(props.snapshot)
  const memTotal = Number(h.mem_total_kb) || 0
  const diskUsed = Number(h.disk_used_bytes) || 0
  const diskTotal = Number(h.disk_total_bytes) || 0
  const r = rates.value
  const cpus = h.cpus || '—'
  const swapNote =
    Number(h.swap_total_kb) > 0
      ? t('machine.vitals.swapNote', {
          used: formatKb(h.swap_used_kb, 1),
          total: formatKb(h.swap_total_kb, 1),
        })
      : ''
  const memPct = memTotal > 0 ? formatPercent(memoryPercent(props.snapshot), 1) : t('common.unknown')
  const diskPct = diskTotal > 0 ? formatPercent(diskPercent(props.snapshot), 1) : t('common.unknown')
  const netRate = r.netBps == null ? t('common.unknown') : formatRate(r.netBps)
  return [
    {
      key: 'cpu',
      label: t('machine.vitals.cpu'),
      icon: Cpu,
      main: formatPercent(h.cpu_percent, 0),
      part: '',
      note: t('machine.vitals.loadNote', { load: formatLoad(h.load1), cpus }),
      meter: clampPercent(h.cpu_percent),
      series: sparkFor('cpu', 0, 100),
      aria: t('machine.vitals.cpuAria', { percent: formatPercent(h.cpu_percent, 1) }),
    },
    {
      key: 'memory',
      label: t('machine.vitals.memory'),
      icon: MemoryStick,
      main: memTotal > 0 ? formatKb(memUsed, 1) : '—',
      part: memTotal > 0 ? `/ ${formatKb(memTotal, 1)}` : '',
      note:
        memTotal > 0
          ? t('machine.vitals.used', {
              percent: formatPercent(memoryPercent(props.snapshot), 0),
            }) + swapNote
          : t('machine.vitals.memUnavailable'),
      meter: memTotal > 0 ? clampPercent(memoryPercent(props.snapshot)) : null,
      series: sparkFor('memory', 0, 100),
      aria: t('machine.vitals.memAria', { value: memPct }),
    },
    {
      key: 'disk',
      label: t('machine.vitals.disk'),
      icon: HardDrive,
      main: diskTotal > 0 ? formatBytes(diskUsed, 1) : '—',
      part: diskTotal > 0 ? `/ ${formatBytes(diskTotal, 1)}` : '',
      note:
        diskTotal > 0
          ? `${t('machine.vitals.used', { percent: formatPercent(diskPercent(props.snapshot), 0) })} · ${h.disk_mount || '/'}${h.disk_fs ? ` (${h.disk_fs})` : ''}`
          : t('machine.vitals.rootNotExposed'),
      meter: diskTotal > 0 ? clampPercent(diskPercent(props.snapshot)) : null,
      series: sparkFor('disk', 0, 100),
      aria: t('machine.vitals.diskAria', { value: diskPct }),
    },
    {
      key: 'network',
      label: t('machine.vitals.network'),
      icon: Network,
      main: formatRate(r.netBps),
      part: '',
      note:
        r.netBps == null
          ? t('machine.vitals.collecting')
          : `↓ ${formatRate(r.netRxBps)} · ↑ ${formatRate(r.netTxBps)}`,
      meter: null,
      series: sparkFor('network', 0, undefined),
      aria: t('machine.vitals.networkAria', { value: netRate }),
    },
  ]
})

function clampPercent(value) {
  if (value == null || !Number.isFinite(Number(value))) return null
  return Math.max(0, Math.min(100, Number(value)))
}

function meterTone(value) {
  if (value == null) return ''
  if (value >= 90) return 'danger'
  if (value >= 75) return 'warn'
  return ''
}

</script>

<template>
  <section class="mv-vitals" :aria-label="t('machine.auto.07e7bb5d')">
    <article
      v-for="(card, index) in cards"
      :key="card.key"
      class="mv-vital mv-reveal"
      :style="{ '--i': index + 2 }"
      :aria-label="card.aria"
    >
      <div class="mv-vital-top">
        <span class="mv-vital-label">
          <component :is="card.icon" :size="13" />
          {{ card.label }}
        </span>
        <span class="mv-vital-window">1h</span>
      </div>
      <div class="mv-vital-value">
        <span class="mv-vital-main mv-num">{{ card.main }}</span>
        <span v-if="card.part" class="mv-vital-part mv-num">{{ card.part }}</span>
      </div>
      <p class="mv-vital-note">{{ card.note }}</p>
      <div
        v-if="card.meter != null"
        :class="['mv-vital-meter', meterTone(card.meter)]"
        aria-hidden="true"
      >
        <i :style="{ '--w': `${card.meter}%` }" />
      </div>
      <div class="mv-vital-spark">
        <svg viewBox="0 0 160 38" preserveAspectRatio="none" aria-hidden="true">
          <template v-if="card.series.points.length">
            <path class="mv-spark-area" :d="card.series.area" />
            <path
              v-if="card.series.points.length > 1"
              class="mv-spark-line mv-draw"
              :d="card.series.line"
              pathLength="1"
              vector-effect="non-scaling-stroke"
            />
            <circle
              v-else
              class="mv-spark-dot"
              :cx="card.series.points[0].x"
              :cy="card.series.points[0].y"
              r="2"
              vector-effect="non-scaling-stroke"
            />
          </template>
          <line v-else class="mv-spark-empty" x1="1" y1="28" x2="159" y2="28" vector-effect="non-scaling-stroke" />
        </svg>
      </div>
    </article>
  </section>
</template>
