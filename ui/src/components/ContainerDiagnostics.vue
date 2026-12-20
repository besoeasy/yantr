<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Activity, ArrowDown, ArrowUp, Cpu, Info, MemoryStick, Terminal } from '@lucide/vue'
import { formatBytes, formatPercent } from '../lib/machineMetrics.js'
import LogsPanel from './LogsPanel.vue'
import InspectPanel from './InspectPanel.vue'

const { t } = useI18n()

const props = defineProps({
  activeTab: { type: String, default: 'stats' },
  target: { type: String, default: '' },
  running: { type: Boolean, default: false },
  // Live stats
  statsData: { type: Object, default: null },
  statsError: { type: String, default: '' },
  statsLoading: { type: Boolean, default: false },
  // Logs
  logsText: { type: String, default: '' },
  logsLoading: { type: Boolean, default: false },
  logsRefreshing: { type: Boolean, default: false },
  logsError: { type: String, default: '' },
  logsLive: { type: Boolean, default: true },
  logsTimestamps: { type: Boolean, default: false },
  // Inspect
  inspectData: { type: Object, default: null },
  inspectError: { type: String, default: '' },
  inspectLoading: { type: Boolean, default: false },
})

const emit = defineEmits([
  'select-tab',
  'refresh-logs',
  'toggle-live',
  'toggle-timestamps',
])

const tabs = computed(() => [
  { id: 'stats', label: t('drawer.stats'), icon: Activity },
  { id: 'logs', label: t('drawer.logs'), icon: Terminal },
  { id: 'details', label: t('drawer.details'), icon: Info },
])

const cpuPct = computed(() => {
  const value = Number(props.statsData?.cpu_percent)
  if (!Number.isFinite(value)) return 0
  return Math.max(0, Math.min(100, value))
})

const memPct = computed(() => {
  const value = Number(props.statsData?.mem_percent)
  if (!Number.isFinite(value)) return 0
  return Math.max(0, Math.min(100, value))
})

const hasMemLimit = computed(() => Number(props.statsData?.mem_limit_bytes) > 0)
const hasNetIO = computed(
  () => props.statsData?.net_rx_bytes != null || props.statsData?.net_tx_bytes != null,
)
</script>

<template>
  <section id="diagnostics" class="ct-section" :aria-label="t('containerPage.diagnostics')">
    <div class="sec-head">
      <div class="sec-title">{{ t('containerPage.diagnostics') }}</div>
      <div class="mv-seg" role="tablist" :aria-label="t('containerPage.diagnostics')">
        <button
          v-for="item in tabs"
          :key="item.id"
          type="button"
          role="tab"
          :aria-selected="activeTab === item.id"
          :class="['ct-tab-btn', { active: activeTab === item.id }]"
          @click="emit('select-tab', item.id)"
        >
          <component :is="item.icon" :size="11" />
          {{ item.label }}
        </button>
      </div>
    </div>

    <div class="mv-card ct-diag-card">
      <template v-if="activeTab === 'stats'">
        <p v-if="!running" class="muted tiny">{{ t('containerPage.resourcesStopped') }}</p>
        <p v-else-if="statsLoading && !statsData" class="muted tiny">{{ t('stats.auto.33ce4174') }}</p>
        <p v-else-if="statsError && !statsData" class="banner error-banner">{{ statsError }}</p>
        <div v-else-if="statsData" class="ct-res-grid">
          <article class="ct-res-tile">
            <div class="ct-res-head">
              <Cpu :size="12" aria-hidden="true" />
              <span>CPU</span>
            </div>
            <strong class="ct-res-val mv-num">{{ formatPercent(statsData.cpu_percent, 1) }}</strong>
            <div class="mv-mini-bar ct-res-bar" aria-hidden="true">
              <i :style="{ '--w': `${cpuPct}%` }" />
            </div>
          </article>

          <article class="ct-res-tile">
            <div class="ct-res-head">
              <MemoryStick :size="12" aria-hidden="true" />
              <span>{{ t('stats.auto.89c8a285') }}</span>
            </div>
            <strong class="ct-res-val mv-num">{{ formatBytes(statsData.mem_usage_bytes) }}</strong>
            <div v-if="hasMemLimit" class="ct-res-sub mv-num">
              {{
                t('containerPage.memOfLimit', {
                  percent: formatPercent(statsData.mem_percent, 1),
                  limit: formatBytes(statsData.mem_limit_bytes),
                })
              }}
            </div>
            <div v-if="hasMemLimit" class="mv-mini-bar ct-res-bar" aria-hidden="true">
              <i :style="{ '--w': `${memPct}%` }" />
            </div>
          </article>

          <article class="ct-res-tile ct-res-wide">
            <div class="ct-res-wide-col">
              <div class="ct-res-head">
                <span>{{ t('containerPage.networkIO') }}</span>
              </div>
              <div v-if="hasNetIO" class="ct-net-row mv-num">
                <span class="ct-net-item">
                  <ArrowDown :size="12" aria-hidden="true" />
                  {{ formatBytes(statsData.net_rx_bytes || 0) }}
                </span>
                <span class="ct-net-sep" aria-hidden="true">|</span>
                <span class="ct-net-item">
                  <ArrowUp :size="12" aria-hidden="true" />
                  {{ formatBytes(statsData.net_tx_bytes || 0) }}
                </span>
              </div>
              <span v-else class="muted tiny">—</span>
            </div>
            <div v-if="statsData.pids != null" class="ct-res-wide-col ct-res-right">
              <div class="ct-res-head">
                <span>{{ t('stats.auto.dbb68adf') }}</span>
              </div>
              <strong class="ct-res-sub-val mv-num">{{ statsData.pids }}</strong>
            </div>
          </article>
        </div>
        <p v-else class="muted tiny">{{ t('stats.auto.33ce4174') }}</p>
      </template>

      <LogsPanel
        v-else-if="activeTab === 'logs'"
        :target="target"
        :title="target"
        :text="logsText"
        :loading="logsLoading"
        :refreshing="logsRefreshing"
        :live="logsLive"
        :error="logsError"
        :timestamps="logsTimestamps"
        @refresh="emit('refresh-logs')"
        @toggle-live="emit('toggle-live')"
        @toggle-timestamps="emit('toggle-timestamps')"
      />

      <InspectPanel
        v-else
        :data="inspectData"
        :error="inspectError"
        :loading="inspectLoading"
      />
    </div>
  </section>
</template>
