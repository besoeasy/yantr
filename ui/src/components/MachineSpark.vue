<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { areaPath, linePath, mapSeriesPoints } from '../lib/machineMetrics.js'
import { measure } from '../lib/diag.js'
const { t } = useI18n()

const props = defineProps({
  points: { type: Array, default: () => [] },
  min: { type: Number, default: undefined },
  max: { type: Number, default: undefined },
  height: { type: Number, default: 44 },
  ariaLabel: { type: String, default: '' },
})

const WIDTH = 220

const chart = computed(() =>
  measure('spark.chart', () => {
    const mapped = mapSeriesPoints(props.points, {
      width: WIDTH,
      height: props.height,
      padX: 1,
      padY: 4,
      min: props.min,
      max: props.max,
      maxPoints: 120,
    })
    return {
      ...mapped,
      line: linePath(mapped.coords),
      area: mapped.coords.length ? areaPath(mapped.coords, props.height - 3) : '',
    }
  }),
)

</script>

<template>
  <svg
    class="mv-spark"
    :viewBox="`0 0 ${WIDTH} ${height}`"
    preserveAspectRatio="none"
    role="img"
    :aria-label="ariaLabel"
  >
    <template v-if="chart.coords.length">
      <path class="mv-spark-area" :d="chart.area" />
      <path
        v-if="chart.coords.length > 1"
        class="mv-spark-line mv-draw"
        :d="chart.line"
        pathLength="1"
        vector-effect="non-scaling-stroke"
      />
      <circle
        v-else
        class="mv-spark-dot"
        :cx="chart.coords[0].x"
        :cy="chart.coords[0].y"
        r="2"
        vector-effect="non-scaling-stroke"
      />
    </template>
    <line
      v-else
      class="mv-spark-empty"
      x1="1"
      :y1="height - 10"
      :x2="WIDTH - 1"
      :y2="height - 10"
      vector-effect="non-scaling-stroke"
    />
  </svg>
</template>
