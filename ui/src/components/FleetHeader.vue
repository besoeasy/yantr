<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Boxes, Cpu, MemoryStick, Plus, RefreshCw, Server } from '@lucide/vue'
import { formatKb, formatPercent } from '../lib/machineMetrics.js'
import { meterTone } from '../lib/fleet.js'

const props = defineProps({
  summary: { type: Object, required: true },
  refreshing: { type: Boolean, default: false },
})

const emit = defineEmits(['add', 'refresh'])
const { t } = useI18n()

const healthSegments = computed(() => {
  const total = props.summary.total || 0
  if (!total) return []
  return [
    { key: 'healthy', count: props.summary.healthy, pct: (props.summary.healthy / total) * 100 },
    { key: 'warn', count: props.summary.warn, pct: (props.summary.warn / total) * 100 },
    { key: 'critical', count: props.summary.critical, pct: (props.summary.critical / total) * 100 },
    { key: 'offline', count: props.summary.offline, pct: (props.summary.offline / total) * 100 },
  ].filter((seg) => seg.count > 0)
})

const workloadPct = computed(() => {
  if (!props.summary.containers) return 0
  return Math.min(100, (props.summary.running / props.summary.containers) * 100)
})

const cpuTone = computed(() => meterTone(props.summary.avgCpu, 80, 90))
const memTone = computed(() => meterTone(props.summary.memPercent, 75, 90))

const memFoot = computed(() => {
  if (!props.summary.totalMemKb) return t('nodes.noTelemetryYet')
  return `${formatKb(props.summary.usedMemKb, 1)} / ${formatKb(props.summary.totalMemKb, 0)}`
})

const cpuFoot = computed(() => {
  if (props.summary.totalCores > 0) {
    return t('nodes.coresTotal', { n: props.summary.totalCores })
  }
  return t('nodes.liveNote')
})
</script>

<template>
  <header class="fleet-header">
    <div class="fleet-header-row">
      <div class="fleet-title-group">
        <div class="fleet-eyebrow">
          <span :class="summary.online > 0 ? 'dot-live' : 'dot-idle'" aria-hidden="true" />
          <span>{{ t('nodes.fleetEyebrow') }}</span>
        </div>
        <h2>{{ t('nodes.yourNodes') }}</h2>
        <p class="page-sub">{{ t('nodes.subtitle') }}</p>
      </div>

      <div class="fleet-header-actions">
        <button
          type="button"
          class="ghost small fleet-refresh-btn"
          :disabled="refreshing"
          @click="emit('refresh')"
        >
          <RefreshCw :size="13" :class="{ spin: refreshing }" />
          {{ refreshing ? t('nodes.refreshing') : t('nodes.refresh') }}
        </button>
        <button type="button" class="primary small" @click="emit('add')">
          <Plus :size="13" />
          {{ t('nodes.addNode') }}
        </button>
      </div>
    </div>

    <div v-if="healthSegments.length" class="fleet-health-wrap">
      <div class="fleet-health-bar" role="img" :aria-label="t('nodes.healthDistribution')">
        <span
          v-for="seg in healthSegments"
          :key="seg.key"
          :class="['fleet-health-seg', seg.key]"
          :style="{ width: `${seg.pct}%` }"
        />
      </div>
      <div class="fleet-health-legend">
        <span v-for="seg in healthSegments" :key="seg.key" class="fleet-legend-item">
          <span :class="['fleet-legend-dot', seg.key]" aria-hidden="true" />
          <strong>{{ seg.count }}</strong>
          <span>{{ t(`nodes.health.${seg.key}`) }}</span>
        </span>
      </div>
    </div>

    <div class="fleet-kpi-grid">
      <div class="fleet-kpi">
        <div class="fleet-kpi-head">
          <span>{{ t('nodes.kpiAvailability') }}</span>
          <Server :size="13" />
        </div>
        <div class="fleet-kpi-value">
          <span>{{ summary.online }}</span>
          <small>/ {{ summary.total }}</small>
        </div>
        <div class="fleet-kpi-foot">
          <span v-if="summary.critical > 0" class="fleet-kpi-danger">
            {{ t('nodes.kpiCritical', { n: summary.critical }) }}
          </span>
          <span v-else-if="summary.attention > 0" class="fleet-kpi-warn">
            {{ t('nodes.kpiAttention', { n: summary.attention }) }}
          </span>
          <span v-else>{{ t('nodes.allHealthy') }}</span>
        </div>
      </div>

      <div class="fleet-kpi">
        <div class="fleet-kpi-head">
          <span>{{ t('nodes.kpiWorkloads') }}</span>
          <Boxes :size="13" />
        </div>
        <div class="fleet-kpi-value">
          <span>{{ summary.running }}</span>
          <small>/ {{ summary.containers }}</small>
        </div>
        <div class="fleet-kpi-bar" aria-hidden="true">
          <i :style="{ width: `${workloadPct}%` }" />
        </div>
        <div class="fleet-kpi-foot">
          <span>{{ t('nodes.kpiStacksCount', { n: summary.stacks }) }}</span>
        </div>
      </div>

      <div class="fleet-kpi">
        <div class="fleet-kpi-head">
          <span>{{ t('nodes.kpiAvgCpu') }}</span>
          <Cpu :size="13" />
        </div>
        <div class="fleet-kpi-value">
          <span>{{ summary.avgCpu != null ? formatPercent(summary.avgCpu, 0) : '—' }}</span>
        </div>
        <div class="fleet-kpi-bar" aria-hidden="true">
          <i :class="cpuTone" :style="{ width: `${summary.avgCpu ?? 0}%` }" />
        </div>
        <div class="fleet-kpi-foot">
          <span>{{ cpuFoot }}</span>
        </div>
      </div>

      <div class="fleet-kpi">
        <div class="fleet-kpi-head">
          <span>{{ t('nodes.kpiMemory') }}</span>
          <MemoryStick :size="13" />
        </div>
        <div class="fleet-kpi-value">
          <span>{{ summary.memPercent != null ? formatPercent(summary.memPercent, 0) : '—' }}</span>
        </div>
        <div class="fleet-kpi-bar" aria-hidden="true">
          <i :class="memTone" :style="{ width: `${summary.memPercent ?? 0}%` }" />
        </div>
        <div class="fleet-kpi-foot">
          <span class="mono">{{ memFoot }}</span>
        </div>
      </div>
    </div>
  </header>
</template>
