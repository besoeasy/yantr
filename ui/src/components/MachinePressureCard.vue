<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { Cpu, Gauge, HardDrive, MemoryStick } from '@lucide/vue'
import {
  HISTORY_WINDOW_MS,
  pressureSeverity,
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

const pressure = computed(() => props.snapshot?.host?.pressure || null)
const ready = computed(() => !!pressure.value?.ready)

const rows = computed(() => {
  const p = pressure.value
  if (!p) return []
  return [
    { key: 'cpu', label: 'CPU', icon: Cpu, entry: p.cpu || {} },
    { key: 'mem', label: t('machine.vitals.memory'), icon: MemoryStick, entry: p.mem || {} },
    { key: 'io', label: 'I/O', icon: HardDrive, entry: p.io || {} },
  ]
})

const history = computed(() =>
  measure('pressure.series', () =>
    seriesForMetric(props.samples, 'pressure', { now: props.now, windowMs: HISTORY_WINDOW_MS }),
  ),
)
const summary = computed(() => seriesSummary(history.value))

const state = computed(() => {
  if (!ready.value) return { key: 'none', label: t('machine.pressure.unavailable'), tone: 'muted' }
  const severity = pressureSeverity(rows.value.map((row) => row.entry))
  if (severity.key === 'full') {
    return { key: 'full', label: t('machine.pressure.fullStalls'), tone: severity.tone }
  }
  if (severity.key === 'some') {
    return { key: 'some', label: t('machine.pressure.someStalls'), tone: 'warn' }
  }
  return { key: 'ok', label: t('machine.pressure.noStalls'), tone: 'ok' }
})

function widthPct(value) {
  const v = Number(value)
  if (!Number.isFinite(v) || v <= 0) return 0
  return Math.min(100, Math.max(v, 0.8))
}

function formatStallTime(totalUs) {
  const sec = Number(totalUs || 0) / 1_000_000
  if (sec < 1) return `${Math.round(Number(totalUs || 0) / 1000)} ms`
  if (sec < 60) return `${sec.toFixed(1)} s`
  if (sec < 3600) return `${(sec / 60).toFixed(1)} m`
  return `${(sec / 3600).toFixed(1)} h`
}

</script>

<template>
  <article class="mv-card mv-tel-card">
    <header class="mv-card-head mv-tel-head">
      <div>
        <h3 class="mv-eyebrow"><Gauge :size="13" /> {{ t('machine.auto.d1222178') }}</h3>
        <p class="mv-card-sub">{{ t('machine.auto.a3dbe031') }}</p>
      </div>
      <span :class="['pill', state.tone]">{{ state.label }}</span>
    </header>

    <template v-if="ready">
      <div class="mv-psi-grid">
        <div v-for="row in rows" :key="row.key" class="mv-psi-row">
          <div class="mv-psi-top">
            <span class="mv-psi-label">
              <component :is="row.icon" :size="12" />
              {{ row.label }}
            </span>
            <strong v-if="row.entry.ready" class="mv-num">
              {{ Number(row.entry.some_avg10 || 0).toFixed(2) }}%
            </strong>
            <span v-else class="mv-psi-missing">{{ t('machine.auto.2c9c1f79') }}</span>
          </div>
          <template v-if="row.entry.ready">
          <div class="mv-psi-bars">
            <div class="mv-psi-bar-line">
              <span class="mv-psi-tag">{{ t('machine.auto.eb875812') }}</span>
              <div class="mv-meter" aria-hidden="true">
                <span class="psi-some" :style="{ '--w': `${widthPct(row.entry.some_avg10)}%` }" />
              </div>
              <span class="mv-psi-pct mv-num">{{ Number(row.entry.some_avg10 || 0).toFixed(2) }}</span>
            </div>
            <div class="mv-psi-bar-line">
              <span class="mv-psi-tag">{{ t('machine.auto.52e6d8ab') }}</span>
              <div class="mv-meter" aria-hidden="true">
                <span class="psi-full" :style="{ '--w': `${widthPct(row.entry.full_avg10)}%` }" />
              </div>
              <span class="mv-psi-pct mv-num">{{ Number(row.entry.full_avg10 || 0).toFixed(2) }}</span>
            </div>
          </div>
          <div class="mv-psi-meta mv-num">
            <span>60s {{ Number(row.entry.some_avg60 || 0).toFixed(2) }}%</span>
            <span>300s {{ Number(row.entry.some_avg300 || 0).toFixed(2) }}%</span>
            <span>{{ t('machine.auto.5a537e20') }} {{ formatStallTime(row.entry.some_total) }}</span>
          </div>
          </template>
          <p v-else class="mv-psi-missing-note">
            /proc/pressure/{{ row.key === 'mem' ? 'memory' : row.key }} {{ t('machine.auto.2027c93d') }} </p>
        </div>
      </div>

      <div class="mv-spark-box">
        <div class="mv-spark-head">
          <span>{{ t('machine.auto.e3143665') }}</span>
          <span class="mv-num"> {{ t('machine.auto.6a28d069') }} {{ summary.peak != null ? `${summary.peak.toFixed(2)}%` : '—' }}
          </span>
        </div>
        <MachineSpark
          :points="history"
          :min="0"
          :max="Math.max(summary.peak ?? 0, 1)"
          :height="42"
          :aria-label="t('machine.auto.c4529854')"
        />
      </div>
    </template>

    <div v-else class="mv-tel-empty">
      <Gauge :size="16" />
      <p>{{ t('machine.auto.0f182755') }}</p>
    </div>
  </article>
</template>
