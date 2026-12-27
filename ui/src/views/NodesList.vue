<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  AlertTriangle,
  ArrowUpDown,
  CheckCircle2,
  Clock,
  LayoutGrid,
  List,
  Plus,
  Search,
  Server,
  X,
} from '@lucide/vue'
import {
  isExpired,
  isOnline,
  OFFLINE_RETENTION_MS,
  pollStates,
  removeMachine,
  restoreMachine,
  state,
  summaryFor,
} from '../composables/useDashboard.js'
import { kvGet, kvSet } from '../lib/idb.js'
import { timeAgo } from '../lib/time.js'
import { relaySyncState } from '../lib/relaySync.js'
import { imageStatus } from '../lib/buildInfo.js'
import { nodePath } from '../lib/routes.js'
import {
  computeFleetSummary,
  filterFleetEntries,
  groupFleetEntries,
  FLEET_SORT_OPTIONS,
  FLEET_VIEW_MODES,
  nodeCapacityParts,
  nodeHealth,
  nodeHostLabel,
  nodeIpLabel,
  nodeMeters,
  nodeOsLabel,
  sortFleetEntries,
} from '../lib/fleet.js'
import FleetHeader from '../components/FleetHeader.vue'
import FleetNodeCard from '../components/FleetNodeCard.vue'
import FleetOfflineBar from '../components/FleetOfflineBar.vue'
import FleetNodeTable from '../components/FleetNodeTable.vue'
import CommunityRepoCard from '../components/CommunityRepoCard.vue'
import { measure } from '../lib/diag.js'

const VIEW_MODE_KEY = 'yantr-fleet-view'
const SORT_KEY = 'yantr-fleet-sort'

const { t } = useI18n()
const router = useRouter()
const filter = ref('')
const statusFilter = ref('all')
const showHidden = ref(false)
const sortBy = ref('lastSeen')
const viewMode = ref('cards')
const refreshing = ref(false)

const RETENTION_DAYS = Math.round(OFFLINE_RETENTION_MS / (24 * 60 * 60 * 1000))

function openInstallPage() {
  router.push({ name: 'node-add' })
}

function openNode(machine) {
  if (!machine?.id) return
  router.push(nodePath(machine.id))
}

async function handleRefresh() {
  if (refreshing.value) return
  refreshing.value = true
  try {
    await pollStates()
  } finally {
    refreshing.value = false
  }
}

function statFor(machine) {
  const snap = state.snapshots[machine.publicKey]
  if (snap) {
    const containers = snap.containers || []
    return {
      host: snap.host || null,
      stacks: (snap.stacks || []).length,
      containers: containers.length,
      running: containers.filter((c) => c.state === 'running').length,
    }
  }
  return summaryFor(machine)
}

function relayBadge(machine) {
  const snap = state.snapshots[machine.publicKey] || summaryFor(machine)
  if (!snap) return null
  const status = relaySyncState(snap, state.relayRev, state.relay)
  const active = String(snap.active_relay || '')
  const label = active.replace(/^https?:\/\//, '') || t('nodePage.relayUnknown')
  const statusLabel =
    status === 'synced'
      ? t('nodePage.relaySynced')
      : status === 'pending'
        ? t('nodePage.relayPending')
        : t('nodePage.relayUnknown')
  return {
    status,
    label,
    title: `${t('nodePage.relayActive')}: ${active || '—'} · ${statusLabel}`,
  }
}

function cpuSparkPoints(machine) {
  const hist = state.history[machine.publicKey]
  if (!Array.isArray(hist) || hist.length < 2) return []
  return hist
    .slice(-30)
    .map((sample) => ({ t: Number(sample?.t), value: Number(sample?.cpu) }))
    .filter((point) => Number.isFinite(point.t) && Number.isFinite(point.value))
}

const hiddenMachines = computed(() => state.machines.filter(isExpired))

const activeMachines = computed(() =>
  showHidden.value ? state.machines : state.machines.filter((m) => !isExpired(m)),
)

const fleetEntries = computed(() =>
  measure('fleet.entries', () =>
    activeMachines.value.map((machine) => {
    const snapshot = state.snapshots[machine.publicKey] || null
    const summary = summaryFor(machine)
    const online = isOnline(machine)
    const relay = relayBadge(machine)
    const version = snapshot?.version || summary?.version || ''
    const buildTime = snapshot?.build_time || summary?.buildTime
    const buildStatus = imageStatus({ version, buildTime, now: state.now })
    const updateLevel =
      buildStatus.level === 'stale' || buildStatus.level === 'outdated' ? buildStatus.level : ''
    const updateBadge = updateLevel
      ? {
          tone: updateLevel,
          title: t(
            updateLevel === 'stale' ? 'nodes.updateStaleBadgeTitle' : 'nodes.updateBadgeTitle',
            { days: Math.max(buildStatus.days, 1) },
          ),
        }
      : null
    const health = nodeHealth({
      online,
      snapshot,
      summary,
      relayStatus: relay?.status || 'unknown',
      updateLevel,
    })

    return {
      machine,
      snapshot,
      summary,
      online,
      stat: statFor(machine),
      hostLabel: nodeHostLabel(snapshot, summary),
      ip: nodeIpLabel(snapshot, summary),
      osLabel: nodeOsLabel(snapshot, summary),
      capacity: nodeCapacityParts(snapshot, summary),
      meters: nodeMeters(snapshot, summary),
      sparkPoints: cpuSparkPoints(machine),
      relay,
      updateBadge,
      health,
      lastSeenLabel: machine.lastSeen ? timeAgo(machine.lastSeen, state.now) : t('nodes.never'),
    }
    }),
  ),
)

const fleetSummary = computed(() => computeFleetSummary(fleetEntries.value))

const visibleEntries = computed(() => {
  const filtered = filterFleetEntries(fleetEntries.value, {
    query: filter.value,
    status: statusFilter.value,
  })
  return sortFleetEntries(filtered, sortBy.value)
})

const hasActiveFilter = computed(() => Boolean(filter.value.trim()) || statusFilter.value !== 'all')

const groupedEntries = computed(() => groupFleetEntries(visibleEntries.value))

function groupLabel(key) {
  if (key === 'attention') return t('nodes.filterAttention')
  if (key === 'healthy') return t('nodes.health.healthy')
  return t('nodes.health.offline')
}

function onFleetFilter(next) {
  statusFilter.value = statusFilter.value === next ? 'all' : next
}

function clearFilters() {
  filter.value = ''
  statusFilter.value = 'all'
}

const removed = ref(null)
let undoTimer = null

function clearUndo() {
  if (undoTimer) clearTimeout(undoTimer)
  undoTimer = null
  removed.value = null
}

function remove(machine) {
  removeMachine(machine.id)
  removed.value = { name: machine.name, publicKey: machine.publicKey }
  if (undoTimer) clearTimeout(undoTimer)
  undoTimer = setTimeout(clearUndo, 8000)
}

function undoRemove() {
  if (!removed.value) return
  restoreMachine(removed.value.publicKey)
  clearUndo()
}

watch(viewMode, (mode) => {
  if (FLEET_VIEW_MODES.includes(mode)) void kvSet(VIEW_MODE_KEY, mode)
})

watch(sortBy, (sort) => {
  if (FLEET_SORT_OPTIONS.includes(sort)) void kvSet(SORT_KEY, sort)
})

onMounted(async () => {
  const [savedView, savedSort] = await Promise.all([kvGet(VIEW_MODE_KEY), kvGet(SORT_KEY)])
  if (typeof savedView === 'string' && FLEET_VIEW_MODES.includes(savedView)) {
    viewMode.value = savedView
  }
  if (typeof savedSort === 'string' && FLEET_SORT_OPTIONS.includes(savedSort)) {
    sortBy.value = savedSort
  }
})

onBeforeUnmount(() => {
  if (undoTimer) clearTimeout(undoTimer)
})
</script>

<template>
  <div class="page fleet-page">
    <div v-if="!state.machines.length" class="fleet-empty">
      <div class="fleet-empty-icon"><Server :size="22" /></div>
      <h2>{{ t('nodes.emptyTitle') }}</h2>
      <p class="muted">{{ t('nodes.emptyCopy') }}</p>
      <button type="button" class="primary" @click="openInstallPage">
        <Plus :size="14" />
        {{ t('nodes.addNode') }}
      </button>
    </div>

    <template v-else>
      <FleetHeader
        :summary="fleetSummary"
        :refreshing="refreshing"
        :status-filter="statusFilter"
        @add="openInstallPage"
        @refresh="handleRefresh"
        @filter="onFleetFilter"
      />

      <div class="fleet-controls">
        <div class="mv-seg mv-seg-mini" role="tablist" :aria-label="t('nodes.yourNodes')">
          <button
            type="button"
            role="tab"
            :aria-selected="statusFilter === 'all'"
            :class="{ active: statusFilter === 'all' }"
            @click="statusFilter = 'all'"
          >
            {{ t('volumes.filterAll') }}
            <span class="mv-seg-count">{{ fleetSummary.total }}</span>
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="statusFilter === 'online'"
            :class="{ active: statusFilter === 'online' }"
            @click="statusFilter = 'online'"
          >
            {{ t('nodes.online') }}
            <span class="mv-seg-count">{{ fleetSummary.online }}</span>
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="statusFilter === 'offline'"
            :class="{ active: statusFilter === 'offline' }"
            @click="statusFilter = 'offline'"
          >
            {{ t('nodes.offline') }}
            <span class="mv-seg-count">{{ fleetSummary.offline }}</span>
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="statusFilter === 'attention'"
            :class="{ active: statusFilter === 'attention' }"
            @click="statusFilter = 'attention'"
          >
            <span v-if="fleetSummary.attention > 0" class="fleet-seg-dot" aria-hidden="true" />
            {{ t('nodes.filterAttention') }}
            <span class="mv-seg-count">{{ fleetSummary.attention }}</span>
          </button>
        </div>

        <div class="fleet-controls-right">
          <label class="fleet-search-box">
            <Search :size="12" />
            <input
              v-model="filter"
              :placeholder="t('nodes.filterPlaceholder')"
              :aria-label="t('nodes.filterAria')"
            />
            <button
              v-if="filter"
              type="button"
              class="fleet-search-clear"
              :aria-label="t('nodes.clearFilters')"
              @click="filter = ''"
            >
              <X :size="12" />
            </button>
          </label>

          <label class="fleet-sort" :title="t('nodes.sortLabel')">
            <ArrowUpDown :size="12" />
            <select v-model="sortBy" :aria-label="t('nodes.sortLabel')">
              <option v-for="opt in FLEET_SORT_OPTIONS" :key="opt" :value="opt">
                {{ t(`nodes.sort.${opt}`) }}
              </option>
            </select>
          </label>

          <div class="fleet-view-toggle" role="group" :aria-label="t('nodes.viewLabel')">
            <button
              type="button"
              :class="{ active: viewMode === 'cards' }"
              :aria-pressed="viewMode === 'cards'"
              :title="t('nodes.viewCards')"
              :aria-label="t('nodes.viewCards')"
              @click="viewMode = 'cards'"
            >
              <LayoutGrid :size="13" />
            </button>
            <button
              type="button"
              :class="{ active: viewMode === 'table' }"
              :aria-pressed="viewMode === 'table'"
              :title="t('nodes.viewTable')"
              :aria-label="t('nodes.viewTable')"
              @click="viewMode = 'table'"
            >
              <List :size="13" />
            </button>
          </div>
        </div>
      </div>

      <div v-if="hiddenMachines.length" class="fleet-hidden-bar">
        <span>
          {{
            hiddenMachines.length === 1
              ? t('nodes.hiddenOne', { n: hiddenMachines.length, days: RETENTION_DAYS })
              : t('nodes.hiddenMany', { n: hiddenMachines.length, days: RETENTION_DAYS })
          }}
        </span>
        <button
          type="button"
          class="ghost small"
          :aria-expanded="showHidden"
          @click="showHidden = !showHidden"
        >
          {{ showHidden ? t('nodes.hideAgain') : t('nodes.show') }}
        </button>
      </div>

      <template v-if="visibleEntries.length">
        <template v-if="viewMode === 'cards'">
          <section v-for="group in groupedEntries" :key="group.key" class="fleet-group">
            <h3 :class="['fleet-group-head', group.key]">
              <AlertTriangle v-if="group.key === 'attention'" :size="12" aria-hidden="true" />
              <CheckCircle2 v-else-if="group.key === 'healthy'" :size="12" aria-hidden="true" />
              <Clock v-else :size="12" aria-hidden="true" />
              <span>{{ groupLabel(group.key) }}</span>
              <span class="mv-seg-count">{{ group.entries.length }}</span>
            </h3>
            <div v-if="group.key === 'offline'" class="fleet-offline-list">
              <FleetOfflineBar
                v-for="entry in group.entries"
                :key="entry.machine.id"
                :entry="entry"
                @open="openNode"
                @remove="remove"
              />
            </div>
            <div v-else class="fleet-grid">
              <FleetNodeCard
                v-for="entry in group.entries"
                :key="entry.machine.id"
                :entry="entry"
                @open="openNode"
                @remove="remove"
              />
            </div>
          </section>
        </template>
        <FleetNodeTable
          v-else
          :entries="visibleEntries"
          @open="openNode"
          @remove="remove"
        />
      </template>

      <div v-else-if="activeMachines.length" class="fleet-empty">
        <p class="muted">
          {{
            filter.trim()
              ? t('nodes.emptyFilter', { filter: filter.trim() })
              : t('nodes.emptyStatusFilter')
          }}
        </p>
        <button v-if="hasActiveFilter" type="button" class="ghost small" @click="clearFilters">
          {{ t('nodes.clearFilters') }}
        </button>
      </div>

      <div v-else class="fleet-empty">
        <h2>{{ t('nodes.noActive') }}</h2>
        <p class="muted">{{ t('nodes.allOffline', { days: RETENTION_DAYS }) }}</p>
        <button type="button" class="ghost small" @click="showHidden = true">
          {{ t('nodes.showHidden') }}
        </button>
      </div>
    </template>

    <div class="fleet-community">
      <CommunityRepoCard />
    </div>

    <div v-if="removed" class="toast" role="status" aria-live="polite">
      <span>
        <i18n-t keypath="nodes.removedToast">
          <template #name><strong>{{ removed.name }}</strong></template>
        </i18n-t>
      </span>
      <button type="button" class="ghost small" @click="undoRemove">{{ t('nodes.undo') }}</button>
    </div>
  </div>
</template>
