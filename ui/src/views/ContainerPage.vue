<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { HardDrive, Server } from '@lucide/vue'
import {
  containerPorts as resolveContainerPorts,
  openablePortCount,
  publishedPortCount,
} from '../lib/stackPorts.js'
import { compactDuration } from '../lib/time.js'
import { runCommand, state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import ContainerHero from '../components/ContainerHero.vue'
import StackPortsSection from '../components/StackPortsSection.vue'
import ContainerShellCard from '../components/ContainerShellCard.vue'
import ContainerDiagnostics from '../components/ContainerDiagnostics.vue'

const STATS_POLL_MS = 5000

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const containerIdParam = computed(() => String(route.params.containerId || ''))
const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const container = computed(() => {
  const list = snapshot.value?.containers || []
  const param = containerIdParam.value
  return list.find((c) => c.id === param || c.id?.startsWith(param) || c.name === param) || null
})

const stackId = computed(() => {
  const raw = String(container.value?.stack || '')
  if (!raw) return ''
  for (const s of snapshot.value?.stacks || []) {
    if (s.id === raw || `yantr-${s.id}` === raw) return s.id
  }
  return ''
})

const isRunning = computed(() => String(container.value?.state || '').toLowerCase() === 'running')
const ports = computed(() => resolveContainerPorts(snapshot.value, container.value))
const openCount = computed(() => openablePortCount(ports.value))
const publishedCount = computed(() => publishedPortCount(ports.value))

const VALID_TABS = new Set(['stats', 'logs', 'details'])
const initialTab = String(route.query.tab || '')
const activeTab = ref(VALID_TABS.has(initialTab) ? initialTab : 'stats')
let statsTimer = null
let statsInFlight = false
let lastLoadedKey = ''

const liveStats = ref(null)
const liveStatsError = ref('')
const liveStatsLoading = ref(false)
const detailData = ref(null)
const detailError = ref('')
const detailLoading = ref(false)

const mounts = computed(() =>
  Array.isArray(detailData.value?.mounts) ? detailData.value.mounts : [],
)

const health = computed(() => detailData.value?.health || '')

const uptimeText = computed(() => {
  if (!isRunning.value) {
    const code = detailData.value?.exit_code
    if (code != null && detailData.value) {
      return t('containerPage.exitCode', { code })
    }
    return container.value?.state || '—'
  }
  const started = detailData.value?.started_at
  if (!started) return '—'
  const ts = Date.parse(started)
  if (!Number.isFinite(ts) || new Date(ts).getFullYear() < 1971) return '—'
  return compactDuration(Math.max(0, state.now - ts))
})

const restartCount = computed(() =>
  detailData.value?.restart_count != null ? detailData.value.restart_count : null,
)

const effectiveStats = computed(() => liveStats.value || container.value?.stats || null)

const {
  busy,
  error,
  notice,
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
  refresh,
  containerAction,
  openLogs,
} = useMachineOps(() => machine.value, { autoRefresh: false })

async function loadInspect({ silent = false } = {}) {
  const m = machine.value
  const c = container.value
  if (!m || !c) return
  if (!silent) {
    detailLoading.value = true
    detailError.value = ''
  }
  try {
    detailData.value = await runCommand(m, 'container.inspect', { id: c.id })
  } catch (err) {
    if (!silent) detailError.value = err?.message || String(err)
  } finally {
    if (!silent) detailLoading.value = false
  }
}

async function loadStats({ silent = false } = {}) {
  const m = machine.value
  const c = container.value
  if (!m || !c || !isRunning.value) return
  if (statsInFlight) return
  if (silent && typeof document !== 'undefined' && document.visibilityState !== 'visible') return
  statsInFlight = true
  if (!silent) {
    liveStatsLoading.value = !effectiveStats.value
    liveStatsError.value = ''
  }
  try {
    liveStats.value = await runCommand(m, 'container.stats', { id: c.id })
    liveStatsError.value = ''
  } catch (err) {
    if (!silent) liveStatsError.value = err?.message || String(err)
  } finally {
    statsInFlight = false
    if (!silent) liveStatsLoading.value = false
  }
}

function stopStatsPoll() {
  if (statsTimer) {
    clearInterval(statsTimer)
    statsTimer = null
  }
}

function syncStatsPoll() {
  stopStatsPoll()
  if (activeTab.value !== 'stats' || !isRunning.value || !machine.value || !container.value) return
  statsTimer = setInterval(() => loadStats({ silent: true }), STATS_POLL_MS)
}

function selectTab(tab) {
  activeTab.value = tab
  if (tab === 'logs' && container.value) {
    stopStatsPoll()
    openLogs(container.value)
  } else {
    closeLogs()
    if (tab === 'stats') {
      loadStats()
      syncStatsPoll()
    } else if (tab === 'details') {
      stopStatsPoll()
      if (!detailData.value) loadInspect()
    }
  }
}

function jumpToLogs() {
  selectTab('logs')
  document.getElementById('diagnostics')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

async function onAction(action) {
  const c = container.value
  if (!c) return
  const res = await containerAction(c, action)
  if (!res) return
  if (action === 'container.remove') {
    router.push(`/nodes/${encodeURIComponent(machine.value.id)}/containers`)
    return
  }
  await loadInspect({ silent: true })
  if (isRunning.value && activeTab.value === 'stats') {
    await loadStats()
  }
  syncStatsPoll()
}

async function onRefresh() {
  await refresh()
  await loadInspect({ silent: true })
  if (isRunning.value) await loadStats({ silent: true })
}

watch(
  [() => machine.value?.id, () => container.value?.id],
  ([mId, cId]) => {
    const key = `${mId || ''}:${cId || ''}`
    if (!mId || !cId || key === lastLoadedKey) return
    lastLoadedKey = key
    closeLogs()
    stopStatsPoll()
    liveStats.value = null
    liveStatsError.value = ''
    detailData.value = null
    detailError.value = ''
    loadInspect()
    if (isRunning.value && activeTab.value === 'stats') {
      loadStats()
      syncStatsPoll()
    } else if (activeTab.value === 'logs') {
      openLogs(container.value)
    }
  },
  { immediate: true },
)

watch(
  () => route.query.tab,
  (raw) => {
    const tab = String(raw || '')
    if (VALID_TABS.has(tab) && tab !== activeTab.value) selectTab(tab)
  },
)

watch(isRunning, (running) => {
  if (running && activeTab.value === 'stats') {
    loadStats({ silent: true })
  }
  syncStatsPoll()
})

onBeforeUnmount(() => {
  stopStatsPoll()
  closeLogs()
})
</script>

<template>
  <div v-if="machine && container" class="ct-page">
    <ContainerHero
      :machine-id="machine.id"
      :container="container"
      :stack-id="stackId"
      :running="isRunning"
      :health="health"
      :busy="busy"
      @action="onAction"
      @refresh="onRefresh"
      @jump-logs="jumpToLogs"
    />

    <p v-if="error" class="banner error-banner">{{ error }}</p>
    <p v-if="notice" class="banner notice-banner">{{ notice }}</p>

    <div class="ct-facts">
      <article class="ct-fact-card">
        <span class="mv-eyebrow">{{ t('containerPage.uptime') }}</span>
        <strong class="ct-fact-value mv-num">{{ uptimeText }}</strong>
        <span v-if="restartCount != null" class="muted tiny mv-num">
          {{ t('inspect.auto.81727bc2') }}: {{ restartCount }}
        </span>
      </article>
      <article class="ct-fact-card">
        <span class="mv-eyebrow">{{ t('ports.auto.c3d3f941') }}</span>
        <strong class="ct-fact-value mv-num">{{ openCount }} / {{ ports.length }}</strong>
        <span class="muted tiny">
          {{ t('containerPage.portsSummary', { open: openCount, published: publishedCount }) }}
        </span>
      </article>
      <article class="ct-fact-card">
        <span class="mv-eyebrow">{{ t('inspect.auto.9516ba19') }}</span>
        <strong class="ct-fact-value mv-num">{{ mounts.length }}</strong>
        <span class="muted tiny">{{ t('containerPage.mountsHint') }}</span>
      </article>
    </div>

    <StackPortsSection :ports="ports" />

    <ContainerShellCard :container="container" :running="isRunning" />

    <section v-if="mounts.length" class="ct-section" :aria-label="t('inspect.auto.9516ba19')">
      <div class="sec-head">
        <div class="sec-title">
          {{ t('inspect.auto.9516ba19') }}
          <span class="count">{{ mounts.length }}</span>
        </div>
        <RouterLink
          :to="`/nodes/${encodeURIComponent(machine.id)}/storage`"
          class="ghost small link-button"
        >
          <HardDrive :size="12" />
          {{ t('containerPage.openStorage') }}
        </RouterLink>
      </div>
      <div class="mv-stack-grid">
        <article
          v-for="(m, i) in mounts"
          :key="`${m.destination}-${i}`"
          class="mv-stack ct-mount-card"
          style="--app-hue: 262"
        >
          <header class="mv-stack-head">
            <div class="mv-stack-title">
              <strong class="ct-mount-name" :title="m.name || m.source || m.type">
                {{ m.name || m.source || m.type }}
              </strong>
              <span class="muted tiny mono ct-mount-dest" :title="m.destination">
                {{ m.destination }}
              </span>
            </div>
            <div class="ct-mount-tags">
              <span class="pill">{{ m.type }}</span>
              <span v-if="m.read_only" class="pill">ro</span>
            </div>
          </header>
        </article>
      </div>
    </section>

    <ContainerDiagnostics
      :active-tab="activeTab"
      :target="container.name"
      :running="isRunning"
      :stats-data="effectiveStats"
      :stats-error="liveStatsError"
      :stats-loading="liveStatsLoading"
      :logs-text="logsText"
      :logs-loading="logsLoading"
      :logs-refreshing="logsRefreshing"
      :logs-error="logsError"
      :logs-live="logsLive"
      :logs-timestamps="logsTimestamps"
      :inspect-data="detailData"
      :inspect-error="detailError"
      :inspect-loading="detailLoading"
      @select-tab="selectTab"
      @refresh-logs="refreshLogs"
      @toggle-live="toggleLogsLive"
      @toggle-timestamps="toggleLogsTimestamps"
    />
  </div>

  <div v-else class="placeholder">
    <div class="tile big"><Server :size="22" /></div>
    <h2>
      {{
        machine
          ? snapshot
            ? t('containerPage.notFound')
            : t('stackPage.waitingState')
          : state.machines.length
            ? t('stackPage.waitingState')
            : t('stackPage.nodeNotFound')
      }}
    </h2>
    <p class="muted">
      {{
        machine
          ? snapshot
            ? t('containerPage.removedOnNode')
            : t('stackPage.noSnapshot')
          : state.machines.length
            ? t('stackPage.lookingForNode')
            : t('stackPage.notInPanel')
      }}
    </p>
    <RouterLink
      :to="machine ? `/nodes/${encodeURIComponent(machine.id)}/containers` : '/nodes'"
      class="ghost small link-button"
    >
      {{ machine ? t('containerPage.backToContainers') : t('stackPage.backToNodes') }}
    </RouterLink>
  </div>
</template>
