<script setup>
import { useI18n } from 'vue-i18n'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  Check,
  ChevronRight,
  Copy,
  ExternalLink,
  FileCode2,
  Globe,
  Layers,
  Network,
  Pencil,
  Play,
  RefreshCw,
  RotateCw,
  Server,
  Terminal,
  X,
} from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { effectiveTunnelStatus, remainingLabel } from '../lib/access.js'
import { formatBytes } from '../lib/machineMetrics.js'
import { stackAppearance } from '../lib/stackAppearance.js'
import { templates } from '../lib/templates.js'
import { templateIcon } from '../lib/templateIcons.js'
import { timeAgo } from '../lib/time.js'
import { findMachineForStack, stackPath } from '../lib/stacks.js'
import {
  containersForStack,
  openablePortCount,
  publishedPortCount,
  resolveStackPorts,
} from '../lib/stackPorts.js'
import { state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import LiveStackOp from '../components/LiveStackOp.vue'
import PageBack from '../components/PageBack.vue'
import ServiceDrawer from '../components/ServiceDrawer.vue'
import StackExpiryNotice from '../components/StackExpiryNotice.vue'
const { t } = useI18n()

const route = useRoute()
const router = useRouter()

const stackId = computed(() => String(route.params.stackId || ''))

const machine = computed(() =>
  findMachineForStack(state.machines, state.snapshots, stackId.value, state.selectedId),
)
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

const copiedPort = ref('')
let copyTimer = null

// Hero actions follow the stack state and what the user most likely wants
// next: open the app, start it, or restart it. Everything else lives in the
// overflow menu.
const menuOpen = ref(false)
const rowMenu = ref('')
const showAllPorts = ref(false)

function closeMenus() {
  menuOpen.value = false
  rowMenu.value = ''
}

function toggleMenu() {
  rowMenu.value = ''
  menuOpen.value = !menuOpen.value
}

function toggleRowMenu(id) {
  menuOpen.value = false
  rowMenu.value = rowMenu.value === id ? '' : id
}

function runStackMenu(action) {
  closeMenus()
  onStackAction(action)
}

function runRowMenu(container, action) {
  closeMenus()
  containerAction(container, action)
}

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

const openPorts = computed(() => ports.value.filter((port) => port.openable))
const otherPorts = computed(() => ports.value.filter((port) => !port.openable))
const visiblePorts = computed(() =>
  showAllPorts.value || !openPorts.value.length
    ? [...openPorts.value, ...otherPorts.value]
    : openPorts.value,
)

function serviceCpu(c) {
  return Number(c?.stats?.cpu_percent || 0)
}

function serviceMem(c) {
  return Number(c?.stats?.mem_usage_bytes || 0)
}

function serviceMemPct(c) {
  return Number(c?.stats?.mem_percent || 0)
}

const totalCpu = computed(() =>
  containers.value.reduce((sum, c) => sum + serviceCpu(c), 0).toFixed(1),
)
const totalMem = computed(() => containers.value.reduce((sum, c) => sum + serviceMem(c), 0))

// The three panels share the modals' data, so one entry point opens each.
const drawerContainer = ref(null)
const drawerTab = ref('logs')

const drawerTitle = computed(
  () => drawerContainer.value?.service || drawerContainer.value?.name || '',
)
const drawerSubtitle = computed(() => {
  const c = drawerContainer.value
  if (!c) return ''
  return [c.name, c.image].filter(Boolean).join(' · ')
})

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

// State refreshes replace the container objects; keep the drawer on the fresh
// one and close it when the container disappears.
watch(containers, (list) => {
  const current = drawerContainer.value
  if (!current) return
  const fresh = list.find((c) => c.id === current.id)
  if (fresh) drawerContainer.value = fresh
  else closeDrawer()
})

// Stack actions run on the node and publish their compose output there; the
// card below follows it so up/down/restart show what is happening instead of
// a bare spinner.
const showOp = ref(false)
const opSince = ref(0)
const opStackId = ref('')
const renameOpen = ref(false)
const renameDraft = ref('')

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
} = useMachineOps(() => machine.value)

watch(
  machine,
  (m) => {
    if (m) state.selectedId = m.id
  },
  { immediate: true },
)

watch(
  [machine, stack],
  ([m, s]) => {
    if (s) document.title = `${s.metadata.name} · yantr`
    else if (m) document.title = `${m.name} · yantr`
  },
  { immediate: true },
)

watch(
  () => route.params.stackId,
  () => {
    resetTransient()
    copiedPort.value = ''
    showOp.value = false
    renameOpen.value = false
  },
)

watch(
  () => [stack.value?.id, route.query.deployed, route.query.files],
  ([stackId, deployed, files]) => {
    if (!stackId) return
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

function isWeb(port) {
  const protocol = String(port.protocol || '').toUpperCase()
  return protocol === 'HTTP' || protocol === 'HTTPS'
}

function portPill(port) {
  if (port.openable) return { label: t('stackPage.open'), ok: true }
  if (port.source === 'container') return { label: t('stackPage.extra'), ok: false }
  if (!port.mapped) return { label: t('stackPage.notPublished'), ok: false }
  if (!port.running) return { label: t('stackPage.stopped'), ok: false }
  if (!port.show) return { label: t('stackPage.hidden'), ok: false }
  if (!isWeb(port)) return { label: t('stackPage.exposed'), ok: false }
  return { label: t('stackPage.mapped'), ok: false }
}

function portNote(port) {
  if (port.source === 'container') return t('stackPage.noteExtra')
  if (!port.mapped) {
    if (stack.value?.status === 'stopped') return t('stackPage.noteStoppedStack')
    return t('stackPage.noteNotPublishing')
  }
  if (!port.running) return t('stackPage.noteContainerStopped')
  if (!port.show) return t('stackPage.noteHidden')
  if (!isWeb(port)) return t('stackPage.notePublishedAt', { address: port.address })
  if (!port.openable) return t('stackPage.noteNotOpenable')
  return t('stackPage.noteRunning', { name: port.containerName || port.service })
}

function formatContainerPort(pm) {
  if (pm?.host_port) return `:${pm.host_port} → ${pm.container_port}`
  return `:${pm.container_port}`
}

async function copyPort(port) {
  const value = port.url || port.address
  if (!value) return
  if (await copyText(value)) {
    copiedPort.value = port.key
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      if (copiedPort.value === port.key) copiedPort.value = ''
    }, 1500)
  }
}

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
    router.push(`/nodes/${machineId}`)
  }
}

async function duplicateStack() {
  if (!stack.value || !machine.value) return
  opStackId.value = ''
  showOp.value = true
  opSince.value = Math.floor(Date.now() / 1000)
  const res = await act('stack.duplicate', { id: stack.value.id })
  if (res?.id) router.push(stackPath(res.id))
}

function openRename() {
  if (!stack.value) return
  renameDraft.value = stack.value.metadata.name || ''
  renameOpen.value = true
}

function closeRename() {
  renameOpen.value = false
}

async function saveRename() {
  if (!stack.value) return
  const name = renameDraft.value.trim()
  if (!name) return
  const res = await act('stack.rename', { id: stack.value.id, name })
  if (res) {
    renameOpen.value = false
    notice.value = t('stackPage.renamed', { name })
  }
}

function onKeydown(event) {
  if (event.key !== 'Escape') return
  if (menuOpen.value || rowMenu.value) {
    closeMenus()
    return
  }
  if (drawerContainer.value) {
    closeDrawer()
    return
  }
  if (renameOpen.value) closeRename()
  else closeTransientModals()
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('click', closeMenus)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  document.removeEventListener('click', closeMenus)
  clearTimeout(copyTimer)
})

</script>

<template>
  <div v-if="machine && stack" class="page machine-page stack-page">
    <PageBack :to="`/nodes/${machine.id}`" :label="t('app.backToNode')" />
    <div class="crumb">
      <RouterLink to="/nodes">{{ t('stack.auto.9e325452') }}</RouterLink>
      <ChevronRight :size="11" />
      <RouterLink :to="`/nodes/${machine.id}`">{{ machine.name }}</RouterLink>
      <ChevronRight :size="11" />
      <b>{{ stack.metadata.name }}</b>
    </div>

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
                @click="openRename"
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
            <RotateCw :size="12" /> {{ t('stack.auto.b134bd55') }} </button>
          <RouterLink
            :to="`/stacks/${stack.id}/files`"
            class="ghost small"
            :title="t('stack.auto.39877ee8')"
          >
            <FileCode2 :size="12" /> {{ t('stack.auto.6ce6c512') }} </RouterLink>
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
              <button type="button" :disabled="!!busy" @click="runStackMenu('stack.pull')"> {{ t('stack.auto.93922116') }} </button>
              <button type="button" :disabled="!!busy" @click="runStackMenu('stack.update')"> {{ t('stack.auto.fb91e24f') }} </button>
              <button type="button" :disabled="!!busy" @click="runStackMenu('stack.redeploy')"> {{ t('stack.auto.c4fcc850') }} </button>
              <button type="button" :disabled="!!busy" @click="runStackMenu('stack.down')"> {{ t('stack.auto.bf93e5ce') }} </button>
              <button type="button" :disabled="!!busy" @click="closeMenus(); duplicateStack()"> {{ t('stack.auto.972d5737') }} </button>
              <div class="stack-menu-sep" />
              <button
                type="button"
                class="danger"
                :disabled="!!busy"
                @click="runStackMenu('stack.delete')"
              > {{ t('stack.auto.f6fdbe48') }} </button>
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
      <p v-if="stack.proxy && stack.proxy.public_url" class="banner notice-banner"> {{ t('stack.auto.c568862b') }} <a :href="stack.proxy.public_url" target="_blank" rel="noopener noreferrer">
          {{ stack.proxy.public_url }}
        </a>
        <template v-if="proxyRemaining"> · {{ proxyRemaining }}</template>
        ·
        <RouterLink :to="`/nodes/${machine.id}/sharing`">{{ t('stack.auto.a86dd530') }}</RouterLink>
      </p>
      <p v-else-if="stack.proxy && proxyStatus === 'expired'" class="banner error-banner"> {{ t('stack.auto.24564cf6') }} <RouterLink :to="`/nodes/${machine.id}/sharing`">{{ t('stack.auto.99d55ed2') }}</RouterLink>
      </p>

      <div class="sec-head">
        <div class="sec-title"> {{ t('stack.auto.2f81a22d') }} <span class="count">{{ ports.length }}</span>
        </div>
        <span class="muted tiny">{{ t('stack.auto.e77dc2e8') }}</span>
      </div>
      <p v-if="!ports.length" class="empty-inline"> {{ t('stack.auto.39617179') }} </p>
      <template v-else>
        <div class="port-list">
          <article
            v-for="port in visiblePorts"
            :key="port.key"
            :class="['port-row', { openable: port.openable }]"
          >
          <div class="tile">
            <Globe v-if="isWeb(port)" :size="15" />
            <Network v-else :size="15" />
          </div>
          <div class="port-info">
            <div class="stack-title">
              <strong>{{ port.label }}</strong>
              <span class="pill">{{ port.protocol }}</span>
              <span :class="['pill', { ok: portPill(port).ok }]">{{ portPill(port).label }}</span>
            </div>
            <div class="port-map">
              <template v-if="port.mapped">
                <code>:{{ port.hostPort }} → {{ port.containerPort }}</code>
                <span class="muted tiny">{{ t('stack.auto.50d93b5f') }}</span>
              </template>
              <template v-else>
                <code>:{{ port.containerPort }}</code>
                <span class="muted tiny">{{ t('stack.auto.d3a34380') }}</span>
              </template>
              <span v-if="port.service" class="chip">{{ port.service }}</span>
            </div>
            <a
              v-if="port.openable && port.url"
              class="port-url"
              :href="port.url"
              target="_blank"
              rel="noopener noreferrer"
            >
              {{ port.url }}
              <ExternalLink :size="10" />
            </a>
            <p class="muted tiny">{{ portNote(port) }}</p>
          </div>
          <div class="port-actions">
            <a
              v-if="port.openable && port.url"
              class="primary small port-open"
              :href="port.url"
              target="_blank"
              rel="noopener noreferrer"
            >
              <ExternalLink :size="12" /> {{ t('stack.auto.cf9b7706') }} </a>
            <button
              v-if="port.url || port.address"
              type="button"
              class="icon-btn"
              :title="t('stackPage.copyTitle', { value: port.url || port.address })"
              :aria-label="t('stack.auto.4eaae53e')"
              @click="copyPort(port)"
            >
              <Check v-if="copiedPort === port.key" :size="12" />
              <Copy v-else :size="12" />
            </button>
          </div>
        </article>
        </div>
        <button
          v-if="openPorts.length && otherPorts.length"
          type="button"
          class="more-toggle"
          @click="showAllPorts = !showAllPorts"
        >
          {{ showAllPorts ? t('stackPage.onlyOpenable') : t('stackPage.morePorts', { count: otherPorts.length }, otherPorts.length) }}
        </button>
      </template>

      <div class="sec-head">
        <div class="sec-title"> {{ t('stack.auto.5cbd5840') }} <span class="count">{{ containers.length }}</span>
        </div>
        <span v-if="containers.length" class="muted tiny stack-live-total"> {{ t('stack.auto.ca49ca4b') }} {{ totalCpu }}{{ t('stack.auto.95096460') }} {{ formatBytes(totalMem) }}
        </span>
      </div>
      <p v-if="!containers.length" class="empty-inline">{{ t('stack.auto.4f4115a6') }}</p>
      <div v-else class="container-table">
        <div
          v-for="c in containers"
          :key="c.id"
          class="service-row"
          @click="openService(c)"
        >
          <span :class="['c-dot', { off: c.state !== 'running' }]" />
          <div class="service-id">
            <div class="service-title">
              <strong>{{ c.service || c.name }}</strong>
              <span :class="['pill', { ok: c.state === 'running' }]">{{ c.state }}</span>
            </div>
            <span class="service-container" :title="c.name">{{ c.name }} · {{ c.image }}</span>
          </div>
          <div class="service-metrics">
            <span class="service-metric"> {{ t('stack.auto.ca49ca4b') }} <b>{{ serviceCpu(c).toFixed(1) }}%</b>
              <span class="mini-bar"><i :style="{ width: `${Math.min(100, serviceCpu(c))}%` }" /></span>
            </span>
            <span class="service-metric"> {{ t('stack.auto.eccc4fdd') }} <b>{{ formatBytes(serviceMem(c)) }}</b>
              <span class="mini-bar"><i :style="{ width: `${Math.min(100, serviceMemPct(c))}%` }" /></span>
            </span>
          </div>
          <div class="service-ports">
            <span
              v-for="pm in c.ports || []"
              :key="`${pm.protocol}/${pm.host_port}/${pm.container_port}`"
              class="chip"
            >
              {{ formatContainerPort(pm) }}
            </span>
          </div>
          <div class="c-actions" @click.stop>
            <button
              class="icon-btn"
              :title="t('stack.auto.126dd3b7')"
              :aria-label="t('stack.auto.573d337f')"
              @click="openService(c, 'logs')"
            >
              <Terminal :size="12" />
            </button>
            <button
              class="icon-btn"
              :title="t('stack.auto.b134bd55')"
              :aria-label="t('stack.auto.ecb7d6ff')"
              :disabled="!!busy"
              @click="containerAction(c, 'container.restart')"
            >
              <RotateCw :size="12" />
            </button>
            <div class="stack-menu" @click.stop>
              <button
                type="button"
                class="icon-btn"
                :aria-expanded="rowMenu === c.id"
                :aria-label="t('stack.auto.8fd32282')"
                @click="toggleRowMenu(c.id)"
              >
                ⋯
              </button>
              <div v-if="rowMenu === c.id" class="stack-menu-pop row-menu-pop">
                <button
                  v-if="c.state !== 'running'"
                  type="button"
                  :disabled="!!busy"
                  @click="runRowMenu(c, 'container.start')"
                > {{ t('stack.auto.952f3754') }} </button>
                <button
                  v-else
                  type="button"
                  :disabled="!!busy"
                  @click="runRowMenu(c, 'container.stop')"
                > {{ t('stack.auto.9e253470') }} </button>
                <button
                  v-if="c.state === 'running'"
                  type="button"
                  @click="closeMenus(); openService(c, 'stats')"
                > {{ t('stack.auto.be763e9a') }} </button>
                <button type="button" @click="closeMenus(); openService(c, 'details')"> {{ t('stack.auto.dc3decbb') }} </button>
                <div class="stack-menu-sep" />
                <button
                  type="button"
                  class="danger"
                  :disabled="!!busy"
                  @click="runRowMenu(c, 'container.remove')"
                > {{ t('stack.auto.e963907d') }} </button>
              </div>
            </div>
          </div>
        </div>
      </div>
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

    <div v-if="renameOpen" class="modal-backdrop" @click.self="closeRename">
      <div class="modal rename-modal">
        <div class="modal-head">
          <div class="modal-title">
            <div class="tile"><Pencil :size="15" /></div>
            <div>
              <h2>{{ t('stack.auto.6100011c') }}</h2>
              <p class="muted tiny"> {{ t('stack.auto.52252667') }} <code class="inline-code">{{ stack.id }}</code> {{ t('stack.auto.39e3bf13') }} </p>
            </div>
          </div>
          <button type="button" class="icon-btn" :aria-label="t('stack.auto.bbfa773e')" @click="closeRename">
            <X :size="14" />
          </button>
        </div>
        <form class="rename-form" @submit.prevent="saveRename">
          <label class="field"> {{ t('stack.auto.c7874aaa') }} <input
              v-model="renameDraft"
              maxlength="120"
              :placeholder="t('stack.auto.96113019')"
              autocomplete="off"
            />
          </label>
          <div class="form-actions">
            <button type="button" class="ghost small" @click="closeRename">{{ t('stack.auto.77dfd213') }}</button>
            <button
              type="submit"
              class="primary small"
              :disabled="!renameDraft.trim() || busy === 'stack.rename'"
            >
              {{ busy === 'stack.rename' ? t('stackPage.saving') : t('stackPage.saveName') }}
            </button>
          </div>
        </form>
      </div>
    </div>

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
      :to="machine ? `/nodes/${machine.id}` : '/nodes'"
      class="ghost small link-button"
    >
      {{ machine ? t('stackPage.backToNode') : t('stackPage.backToNodes') }}
    </RouterLink>
  </div>
</template>
