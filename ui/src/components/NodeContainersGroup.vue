<script setup>
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, Server } from '@lucide/vue'
import MachineContainers from './MachineContainers.vue'
import LogsModal from './LogsModal.vue'
import StatsModal from './StatsModal.vue'
import InspectModal from './InspectModal.vue'
import { useMachineOps } from '../composables/useMachineOps.js'
import { isOnline } from '../composables/useDashboard.js'

const props = defineProps({
  machine: { type: Object, required: true },
  snapshot: { type: Object, required: true },
  now: { type: Number, default: () => Date.now() },
})

const { t } = useI18n()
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
} = useMachineOps(() => props.machine, { autoRefresh: false })

const containers = computed(() => props.snapshot.containers || [])
const online = computed(() => isOnline(props.machine))
const running = computed(
  () => containers.value.filter((c) => String(c.state || '').toLowerCase() === 'running').length,
)

function onKeydown(event) {
  if (event.key !== 'Escape') return
  closeTransientModals()
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <section class="allnodes-node">
    <header class="mv-sec-head allnodes-node-head">
      <div class="allnodes-node-id">
        <span class="tile allnodes-node-tile" aria-hidden="true"><Server :size="15" /></span>
        <div class="allnodes-node-copy">
          <div class="allnodes-node-title">
            <RouterLink :to="`/nodes/${machine.id}`" class="allnodes-node-name">
              {{ machine.name }}
            </RouterLink>
            <span :class="['status', { off: !online }]">
              <span :class="online ? 'dot-live' : 'dot-idle'" />
              {{ online ? t('nodePage.online') : t('nodePage.offline') }}
            </span>
          </div>
          <span class="allnodes-node-meta">
            {{ t('allContainers.containerCount', { count: containers.length }, containers.length) }}
            · {{ t('nodes.running', { n: running }) }}
          </span>
        </div>
      </div>
      <RouterLink :to="`/nodes/${machine.id}`" class="ghost small allnodes-open-node">
        {{ t('allContainers.openNode') }}
        <ArrowUpRight :size="12" />
      </RouterLink>
    </header>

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
  </section>
</template>
