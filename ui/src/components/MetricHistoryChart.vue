<script setup>
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  formatClock,
  formatMetricValue,
  HISTORY_RANGES,
  historyRange,
  linePath,
  areaPath,
  mapSeriesPoints,
  seriesForMetric,
  seriesSummary,
} from '../lib/machineMetrics.js'
import { measure } from '../lib/diag.js'

const props = defineProps({
  metric: { type: String, required: true },
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  title: { type: String, default: '' },
  subtitle: { type: String, default: '' },
  rangeKey: { type: String, default: '6h' },
})
const emit = defineEmits(['select-range'])

const { t } = useI18n()
const hoverIndex = ref(-1)
const WIDTH = 640
const HEIGHT = 218
const PAD_X = 40
const PAD_Y = 12

const rangeMs = computed(() => historyRange(props.rangeKey).windowMs)

const series = computed(() =>
  measure('chart.series', () =>
    seriesForMetric(props.samples, props.metric, {
      now: props.now,
      windowMs: rangeMs.value,
    }),
  ),
)

const summary = computed(() => seriesSummary(series.value))

const maxForMetric = computed(() => {
  if (props.metric === 'cpu' || props.metric === 'memory' || props.metric === 'disk' || props.metric === 'pressure') return 100
  const peak = summary.value.peak
  if (peak == null) return undefined
  if (props.metric === 'temperature') return Math.max(peak * 1.15, 60)
  if (props.metric === 'swap' || props.metric === 'network') return Math.max(peak * 1.15, 1024)
  return Math.max(peak * 1.15, 1)
})

const chart = computed(() =>
  measure('chart.path', () => {
    const mapped = mapSeriesPoints(series.value, {
      width: WIDTH,
      height: HEIGHT,
      padX: PAD_X,
      padY: PAD_Y,
      min: 0,
      max: maxForMetric.value,
      windowStart: props.now - rangeMs.value,
      windowEnd: props.now,
      maxPoints: 320,
    })
    return {
      ...mapped,
      line: linePath(mapped.coords),
      area: mapped.coords.length ? areaPath(mapped.coords, HEIGHT - PAD_Y) : '',
    }
  }),
)

const yTicks = computed(() => {
  const max = chart.value.max
  const min = chart.value.min
  const mid = min + (max - min) / 2
  return [max, mid, min].map((value, i) => ({
    value,
    label: formatMetricValue(props.metric, value, 0),
    y: PAD_Y + (i / 2) * (HEIGHT - PAD_Y * 2),
  }))
})

const xTicks = computed(() => {
  const now = props.now
  const windowMs = rangeMs.value
  return [
    { t: now - windowMs, label: formatClock(now - windowMs) },
    { t: now - windowMs / 2, label: formatClock(now - windowMs / 2) },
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
    valueLabel: formatMetricValue(props.metric, p.value, 1),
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

const summaryItems = computed(() => [
  { label: t('machine.chart.current'), value: formatMetricValue(props.metric, summary.value.current, 1) },
  { label: t('machine.chart.average'), value: formatMetricValue(props.metric, summary.value.average, 1) },
  { label: t('machine.chart.peak'), value: formatMetricValue(props.metric, summary.value.peak, 1) },
])
</script>

<template>
  <section class="mv-card mv-chart mv-reveal" :aria-label="title || t('machine.auto.3d8ef5d4')">
    <header class="mv-card-head mv-chart-head">
      <div>
        <h3 class="mv-eyebrow">{{ title || t('machine.auto.81c0d915') }}</h3>
        <p v-if="subtitle" class="mv-card-sub">{{ subtitle }}</p>
      </div>
      <div class="mv-seg mv-seg-mini" role="tablist" :aria-label="t('machine.chart.rangeAria')">
        <button
          v-for="range in HISTORY_RANGES"
          :key="range.key"
          type="button"
          role="tab"
          :aria-selected="range.key === rangeKey"
          :class="{ active: range.key === rangeKey }"
          @click="emit('select-range', range.key)"
        >
          {{ range.key }}
        </button>
      </div>
    </header>

    <div class="mv-chart-summary">
      <div v-for="item in summaryItems" :key="item.label" class="mv-chart-stat">
        <span class="mv-chart-stat-label">{{ item.label }}</span>
        <span class="mv-chart-stat-value mv-num">{{ item.value }}</span>
      </div>
    </div>

    <div class="mv-chart-canvas">
      <svg
        class="mv-chart-svg"
        :viewBox="`0 0 ${WIDTH} ${HEIGHT}`"
        preserveAspectRatio="none"
        role="img"
        :aria-label="title"
        @pointermove="onPointerMove"
        @pointerleave="clearHover"
      >
        <defs>
          <linearGradient :id="`mhFill-${metric}`" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="currentColor" stop-opacity="0.16" />
            <stop offset="100%" stop-color="currentColor" stop-opacity="0" />
          </linearGradient>
        </defs>

        <g class="mv-chart-grid">
          <line
            v-for="tick in yTicks"
            :key="`y-${tick.label}-${tick.y}`"
            :x1="PAD_X"
            :x2="WIDTH - PAD_X"
            :y1="tick.y"
            :y2="tick.y"
            vector-effect="non-scaling-stroke"
          />
          <line
            v-for="tick in xTicks.slice(1, 2)"
            :key="`x-${tick.t}`"
            :x1="tick.x"
            :x2="tick.x"
            :y1="PAD_Y"
            :y2="HEIGHT - PAD_Y"
            vector-effect="non-scaling-stroke"
          />
        </g>

        <template v-if="chart.coords.length">
          <path class="mv-chart-area" :d="chart.area" :style="{ fill: `url(#mhFill-${metric})` }" />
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
        <text
          v-else
          class="mv-chart-empty"
          :x="WIDTH / 2"
          :y="HEIGHT / 2"
          text-anchor="middle"
          dominant-baseline="middle"
        >
          {{ loading ? t('machine.vitals.collecting') : (error || '—') }}
        </text>
      </svg>

      <div class="mv-chart-ylabels" aria-hidden="true">
        <span v-for="(tick, i) in yTicks" :key="`label-${i}`">{{ tick.label }}</span>
      </div>

      <div class="mv-chart-xlabels" aria-hidden="true">
        <span v-for="tick in xTicks" :key="`x-label-${tick.t}`" :style="{ left: `${(tick.x / WIDTH) * 100}%` }">
          {{ tick.label }}
        </span>
      </div>

      <div v-if="hovered" class="mv-chart-tooltip" :style="{ left: `${(hovered.x / WIDTH) * 100}%` }">
        <strong class="mv-num">{{ hovered.valueLabel }}</strong>
        <span>{{ hovered.time }}</span>
      </div>
    </div>
  </section>
</template>
