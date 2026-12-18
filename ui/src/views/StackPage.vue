<script setup>
import { useI18n } from 'vue-i18n'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  ExternalLink,
  FileCode2,
  Layers,
  Pencil,
  Play,
  RefreshCw,
  RotateCw,
  Server,
} from '@lucide/vue'
import { effectiveTunnelStatus, remainingLabel } from '../lib/access.js'
import { stackAppearance } from '../lib/stackAppearance.js'
import { templates } from '../lib/templates.js'
import { templateIcon } from '../lib/templateIcons.js'
import { timeAgo } from '../lib/time.js'
import { stackFilesPath, stackPath } from '../lib/stacks.js'
import {
  containersForStack,
  openablePortCount,
  publishedPortCount,
  resolveStackPorts,
} from '../lib/stackPorts.js'
import { state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import LiveStackOp from '../components/LiveStackOp.vue'
import ServiceDrawer from '../components/ServiceDrawer.vue'
import StackExpiryNotice from '../components/StackExpiryNotice.vue'
import StackPortsSection from '../components/StackPortsSection.vue'
import StackRenameModal from '../components/StackRenameModal.vue'
import StackServicesSection from '../components/StackServicesSection.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const stackId = computed(() => String(route.params.stackId || ''))
const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const stack = computed(
  () => snapshot.value?.stacks?.find((s) => s.id === stackId.value) || null,
)
const appearance = computed(() => stackAppearance(stack.value, templates.value))
const stackIcon = computed(() =>
  appearance.value.icon ? templateIcon(appearance.value.icon) : Layers,
)
const containers = computed(() => containersForStack(snapshot.value, stack.value))
const proxyStatus = computed(() => effectiveTunnelStatus(stack.value?.proxy, state.now))
const proxyRemaining = computed(() => remainingLabel(stack.value?.proxy, state.now))
const ports = computed(() => resolveStackPorts(snapshot.value, stack.value))
const openCount = computed(() => openablePortCount(ports.value))
const publishedCount = computed(() => publishedPortCount(ports.value))

const menuOpen = ref(false)
const drawerContainer = ref(null)
const drawerTab = ref('logs')
const showOp = ref(false)
const opSince = ref(0)
const opStackId = ref('')
const renameOpen = ref(false)

const primaryAction = computed(() => {
  const s = stack.value
  if (!s) return null
  if (s.status === 'stopped') return { cmd: 'stack.up', label: t('stackPage.start'), kind: 'start' }
  const link = ports.value.find((port) => port.openable && port.url)
  if (link) return { href: link.url, label: t('stackPage.open'), kind: 'open' }
  return { cmd: 'stack.restart', label: t('stackPage.restart'), kind: 'restart' }
})

const showRestart = computed(
  () => stack.value?.status !== 'stopped' && primaryAction.value?.kind === 'open',
)
const updatedAgo = computed(() =>
  stack.value?.updated_at ? timeAgo(stack.value.updated_at * 1000, state.now) : '',
)

const drawerTitle = computed(
  () => drawerContainer.value?.service || drawerContainer.value?.name || '',
)
const drawerSubtitle = computed(() => {
  const c = drawerContainer.value
  if (!c) return ''
  return [c.name, c.image].filter(Boolean).join(' · ')
})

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
  statsData,
  statsError,
  statsLoading,
  inspectData,
  inspectError,
  inspectLoading,
  resetTransient,
  closeTransientModals,
  act,
  refresh,
  containerAction,
  stackAction,
  openLogs,
  openStats,
  openInspect,
} = useMachineOps(() => machine.value, { autoRefresh: false })

function closeMenu() {
  menuOpen.value = false
}

function toggleMenu() {
  menuOpen.value = !menuOpen.value
}

function runStackMenu(action) {
  closeMenu()
  onStackAction(action)
}

function openService(c, tab = 'logs') {
  drawerContainer.value = c
  drawerTab.value = tab
  if (tab === 'stats') {
    closeLogs()
    openStats(c)
  } else if (tab === 'details') {
    closeLogs()
    openInspect(c)
  } else {
    openLogs(c)
  }
}

function selectDrawerTab(tab) {
  if (!drawerContainer.value || tab === drawerTab.value) return
  openService(drawerContainer.value, tab)
}

function closeDrawer() {
  closeTransientModals()
  drawerContainer.value = null
}

watch(containers, (list) => {
  const current = drawerContainer.value
  if (!current) return
  const fresh = list.find((c) => c.id === current.id)
  if (fresh) drawerContainer.value = fresh
  else closeDrawer()
})

watch(
  () => route.params.stackId,
  () => {
    resetTransient()
    showOp.value = false
    renameOpen.value = false
  },
)

watch(
  () => [stack.value?.id, route.query.deployed, route.query.files],
  ([id, deployed, files]) => {
    if (!id) return
    if (files) {
      notice.value = t('stackPage.redeployedWithFiles', { name: stack.value.metadata.name })
      router.replace({ path: route.path })
    } else if (deployed) {
      notice.value = t('stackPage.deployed', { name: stack.value.metadata.name })
      router.replace({ path: route.path })
    }
  },
  { immediate: true },
)

async function onStackAction(action) {
  if (!stack.value || !machine.value) return
  const machineId = machine.value.id
  opStackId.value = stack.value.id
  showOp.value = true
  opSince.value = Math.floor(Date.now() / 1000)
  const res = await stackAction(stack.value, action)
  if (res && action === 'stack.pull') {
    notice.value = t('stackPage.pulledNotice', { name: stack.value.metadata.name })
  }
  if (res && action === 'stack.redeploy') {
    notice.value = t('stackPage.pulledRedeployed', { name: stack.value.metadata.name })
  }
  if (res && action === 'stack.delete') {
    router.push(`/nodes/${machineId}/stacks`)
  }
}

async function duplicateStack() {
  if (!stack.value || !machine.value) return
  opStackId.value = ''
  showOp.value = true
  opSince.value = Math.floor(Date.now() / 1000)
  const res = await act('stack.duplicate', { id: stack.value.id })
  if (res?.id) router.push(stackPath(machine.value.id, res.id))
}

async function saveRename(name) {
  if (!stack.value) return
  const res = await act('stack.rename', { id: stack.value.id, name })
  if (res) {
    renameOpen.value = false
    notice.value = t('stackPage.renamed', { name })
  }
}

function onKeydown(event) {
  if (event.key !== 'Escape') return
  if (menuOpen.value) {
    closeMenu()
    return
  }
  if (drawerContainer.value) {
    closeDrawer()
    return
  }
  if (renameOpen.value) renameOpen.value = false
  else closeTransientModals()
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('click', closeMenu)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  document.removeEventListener('click', closeMenu)
})
</script>

<template>
  <div v-if="machine && stack" class="node-tab stack-page">
    <div class="machine-view stack-view">
      <header class="card stack-hero">
        <div class="stack-hero-main">
          <div class="tile big stack-app-tile" :style="{ '--app-hue': appearance.hue }">
            <component :is="stackIcon" :size="21" />
          </div>
          <div class="stack-hero-info">
            <div class="stack-title">
              <h2>{{ stack.metadata.name }}</h2>
              <button
                type="button"
                class="icon-btn"
                :title="t('stack.auto.7eb1d60e')"
                :aria-label="t('stack.auto.36368382')"
                :disabled="!!busy"
                @click="renameOpen = true"
              >
                <Pencil :size="11" />
              </button>
              <span :class="['pill', { ok: stack.status === 'running' }]">{{ stack.status }}</span>
              <span class="chip" :title="t('stack.auto.0a18ae1a')">yantr-{{ stack.id }}</span>
            </div>
            <p v-if="stack.metadata.description" class="stack-hero-desc">
              {{ stack.metadata.description }}
            </p>
            <a
              v-if="stack.metadata.website"
              class="stack-link"
              :href="stack.metadata.website"
              target="_blank"
              rel="noopener noreferrer"
            >
              {{ stack.metadata.website }}
              <ExternalLink :size="10" />
            </a>
            <details v-if="stack.metadata.notes?.length" class="stack-notes">
              <summary>{{ t('stack.auto.d1b1569e') }}{{ stack.metadata.notes.length }})</summary>
              <ul class="notes">
                <li v-for="(note, i) in stack.metadata.notes" :key="i">{{ note }}</li>
              </ul>
            </details>
          </div>
        </div>
        <div class="head-actions stack-hero-actions">
          <a
            v-if="primaryAction?.href"
            class="primary small"
            :href="primaryAction.href"
            target="_blank"
            rel="noopener noreferrer"
          >
            <ExternalLink :size="12" />
            {{ primaryAction.label }}
          </a>
          <button
            v-else-if="primaryAction?.cmd"
            class="primary small"
            :disabled="!!busy"
            @click="onStackAction(primaryAction.cmd)"
          >
            <Play v-if="primaryAction.kind === 'start'" :size="12" />
            <RotateCw v-else :size="12" />
            {{ primaryAction.label }}
          </button>
          <button
            v-if="showRestart"
            class="ghost small"
            :disabled="!!busy"
            @click="onStackAction('stack.restart')"
          >
            <RotateCw :size="12" />
            {{ t('stack.auto.b134bd55') }}
          </button>
          <RouterLink
            :to="stackFilesPath(machine.id, stack.id)"
            class="ghost small"
            :title="t('stack.auto.39877ee8')"
          >
            <FileCode2 :size="12" />
            {{ t('stack.auto.6ce6c512') }}
          </RouterLink>
          <button
            class="ghost small icon-only"
            :disabled="!!busy"
            :title="t('stack.auto.0a7bf430')"
            :aria-label="t('stack.auto.0a7bf430')"
            @click="refresh"
          >
            <RefreshCw :size="12" :class="{ spin: busy === 'refresh' }" />
          </button>
          <div class="stack-menu" @click.stop>
            <button
              type="button"
              class="ghost small icon-only"
              :aria-expanded="menuOpen"
              :aria-label="t('stack.auto.3c680c85')"
              @click="toggleMenu"
            >
              ⋯
            </button>
            <div v-if="menuOpen" class="stack-menu-pop">
              <button type="button" :disabled="!!busy" @click="runStackMenu('stack.pull')">{{ t('stack.auto.93922116') }}</button>
              <button type="button" :disabled="!!busy" @click="runStackMenu('stack.update')">{{ t('stack.auto.fb91e24f') }}</button>
              <button type="button" :disabled="!!busy" @click="runStackMenu('stack.redeploy')">{{ t('stack.auto.c4fcc850') }}</button>
              <button type="button" :disabled="!!busy" @click="runStackMenu('stack.down')">{{ t('stack.auto.bf93e5ce') }}</button>
              <button type="button" :disabled="!!busy" @click="closeMenu(); duplicateStack()">{{ t('stack.auto.972d5737') }}</button>
              <div class="stack-menu-sep" />
              <button
                type="button"
                class="danger"
                :disabled="!!busy"
                @click="runStackMenu('stack.delete')"
              >{{ t('stack.auto.f6fdbe48') }}</button>
            </div>
          </div>
        </div>
        <div class="stack-strip">
          <span><b>{{ stack.running }}/{{ stack.containers }}</b> {{ t('stack.auto.642b5cd9') }}</span>
          <span><b>{{ openCount }}</b> {{ t('stack.auto.5fc7e38b') }} {{ openCount === 1 ? 'link' : 'links' }}</span>
          <span><b>{{ publishedCount }}</b> {{ t('stack.auto.c2807535') }}</span>
          <span v-if="updatedAgo">{{ t('stack.auto.13a1891a') }} <b>{{ updatedAgo }}</b></span>
        </div>
      </header>

      <StackExpiryNotice :stack="stack" :now="state.now" />

      <p v-if="error" class="banner error-banner">{{ error }}</p>
      <p v-if="notice" class="banner notice-banner">{{ notice }}</p>
      <LiveStackOp
        v-if="showOp"
        :machine="machine"
        :stack-id="opStackId"
        :since="opSince"
        :waiting="t('op.sendingAction')"
        @hide="showOp = false"
      />
      <p v-if="stack.proxy && stack.proxy.public_url" class="banner notice-banner">
        {{ t('stack.auto.c568862b') }}
        <a :href="stack.proxy.public_url" target="_blank" rel="noopener noreferrer">
          {{ stack.proxy.public_url }}
        </a>
        <template v-if="proxyRemaining"> · {{ proxyRemaining }}</template>
        ·
        <RouterLink :to="`/nodes/${machine.id}/sharing`">{{ t('stack.auto.a86dd530') }}</RouterLink>
      </p>
      <p v-else-if="stack.proxy && proxyStatus === 'expired'" class="banner error-banner">
        {{ t('stack.auto.24564cf6') }}
        <RouterLink :to="`/nodes/${machine.id}/sharing`">{{ t('stack.auto.99d55ed2') }}</RouterLink>
      </p>

      <StackPortsSection :stack="stack" :ports="ports" />
      <StackServicesSection
        :containers="containers"
        :busy="busy"
        @open-service="openService"
        @container-action="containerAction"
      />
    </div>

    <ServiceDrawer
      :open="!!drawerContainer"
      :title="drawerTitle"
      :subtitle="drawerSubtitle"
      :status="drawerContainer?.state || ''"
      :tab="drawerTab"
      :logs-text="logsText"
      :logs-loading="logsLoading"
      :logs-refreshing="logsRefreshing"
      :logs-error="logsError"
      :logs-live="logsLive"
      :logs-timestamps="logsTimestamps"
      :stats-data="statsData"
      :stats-error="statsError"
      :stats-loading="statsLoading"
      :inspect-data="inspectData"
      :inspect-error="inspectError"
      :inspect-loading="inspectLoading"
      @close="closeDrawer"
      @select-tab="selectDrawerTab"
      @refresh="refreshLogs"
      @toggle-live="toggleLogsLive"
      @toggle-timestamps="toggleLogsTimestamps"
    />

    <StackRenameModal
      :open="renameOpen"
      :stack="stack"
      :busy="busy"
      @close="renameOpen = false"
      @save="saveRename"
    />
  </div>

  <div v-else class="placeholder">
    <div class="tile big"><Server :size="22" /></div>
    <h2>
      {{
        machine
          ? snapshot
            ? t('stackPage.notFound')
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
            ? t('stackPage.removedOnNode')
            : t('stackPage.noSnapshot')
          : state.machines.length
            ? t('stackPage.lookingForNode')
            : t('stackPage.notInPanel')
      }}
    </p>
    <RouterLink
      :to="machine ? `/nodes/${machine.id}/stacks` : '/nodes'"
      class="ghost small link-button"
    >
      {{ machine ? t('overview.stacks') : t('stackPage.backToNodes') }}
    </RouterLink>
  </div>
</template>
