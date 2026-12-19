<script setup>
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import MachineContainers from '../components/MachineContainers.vue'
import LogsModal from '../components/LogsModal.vue'
import StatsModal from '../components/StatsModal.vue'
import InspectModal from '../components/InspectModal.vue'
import { state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'

const route = useRoute()
const { t } = useI18n()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)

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

function onKeydown(event) {
  if (event.key !== 'Escape') return
  closeTransientModals()
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <div v-if="machine && snapshot" class="node-tab">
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
