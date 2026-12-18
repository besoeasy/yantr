<script setup>
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Box, Cpu, MemoryStick, PauseCircle } from '@lucide/vue'
import MachineContainers from '../components/MachineContainers.vue'
import LogsModal from '../components/LogsModal.vue'
import StatsModal from '../components/StatsModal.vue'
import InspectModal from '../components/InspectModal.vue'
import { state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import { formatBytes } from '../lib/machineMetrics.js'

const route = useRoute()
const { t } = useI18n()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const containers = computed(() => snapshot.value?.containers || [])

const {
  busy,
  error,
  notice,
  logsOpen,
  logsTitle,
  logsText,
  logsLoading,
  logsRefreshing,
  logsError,
  logsLive,
  logsTimestamps,
  closeLogs,
  refreshLogs,
  toggleLogsLive,
  toggleLogsTimestamps,
  statsOpen,
  statsTitle,
  statsData,
  statsError,
  statsLoading,
  inspectOpen,
  inspectTitle,
  inspectData,
  inspectError,
  inspectLoading,
  containerAction,
  openLogs,
  openStats,
  openInspect,
  closeTransientModals,
} = useMachineOps(() => machine.value, { autoRefresh: false })

const stats = computed(() => {
  let running = 0
  let totalCpu = 0
  let totalMem = 0
  for (const c of containers.value) {
    if (String(c.state || '').toLowerCase() === 'running') {
      running++
      totalCpu += Number(c?.stats?.cpu_percent) || 0
      totalMem += Number(c?.stats?.mem_usage_bytes) || 0
    }
  }
  const total = containers.value.length
  const stopped = Math.max(0, total - running)
  return {
    total,
    running,
    stopped,
    runningRatio: total ? Math.round((running / total) * 100) : 0,
    stoppedRatio: total ? Math.round((stopped / total) * 100) : 0,
    totalCpu,
    totalMem,
  }
})

const cpuTone = computed(() => {
  if (stats.value.totalCpu >= 90) return 'danger'
  if (stats.value.totalCpu >= 75) return 'warn'
  return ''
})

function onKeydown(event) {
  if (event.key !== 'Escape') return
  closeTransientModals()
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <div v-if="machine && snapshot" class="node-tab">
    <section v-if="stats.total" class="fleet-strip" :aria-label="t('nodePage.tabContainers')">
      <article class="fleet-kpi">
        <div class="fleet-kpi-head">
          <span class="fleet-kpi-label"><Box :size="12" /> {{ t('machine.status.running') }}</span>
          <span class="fleet-kpi-chip">{{ stats.runningRatio }}%</span>
        </div>
        <div class="fleet-kpi-value">
          <strong>{{ stats.running }}</strong>
          <span class="muted">/ {{ stats.total }}</span>
        </div>
        <div class="fleet-kpi-bar" role="presentation">
          <i class="is-ok" :style="{ width: `${stats.runningRatio}%` }" />
        </div>
      </article>

      <article :class="['fleet-kpi', { warn: stats.stopped > 0 }]">
        <div class="fleet-kpi-head">
          <span class="fleet-kpi-label"><PauseCircle :size="12" /> {{ t('machine.status.stopped') }}</span>
          <span class="fleet-kpi-chip">{{ stats.stoppedRatio }}%</span>
        </div>
        <div class="fleet-kpi-value">
          <strong>{{ stats.stopped }}</strong>
          <span class="muted">/ {{ stats.total }}</span>
        </div>
        <div class="fleet-kpi-bar" role="presentation">
          <i :style="{ width: `${stats.stoppedRatio}%` }" />
        </div>
      </article>

      <article :class="['fleet-kpi', cpuTone]">
        <div class="fleet-kpi-head">
          <span class="fleet-kpi-label"><Cpu :size="12" /> {{ t('machine.vitals.cpu') }}</span>
        </div>
        <div class="fleet-kpi-value">
          <strong>{{ stats.totalCpu.toFixed(1) }}%</strong>
          <span class="muted">{{ t('machine.status.running') }}</span>
        </div>
        <div class="fleet-kpi-bar" role="presentation">
          <i :style="{ width: `${Math.min(100, Math.round(stats.totalCpu))}%` }" />
        </div>
      </article>

      <article class="fleet-kpi">
        <div class="fleet-kpi-head">
          <span class="fleet-kpi-label"><MemoryStick :size="12" /> {{ t('machine.vitals.memory') }}</span>
        </div>
        <div class="fleet-kpi-value">
          <strong>{{ formatBytes(stats.totalMem) }}</strong>
        </div>
        <div class="fleet-kpi-sub muted">
          {{ t('nodes.running', { n: stats.running }) }}
        </div>
      </article>
    </section>

    <p v-if="error" class="banner error-banner">{{ error }}</p>
    <p v-if="notice" class="banner notice-banner">{{ notice }}</p>

    <MachineContainers
      :snapshot="snapshot"
      :machine-id="machine.id"
      :busy="busy"
      @container-action="containerAction"
      @logs="openLogs"
      @stats="openStats"
      @inspect="openInspect"
    />

    <LogsModal
      :open="logsOpen"
      :title="logsTitle"
      :text="logsText"
      :loading="logsLoading"
      :refreshing="logsRefreshing"
      :error="logsError"
      :live="logsLive"
      :timestamps="logsTimestamps"
      @close="closeLogs"
      @refresh="refreshLogs"
      @toggle-live="toggleLogsLive"
      @toggle-timestamps="toggleLogsTimestamps"
    />
    <StatsModal
      :open="statsOpen"
      :title="statsTitle"
      :data="statsData"
      :error="statsError"
      :loading="statsLoading"
      @close="statsOpen = false"
    />
    <InspectModal
      :open="inspectOpen"
      :title="inspectTitle"
      :data="inspectData"
      :error="inspectError"
      :loading="inspectLoading"
      @close="inspectOpen = false"
    />
  </div>

  <p v-else class="empty-inline">{{ t('containers.noLiveState') }}</p>
</template>
