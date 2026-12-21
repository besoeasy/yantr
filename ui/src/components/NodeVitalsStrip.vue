<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, Cpu, HardDrive, MemoryStick, Network } from '@lucide/vue'
import {
  currentRates,
  diskPercent,
  formatBytes,
  formatKb,
  formatLoad,
  formatPercent,
  formatRate,
  memoryPercent,
  memoryUsedKb,
  seriesForMetric,
} from '../lib/machineMetrics.js'
import { meterTone } from '../lib/fleet.js'
import { nodeMetricPath } from '../lib/routes.js'
import MachineSpark from './MachineSpark.vue'

const props = defineProps({
  machineId: { type: String, required: true },
  snapshot: { type: Object, required: true },
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
  online: { type: Boolean, default: false },
})

const { t } = useI18n()

const host = computed(() => props.snapshot?.host || {})
const rates = computed(() => currentRates(props.samples))

const cpuPct = computed(() => Number(host.value.cpu_percent))
const cpuPoints = computed(() =>
  props.samples.length ? seriesForMetric(props.samples, 'cpu', { now: props.now }) : [],
)
const cpuTone = computed(() =>
  Number.isFinite(cpuPct.value) ? meterTone(cpuPct.value, 80, 90) : '',
)

const memPct = computed(() => memoryPercent(props.snapshot))
const memSegments = computed(() => {
  const total = Number(host.value.mem_total_kb) || 0
  if (total <= 0) return []
  const used = memoryUsedKb(props.snapshot)
  const cached = Math.max(0, Number(host.value.cached_kb) || 0)
  const usedPct = Math.min(100, (used / total) * 100)
  const cachedPct = Math.min(Math.max(0, 100 - usedPct), (cached / total) * 100)
  return [
    { key: 'used', pct: usedPct },
    { key: 'cached', pct: cachedPct },
  ].filter((seg) => seg.pct > 0)
})
const memTone = computed(() => meterTone(memPct.value, 75, 90))

const diskPct = computed(() => diskPercent(props.snapshot))
const diskTone = computed(() => meterTone(diskPct.value, 75, 90))

const netPoints = computed(() =>
  props.samples.length ? seriesForMetric(props.samples, 'network', { now: props.now }) : [],
)
const ifaceCount = computed(() => (host.value.net_interfaces || []).length)
</script>

<template>
  <section class="no-section" :aria-label="t('overview.primaryVitals')">
    <header class="no-section-head">
      <div class="no-section-title">
        <h3>{{ t('overview.primaryVitals') }}</h3>
      </div>
    </header>

    <div class="no-vitals-grid">
      <RouterLink
        :to="nodeMetricPath(machineId, 'cpu')"
        :class="['no-vital', cpuTone, { offline: !online }]"
      >
        <div class="no-vital-head">
          <span class="no-vital-label"><Cpu :size="12" />{{ t('machine.vitals.cpu') }}</span>
          <ArrowUpRight :size="13" class="no-vital-go" aria-hidden="true" />
        </div>
        <div class="no-vital-value-row">
          <strong class="no-vital-value">{{ formatPercent(host.cpu_percent, 0) }}</strong>
          <span class="no-vital-sub">load {{ formatLoad(host.load1) }}</span>
        </div>
        <div class="no-vital-spark">
          <MachineSpark
            :points="cpuPoints"
            :min="0"
            :max="100"
            :height="32"
            :aria-label="t('machine.vitals.cpu')"
          />
        </div>
        <div class="no-vital-foot">
          <span>{{ host.cpus ? `${host.cpus}c` : '—' }}</span>
          <span>{{ formatLoad(host.load5) }} / {{ formatLoad(host.load15) }}</span>
        </div>
      </RouterLink>

      <RouterLink
        :to="nodeMetricPath(machineId, 'memory')"
        :class="['no-vital', memTone, { offline: !online }]"
      >
        <div class="no-vital-head">
          <span class="no-vital-label"><MemoryStick :size="12" />{{ t('machine.vitals.memory') }}</span>
          <ArrowUpRight :size="13" class="no-vital-go" aria-hidden="true" />
        </div>
        <div class="no-vital-value-row">
          <strong class="no-vital-value">{{ formatPercent(memPct, 0) }}</strong>
          <span class="no-vital-sub">
            {{ formatKb(memoryUsedKb(snapshot), 1) }} / {{ formatKb(host.mem_total_kb, 0) }}
          </span>
        </div>
        <div :class="['no-vital-bar', memTone]" role="presentation">
          <i
            v-for="seg in memSegments"
            :key="seg.key"
            :class="`seg-${seg.key}`"
            :style="{ width: `${seg.pct}%` }"
          />
        </div>
        <div class="no-vital-foot">
          <span>{{ t('metrics.labels.available') }}: {{ formatKb(host.mem_available_kb, 1) }}</span>
          <span v-if="host.cached_kb">{{ t('metrics.labels.cached') }}: {{ formatKb(host.cached_kb, 1) }}</span>
        </div>
      </RouterLink>

      <RouterLink
        :to="nodeMetricPath(machineId, 'disk')"
        :class="['no-vital', diskTone, { offline: !online }]"
      >
        <div class="no-vital-head">
          <span class="no-vital-label"><HardDrive :size="12" />{{ t('machine.vitals.disk') }}</span>
          <ArrowUpRight :size="13" class="no-vital-go" aria-hidden="true" />
        </div>
        <div class="no-vital-value-row">
          <strong class="no-vital-value">{{ formatPercent(diskPct, 0) }}</strong>
          <span class="no-vital-sub">
            {{ formatBytes(host.disk_used_bytes, 1) }} / {{ formatBytes(host.disk_total_bytes, 0) }}
          </span>
        </div>
        <div :class="['no-vital-bar', diskTone]" role="presentation">
          <i class="seg-used" :style="{ width: `${diskPct}%` }" />
        </div>
        <div class="no-vital-foot">
          <span class="mono">{{ host.disk_mount || '/' }}</span>
          <span>R {{ formatRate(rates.diskReadBps) }} · W {{ formatRate(rates.diskWriteBps) }}</span>
        </div>
      </RouterLink>

      <RouterLink
        :to="nodeMetricPath(machineId, 'network')"
        :class="['no-vital', { offline: !online }]"
      >
        <div class="no-vital-head">
          <span class="no-vital-label"><Network :size="12" />{{ t('metrics.network.title') }}</span>
          <ArrowUpRight :size="13" class="no-vital-go" aria-hidden="true" />
        </div>
        <div class="no-vital-value-row">
          <strong class="no-vital-value">{{ formatRate(rates.netRxBps) }}</strong>
          <span class="no-vital-sub">↓ rx</span>
        </div>
        <div class="no-vital-spark">
          <MachineSpark
            :points="netPoints"
            :min="0"
            :height="32"
            :aria-label="t('metrics.network.title')"
          />
        </div>
        <div class="no-vital-foot">
          <span>↑ {{ formatRate(rates.netTxBps) }}</span>
          <span>{{ ifaceCount }} {{ t('metrics.labels.interfaces').toLowerCase() }}</span>
        </div>
      </RouterLink>
    </div>
  </section>
</template>
