<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, RefreshCw } from '@lucide/vue'
import { formatPercent } from '../lib/machineMetrics.js'

const props = defineProps({
  summary: { type: Object, required: true },
  refreshing: { type: Boolean, default: false },
  statusFilter: { type: String, default: 'all' },
})

const emit = defineEmits(['add', 'refresh', 'filter'])
const { t } = useI18n()

const FILTER_BY_HEALTH = { healthy: 'healthy', warn: 'attention', critical: 'attention', offline: 'offline' }

const healthSegments = computed(() => {
  const total = props.summary.total || 0
  if (!total) return []
  return [
    { key: 'healthy', count: props.summary.healthy },
    { key: 'warn', count: props.summary.warn },
    { key: 'critical', count: props.summary.critical },
    { key: 'offline', count: props.summary.offline },
  ]
    .filter((seg) => seg.count > 0)
    .map((seg) => ({
      ...seg,
      pct: (seg.count / total) * 100,
      filter: FILTER_BY_HEALTH[seg.key],
    }))
})

function isActive(seg) {
  return props.statusFilter === seg.filter
}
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
        <p class="fleet-inline-stats">
          <span>
            <strong>{{ summary.online }}/{{ summary.total }}</strong>
            {{ t('nodes.kpiAvailability') }}
          </span>
          <span aria-hidden="true">·</span>
          <span>
            <strong>{{ summary.running }}/{{ summary.containers }}</strong>
            {{ t('nodes.kpiWorkloads') }}
          </span>
          <template v-if="summary.avgCpu != null">
            <span aria-hidden="true">·</span>
            <span>
              {{ t('nodes.kpiAvgCpu') }}
              <strong>{{ formatPercent(summary.avgCpu, 0) }}</strong>
            </span>
          </template>
          <template v-if="summary.memPercent != null">
            <span aria-hidden="true">·</span>
            <span>
              {{ t('nodes.kpiMemory') }}
              <strong>{{ formatPercent(summary.memPercent, 0) }}</strong>
            </span>
          </template>
          <template v-if="summary.totalCores > 0">
            <span aria-hidden="true">·</span>
            <span>{{ t('nodes.coresTotal', { n: summary.totalCores }) }}</span>
          </template>
        </p>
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
      <div class="fleet-health-bar" aria-hidden="true">
        <span
          v-for="seg in healthSegments"
          :key="seg.key"
          :class="['fleet-health-seg', seg.key]"
          :style="{ width: `${seg.pct}%` }"
        />
      </div>
      <div class="fleet-health-legend" role="group" :aria-label="t('nodes.healthDistribution')">
        <button
          v-for="seg in healthSegments"
          :key="seg.key"
          type="button"
          class="fleet-legend-item"
          :aria-pressed="isActive(seg)"
          :title="t(`nodes.health.${seg.key}`)"
          @click="emit('filter', seg.filter)"
        >
          <span :class="['fleet-legend-dot', seg.key]" aria-hidden="true" />
          <strong>{{ seg.count }}</strong>
          <span>{{ t(`nodes.health.${seg.key}`) }}</span>
        </button>
      </div>
    </div>
  </header>
</template>
