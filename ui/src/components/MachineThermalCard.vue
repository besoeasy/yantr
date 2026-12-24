<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { Fan, Thermometer } from '@lucide/vue'
import {
  formatRpm,
  formatTemperature,
  HISTORY_WINDOW_MS,
  seriesForMetric,
  seriesSummary,
} from '../lib/machineMetrics.js'
import MachineSpark from './MachineSpark.vue'
import { measure } from '../lib/diag.js'
const { t } = useI18n()

const props = defineProps({
  snapshot: { type: Object, default: null },
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
})

const host = computed(() => props.snapshot?.host || {})
const sensors = computed(() => host.value.sensors || [])
const tempC = computed(() => (host.value.temp_c != null ? Number(host.value.temp_c) : null))
const fanRpm = computed(() => (host.value.fan_rpm != null ? Number(host.value.fan_rpm) : null))

const tempSeries = computed(() =>
  measure('thermal.tempSeries', () =>
    seriesForMetric(props.samples, 'temperature', { now: props.now, windowMs: HISTORY_WINDOW_MS }),
  ),
)
const fanSeries = computed(() =>
  measure('thermal.fanSeries', () =>
    seriesForMetric(props.samples, 'fan', { now: props.now, windowMs: HISTORY_WINDOW_MS }),
  ),
)
const tempSummary = computed(() => seriesSummary(tempSeries.value))
const fanSummary = computed(() => seriesSummary(fanSeries.value))

function sensorHot(sensor) {
  if (sensor.temp_c == null) return false
  const temp = Number(sensor.temp_c)
  const trip = sensor.trip_c != null ? Number(sensor.trip_c) : null
  return trip ? temp >= trip * 0.85 : temp >= 80
}

const isHot = computed(() => {
  if (tempC.value == null) return false
  const hottest = sensors.value.find((s) => s.temp_c != null && Number(s.temp_c) === tempC.value)
  if (hottest?.trip_c != null) return tempC.value >= Number(hottest.trip_c) * 0.85
  return tempC.value >= 85
})

const tempMax = computed(() => {
  const trip = sensors.value.map((s) => Number(s.trip_c)).filter((v) => Number.isFinite(v) && v > 0)
  const peak = tempSummary.value.peak ?? 0
  const ceiling = trip.length ? Math.max(...trip) : 100
  return Math.max(peak * 1.1, tempC.value ?? 0, ceiling, 50)
})

function sensorBar(sensor) {
  if (sensor.temp_c == null) return 0
  const ceiling = sensor.trip_c != null ? Number(sensor.trip_c) * 1.1 : 110
  return Math.min(100, Math.max(0, (Number(sensor.temp_c) / ceiling) * 100))
}

</script>

<template>
  <article class="mv-card mv-tel-card">
    <header class="mv-card-head mv-tel-head">
      <div>
        <h3 class="mv-eyebrow"><Thermometer :size="13" /> {{ t('machine.auto.5438c312') }}</h3>
        <p class="mv-card-sub">
          {{
            sensors.length
              ? t('machine.thermal.sensorCount', { count: sensors.length }, sensors.length)
              : t('machine.thermal.history')
          }}
        </p>
      </div>
      <span v-if="tempC != null" :class="['pill', isHot ? 'warn' : 'ok']">
        {{ isHot ? t('machine.thermal.hot') : t('machine.thermal.normal') }}
      </span>
    </header>

    <template v-if="tempC != null || sensors.length">
      <div class="mv-tel-figures">
        <div class="mv-tel-figure">
          <span class="mv-tel-label">{{ t('machine.auto.11edebb0') }}</span>
          <strong class="mv-tel-big mv-num" :class="{ 'is-hot': isHot }">
            {{ formatTemperature(tempC, 1) }}
          </strong>
        </div>
        <div class="mv-tel-figure">
          <span class="mv-tel-label"><Fan :size="12" /> {{ t('machine.auto.3a6ecf34') }}</span>
          <strong class="mv-tel-medium mv-num">
            {{ fanRpm != null ? formatRpm(fanRpm) : '—' }}
          </strong>
        </div>
      </div>

      <div class="mv-spark-pair">
        <div class="mv-spark-box">
          <div class="mv-spark-head">
            <span>{{ t('machine.auto.8d3c48d6') }}</span>
            <span class="mv-num">
              {{ formatTemperature(tempSummary.current ?? tempC, 1) }}
              <template v-if="tempSummary.peak != null"> {{ t('machine.auto.79f21f03') }} {{ formatTemperature(tempSummary.peak, 1) }}</template>
            </span>
          </div>
          <MachineSpark
            :points="tempSeries"
            :min="0"
            :max="tempMax"
            :height="42"
            :aria-label="t('machine.auto.a626815e')"
          />
        </div>
        <div class="mv-spark-box">
          <div class="mv-spark-head">
            <span>{{ t('machine.auto.6ba5652d') }}</span>
            <span class="mv-num">
              {{ fanRpm != null ? formatRpm(fanRpm) : '—' }}
              <template v-if="fanSummary.peak != null"> {{ t('machine.auto.79f21f03') }} {{ formatRpm(fanSummary.peak) }}</template>
            </span>
          </div>
          <MachineSpark
            :points="fanSeries"
            :min="0"
            :height="42"
            :aria-label="t('machine.auto.bdda04a2')"
          />
        </div>
      </div>

      <ul v-if="sensors.length" class="mv-sensor-list">
        <li
          v-for="sensor in sensors"
          :key="`${sensor.chip}-${sensor.label || ''}-${sensor.temp_c ?? 'f'}-${sensor.fan_rpm ?? 't'}`"
          class="mv-sensor-row"
        >
          <div class="mv-sensor-id">
            <strong>{{ sensor.label || sensor.chip }}</strong>
            <span v-if="sensor.label" class="mv-sensor-chip">{{ sensor.chip }}</span>
          </div>
          <div class="mv-sensor-val mv-num" :class="{ 'is-hot': sensorHot(sensor) }">
            <span v-if="sensor.temp_c != null">{{ formatTemperature(sensor.temp_c, 1) }}</span>
            <span v-if="sensor.fan_rpm != null" class="mv-sensor-fan">{{ formatRpm(sensor.fan_rpm) }}</span>
          </div>
          <div v-if="sensor.temp_c != null" class="mv-sensor-bar" aria-hidden="true">
            <span
              :class="{ hot: sensorHot(sensor) }"
              :style="{ '--w': `${sensorBar(sensor)}%` }"
            />
          </div>
          <span class="mv-sensor-trip mv-num">
            {{ sensor.trip_c != null ? t('machine.thermal.trip', { value: formatTemperature(sensor.trip_c, 0) }) : '' }}
          </span>
        </li>
      </ul>
    </template>

    <div v-else class="mv-tel-empty">
      <Thermometer :size="16" />
      <p>{{ t('machine.auto.b1ea049c') }}</p>
    </div>
  </article>
</template>
