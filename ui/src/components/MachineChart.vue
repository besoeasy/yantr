<script setup>
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
import {
  formatClock,
  formatMetricValue,
  HISTORY_WINDOW_MS,
  linePath,
  areaPath,
  mapSeriesPoints,
  seriesForMetric,
  seriesSummary,
} from '../lib/machineMetrics.js'
const { t } = useI18n()

const props = defineProps({
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
})

const tabs = computed(() => [
  { key: 'cpu', label: t('machine.chart.tabCpu') },
  { key: 'memory', label: t('machine.chart.tabMemory') },
  { key: 'disk', label: t('machine.chart.tabDisk') },
  { key: 'network', label: t('machine.chart.tabNetwork') },
  { key: 'temperature', label: t('machine.chart.tabThermal') },
  { key: 'fan', label: t('machine.chart.tabFan') },
  { key: 'pressure', label: t('machine.chart.tabPressure') },
  { key: 'swap', label: t('machine.chart.tabSwap') },
])
const metric = ref('cpu')
const hoverIndex = ref(-1)
const WIDTH = 640
const HEIGHT = 218
const PAD_X = 40
const PAD_Y = 12

const series = computed(() =>
  seriesForMetric(props.samples, metric.value, {
    now: props.now,
    windowMs: HISTORY_WINDOW_MS,
  }),
)

const summary = computed(() => seriesSummary(series.value))

const maxForMetric = computed(() => {
  if (metric.value === 'cpu') return 100
  if (metric.value === 'memory') return 100
  if (metric.value === 'disk') return 100
  if (metric.value === 'pressure') return 100
  const peak = summary.value.peak
  if (peak == null) return undefined
  if (metric.value === 'temperature') return Math.max(peak * 1.15, 60)
  if (metric.value === 'fan') return Math.max(peak * 1.15, 1000)
  if (metric.value === 'swap') return Math.max(peak * 1.15, 1024)
  return Math.max(peak * 1.15, 1024)
})

const chart = computed(() => {
  const mapped = mapSeriesPoints(series.value, {
    width: WIDTH,
    height: HEIGHT,
    padX: PAD_X,
    padY: PAD_Y,
    min: 0,
    max: maxForMetric.value,
    windowStart: props.now - HISTORY_WINDOW_MS,
    windowEnd: props.now,
  })
  return {
    ...mapped,
    line: linePath(mapped.coords),
    area: mapped.coords.length ? areaPath(mapped.coords, HEIGHT - PAD_Y) : '',
  }
})

const yTicks = computed(() => {
  const max = chart.value.max
  const min = chart.value.min
  const mid = min + (max - min) / 2
  const vals = [max, mid, min]
  return vals.map((value, i) => ({
    value,
    label: formatMetricValue(metric.value, value, 0),
    y: PAD_Y + (i / 2) * (HEIGHT - PAD_Y * 2),
  }))
})

const xTicks = computed(() => {
  const now = props.now
  return [
    { t: now - HISTORY_WINDOW_MS, label: formatClock(now - HISTORY_WINDOW_MS) },
    { t: now - HISTORY_WINDOW_MS / 2, label: formatClock(now - HISTORY_WINDOW_MS / 2) },
    { t: now, label: t('machine.chart.now') },
  ].map((tick, i) => ({
    ...tick,
    x: PAD_X + (i / 2) * (WIDTH - PAD_X * 2),
  }))
})

const hovered = computed(() => {
  const coords = chart.value.coords
  if (hoverIndex.value < 0 || hoverIndex.value >= coords.length) return null
  const p = coords[hoverIndex.value]
  return {
    ...p,
    time: formatClock(p.t),
    valueLabel: formatMetricValue(metric.value, p.value, 1),
  }
})

function onPointerMove(event) {
  const coords = chart.value.coords
  if (!coords.length) return
  const rect = event.currentTarget.getBoundingClientRect()
  if (!rect.width) return
  const svgX = ((event.clientX - rect.left) / rect.width) * WIDTH
  let best = 0
  let bestDist = Infinity
  for (let i = 0; i < coords.length; i++) {
    const d = Math.abs(coords[i].x - svgX)
    if (d < bestDist) {
      bestDist = d
      best = i
    }
  }
  hoverIndex.value = best
}

function clearHover() {
  hoverIndex.value = -1
}

function selectMetric(key) {
  metric.value = key
  hoverIndex.value = -1
}

const summaryItems = computed(() => [
  { label: t('machine.chart.current'), value: formatMetricValue(metric.value, summary.value.current, 1) },
  { label: t('machine.chart.average'), value: formatMetricValue(metric.value, summary.value.average, 1) },
  { label: t('machine.chart.peak'), value: formatMetricValue(metric.value, summary.value.peak, 1) },
])

const currentTabLabel = computed(() => tabs.value.find((tab) => tab.key === metric.value)?.label || '')

</script>

<template>
  <section class="mv-card mv-chart mv-reveal" style="--i: 4" :aria-label="t('machine.auto.3d8ef5d4')">
    <header class="mv-card-head mv-chart-head">
      <div>
        <h3 class="mv-eyebrow">{{ t('machine.auto.81c0d915') }}</h3>
        <p class="mv-card-sub">{{ t('machine.auto.b48361c5') }}</p>
      </div>
      <div class="mv-seg mv-seg-tabs" role="tablist" :aria-label="t('machine.auto.7bb2cf02')">
        <button
          v-for="tab in tabs"
          :key="tab.key"
          type="button"
          role="tab"
          :aria-selected="metric === tab.key"
          :class="{ active: metric === tab.key }"
          @click="selectMetric(tab.key)"
        >
          {{ tab.label }}
        </button>
      </div>
    </header>

    <div class="mv-chart-summary">
      <div v-for="item in summaryItems" :key="item.label" class="mv-chart-stat">
        <span class="mv-chart-stat-label">{{ item.label }}</span>
        <span class="mv-chart-stat-value mv-num">{{ item.value }}</span>
      </div>
      <span class="mv-chart-ttl">{{ t('machine.auto.cbbe3a8b') }}</span>
    </div>

    <div class="mv-chart-canvas">
      <svg
        :key="metric"
        class="mv-chart-svg"
        :viewBox="`0 0 ${WIDTH} ${HEIGHT}`"
        preserveAspectRatio="none"
        role="img"
        :aria-label="t('machine.chart.aria', { metric: currentTabLabel })"
        @pointermove="onPointerMove"
        @pointerleave="clearHover"
      >
        <defs>
          <linearGradient id="mvChartFill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="currentColor" stop-opacity="0.16" />
            <stop offset="100%" stop-color="currentColor" stop-opacity="0" />
          </linearGradient>
        </defs>

        <g class="mv-chart-grid">
          <line
            v-for="tick in yTicks"
            :key="`y-${tick.label}`"
            :x1="PAD_X"
            :x2="WIDTH - PAD_X"
            :y1="tick.y"
            :y2="tick.y"
            vector-effect="non-scaling-stroke"
          />
          <line
            v-for="tick in xTicks.slice(1, 2)"
            :key="`x-${tick.label}`"
            :x1="tick.x"
            :x2="tick.x"
            :y1="PAD_Y"
            :y2="HEIGHT - PAD_Y"
            vector-effect="non-scaling-stroke"
          />
        </g>

        <template v-if="chart.coords.length">
          <path class="mv-chart-area" :d="chart.area" />
          <path
            v-if="chart.coords.length > 1"
            class="mv-chart-line mv-draw"
            :d="chart.line"
            pathLength="1"
            vector-effect="non-scaling-stroke"
          />
          <circle
            v-else
            class="mv-chart-dot"
            :cx="chart.coords[0].x"
            :cy="chart.coords[0].y"
            r="3"
            vector-effect="non-scaling-stroke"
          />
          <template v-if="hovered">
            <line
              class="mv-chart-crosshair"
              :x1="hovered.x"
              :x2="hovered.x"
              :y1="PAD_Y"
              :y2="HEIGHT - PAD_Y"
              vector-effect="non-scaling-stroke"
            />
            <circle
              class="mv-chart-hover-dot"
              :cx="hovered.x"
              :cy="hovered.y"
              r="4"
              vector-effect="non-scaling-stroke"
            />
          </template>
        </template>
      </svg>

      <div class="mv-chart-ylabels" aria-hidden="true">
        <span v-for="tick in yTicks" :key="`label-${tick.label}`">{{ tick.label }}</span>
      </div>
      <div class="mv-chart-xlabels" aria-hidden="true">
        <span v-for="tick in xTicks" :key="`label-${tick.label}`">{{ tick.label }}</span>
      </div>

      <div
        v-if="hovered"
        class="mv-chart-tooltip"
        :style="{
          left: `${Math.min(88, Math.max(12, (hovered.x / WIDTH) * 100))}%`,
          top: `${Math.max(4, (hovered.y / HEIGHT) * 100 - 8)}%`,
        }"
      >
        <span class="mv-chart-tip-time">{{ hovered.time }}</span>
        <strong class="mv-num">{{ hovered.valueLabel }}</strong>
      </div>

      <div v-if="!chart.coords.length" class="mv-chart-empty">
        <span v-if="loading">{{ t('machine.auto.8769fe24') }}</span>
        <span v-else-if="error">{{ t('machine.auto.97e619ea') }} {{ error }}</span>
        <span v-else>{{ t('machine.auto.c32e5dfe') }}</span>
      </div>
    </div>
  </section>
</template>
