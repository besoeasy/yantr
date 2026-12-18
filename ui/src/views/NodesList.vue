<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, Plus, RadioTower, RefreshCw, Search, Server, Trash2 } from '@lucide/vue'
import {
  fingerprint,
  isExpired,
  isOnline,
  OFFLINE_RETENTION_MS,
  removeMachine,
  restoreMachine,
  state,
  summaryFor,
} from '../composables/useDashboard.js'
import { timeAgo } from '../lib/time.js'
import { diskPercent, formatPercent, memoryPercent } from '../lib/machineMetrics.js'
import { relaySyncState } from '../lib/relaySync.js'
import { imageStatus } from '../lib/buildInfo.js'
import FleetSummaryStrip from '../components/FleetSummaryStrip.vue'
import MachineSpark from '../components/MachineSpark.vue'
import CommunityRepoCard from '../components/CommunityRepoCard.vue'

const { t } = useI18n()
const router = useRouter()
const filter = ref('')
const statusFilter = ref('all')
const showHidden = ref(false)

function openInstallPage() {
  router.push({ name: 'node-add' })
}

const RETENTION_DAYS = Math.round(OFFLINE_RETENTION_MS / (24 * 60 * 60 * 1000))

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
  const snap = state.snapshots[machine.publicKey]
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

function lastSeen(machine) {
  return machine.lastSeen ? timeAgo(machine.lastSeen, state.now) : t('nodes.never')
}

const updateBadges = computed(() => {
  const badges = {}
  for (const machine of state.machines) {
    const snap = state.snapshots[machine.publicKey]
    const buildTime = snap?.build_time || summaryFor(machine)?.buildTime
    const status = imageStatus(buildTime, state.now)
    if (status.level !== 'stale' && status.level !== 'outdated') continue
    badges[machine.id] = {
      tone: status.level,
      label: t(status.level === 'stale' ? 'nodes.updateStaleBadge' : 'nodes.updateBadge'),
      title: t(
        status.level === 'stale' ? 'nodes.updateStaleBadgeTitle' : 'nodes.updateBadgeTitle',
        { days: Math.max(status.days, 1) },
      ),
    }
  }
  return badges
})

function metaLine(machine) {
  const stat = statFor(machine)
  if (!stat?.host) {
    return machine.lastSeen ? t('nodes.waitingCheckin') : t('nodes.notConnected')
  }
  const host = stat.host
  const parts = []
  if (host.os) parts.push(host.os)
  if (host.arch) parts.push(host.arch)
  if (host.podman_ok && host.podman_version) {
    parts.push(t('nodes.podmanVersion', { version: host.podman_version }))
  }
  return parts.join(' · ') || host.hostname || t('nodes.unknownHost')
}

function runningCount(machine) {
  return statFor(machine)?.running || 0
}

function clampPercent(value) {
  if (value == null || !Number.isFinite(Number(value))) return null
  return Math.max(0, Math.min(100, Number(value)))
}

function hostMeters(machine) {
  const snap = state.snapshots[machine.publicKey]
  const host = snap?.host
  if (!host) return []
  return [
    { key: 'cpu', label: t('machine.vitals.cpu'), value: clampPercent(host.cpu_percent) },
    {
      key: 'memory',
      label: t('machine.vitals.memory'),
      value: Number(host.mem_total_kb) > 0 ? clampPercent(memoryPercent(snap)) : null,
    },
    {
      key: 'disk',
      label: t('machine.vitals.disk'),
      value: Number(host.disk_total_bytes) > 0 ? clampPercent(diskPercent(snap)) : null,
    },
  ].filter((meter) => meter.value != null)
}

function cpuSparkPoints(machine) {
  const hist = state.history[machine.publicKey]
  if (!Array.isArray(hist) || hist.length < 2) return []
  return hist
    .slice(-30)
    .map((sample) => Number(sample?.cpu))
    .filter((v) => Number.isFinite(v))
}

function meterTone(value) {
  if (value >= 90) return 'danger'
  if (value >= 75) return 'warn'
  return ''
}

const hiddenMachines = computed(() => state.machines.filter(isExpired))

const activeMachines = computed(() => {
  const list = showHidden.value ? state.machines : state.machines.filter((m) => !isExpired(m))
  return [...list].sort(
    (a, b) => (b.lastSeen || 0) - (a.lastSeen || 0) || (b.addedAt || 0) - (a.addedAt || 0),
  )
})

const onlineCount = computed(() => activeMachines.value.filter(isOnline).length)
const offlineCount = computed(() => Math.max(0, activeMachines.value.length - onlineCount.value))

const fleetStats = computed(() => {
  let stacks = 0
  let containers = 0
  let running = 0
  const cpuValues = []
  for (const m of activeMachines.value) {
    const stat = statFor(m)
    stacks += Number(stat?.stacks) || 0
    containers += Number(stat?.containers) || 0
    running += Number(stat?.running) || 0
    if (isOnline(m)) {
      const cpu = clampPercent(state.snapshots[m.publicKey]?.host?.cpu_percent)
      if (cpu != null) cpuValues.push(cpu)
    }
  }
  const avgCpu = cpuValues.length
    ? cpuValues.reduce((sum, v) => sum + v, 0) / cpuValues.length
    : null
  return { stacks, containers, running, avgCpu }
})

const filteredMachines = computed(() => {
  const q = filter.value.trim().toLowerCase()
  return activeMachines.value.filter((m) => {
    if (statusFilter.value === 'online' && !isOnline(m)) return false
    if (statusFilter.value === 'offline' && isOnline(m)) return false
    if (!q) return true
    const stat = statFor(m)
    return (
      m.name?.toLowerCase().includes(q) ||
      m.publicKey?.toLowerCase().includes(q) ||
      stat?.host?.hostname?.toLowerCase().includes(q) ||
      stat?.host?.os?.toLowerCase().includes(q)
    )
  })
})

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

onBeforeUnmount(() => {
  if (undoTimer) clearTimeout(undoTimer)
})
</script>

<template>
  <div class="page fleet-page">
    <div v-if="!state.machines.length" class="card empty-card">
      <div class="tile big"><Server :size="22" /></div>
      <h2>{{ t('nodes.emptyTitle') }}</h2>
      <p class="muted">{{ t('nodes.emptyCopy') }}</p>
      <button class="primary" @click="openInstallPage">
        <Plus :size="14" />
        {{ t('nodes.addNode') }}
      </button>
    </div>

    <template v-else>
      <header class="page-head fleet-head">
        <div>
          <h2>{{ t('nodes.yourNodes') }}</h2>
          <p class="page-sub">
            {{ onlineCount }} / {{ activeMachines.length }} {{ t('nodes.online').toLowerCase() }}
            <template v-if="fleetStats.containers">
              · {{ fleetStats.running }}/{{ fleetStats.containers }} {{ t('nodes.containers').toLowerCase() }}
            </template>
          </p>
        </div>
        <button type="button" class="primary small" @click="openInstallPage">
          <Plus :size="13" />
          {{ t('nodes.addNode') }}
        </button>
      </header>

      <FleetSummaryStrip
        :total-nodes="activeMachines.length"
        :online-nodes="onlineCount"
        :total-stacks="fleetStats.stacks"
        :total-containers="fleetStats.containers"
        :running-containers="fleetStats.running"
        :avg-cpu="fleetStats.avgCpu"
        :relay-connected="state.relayConnected"
        :relay-error="state.relayError"
        :relay-latency-ms="state.relayLatencyMs"
      />

      <div class="fleet-toolbar">
        <div class="mv-seg mv-seg-mini" role="tablist" :aria-label="t('nodes.yourNodes')">
          <button
            type="button"
            role="tab"
            :aria-selected="statusFilter === 'all'"
            :class="{ active: statusFilter === 'all' }"
            @click="statusFilter = 'all'"
          >
            {{ t('volumes.filterAll') }} <span class="mv-seg-count">{{ activeMachines.length }}</span>
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="statusFilter === 'online'"
            :class="{ active: statusFilter === 'online' }"
            @click="statusFilter = 'online'"
          >
            {{ t('nodes.online') }} <span class="mv-seg-count">{{ onlineCount }}</span>
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="statusFilter === 'offline'"
            :class="{ active: statusFilter === 'offline' }"
            @click="statusFilter = 'offline'"
          >
            {{ t('nodes.offline') }} <span class="mv-seg-count">{{ offlineCount }}</span>
          </button>
        </div>

        <label class="search fleet-search">
          <Search :size="11" />
          <input
            v-model="filter"
            :placeholder="t('nodes.filterPlaceholder')"
            :aria-label="t('nodes.filterAria')"
          />
        </label>
      </div>

      <p v-if="hiddenMachines.length" class="muted hidden-note">
        {{
          hiddenMachines.length === 1
            ? t('nodes.hiddenOne', { n: hiddenMachines.length, days: RETENTION_DAYS })
            : t('nodes.hiddenMany', { n: hiddenMachines.length, days: RETENTION_DAYS })
        }}
        <button
          type="button"
          class="ghost small"
          :aria-expanded="showHidden"
          @click="showHidden = !showHidden"
        >
          {{ showHidden ? t('nodes.hideAgain') : t('nodes.show') }}
        </button>
      </p>

      <div v-if="filteredMachines.length" class="grid machines">
        <RouterLink
          v-for="machine in filteredMachines"
          :key="machine.id"
          :to="`/nodes/${machine.id}`"
          :class="['node-card', { offline: !isOnline(machine) }]"
        >
          <div class="node-top">
            <div class="tile"><Server :size="17" /></div>
            <div class="node-top-right">
              <span :class="['status', { off: !isOnline(machine) }]">
                <span :class="isOnline(machine) ? 'dot-live' : 'dot-idle'" />
                {{ isOnline(machine) ? t('nodes.online') : t('nodes.offline') }}
              </span>
              <button
                type="button"
                class="icon-btn danger"
                :title="t('nodes.removeTitle', { name: machine.name })"
                :aria-label="t('nodes.removeAria', { name: machine.name })"
                @click.prevent.stop="remove(machine)"
              >
                <Trash2 :size="12" />
              </button>
            </div>
          </div>

          <div class="node-title-block">
            <div class="node-name-row">
              <h3>{{ machine.name }}</h3>
              <ArrowUpRight :size="14" class="node-open-arrow" aria-hidden="true" />
            </div>
            <div class="fp-row">
              <span class="fp" :title="machine.publicKey">{{ fingerprint(machine.publicKey) }}</span>
              <span
                v-if="relayBadge(machine)"
                :class="['node-relay-badge', relayBadge(machine).status]"
                :title="relayBadge(machine).title"
              >
                <RadioTower :size="10" />
                {{ relayBadge(machine).label }}
              </span>
              <span
                v-if="updateBadges[machine.id]"
                :class="['node-update-badge', updateBadges[machine.id].tone]"
                :title="updateBadges[machine.id].title"
              >
                <RefreshCw :size="10" />
                {{ updateBadges[machine.id].label }}
              </span>
            </div>
          </div>

          <div class="node-meta">{{ metaLine(machine) }}</div>

          <div v-if="cpuSparkPoints(machine).length" class="node-spark">
            <MachineSpark
              :points="cpuSparkPoints(machine)"
              :min="0"
              :max="100"
              :height="30"
              :aria-label="t('machine.vitals.cpu')"
            />
          </div>

          <div
            v-if="hostMeters(machine).length"
            class="node-meters"
            role="group"
            :aria-label="isOnline(machine) ? t('machine.auto.07e7bb5d') : undefined"
          >
            <div
              v-for="meter in hostMeters(machine)"
              :key="meter.key"
              :class="['node-meter', meterTone(meter.value)]"
            >
              <div class="node-meter-head">
                <span>{{ meter.label }}</span>
                <strong>{{ formatPercent(meter.value, 0) }}</strong>
              </div>
              <div class="node-meter-track">
                <i :style="{ '--w': `${meter.value}%` }" />
              </div>
            </div>
          </div>

          <div class="node-stats">
            <div>
              <div class="ns-k">{{ t('nodes.stacks') }}</div>
              <div class="ns-v">{{ statFor(machine)?.stacks ?? '—' }}</div>
            </div>
            <div>
              <div class="ns-k">{{ t('nodes.containers') }}</div>
              <div class="ns-v">
                {{ statFor(machine)?.containers ?? '—' }}
                <small v-if="statFor(machine)?.running">· {{ t('nodes.up', { n: runningCount(machine) }) }}</small>
              </div>
            </div>
            <div>
              <div class="ns-k">{{ t('nodes.lastSeen') }}</div>
              <div class="ns-v">{{ lastSeen(machine) }}</div>
            </div>
          </div>
        </RouterLink>

        <button type="button" class="add-card" @click="openInstallPage">
          <span class="add-plus"><Plus :size="15" /></span>
          <span>
            <strong>{{ t('nodes.connectAnother') }}</strong>
            {{ t('nodes.connectCopy') }}
          </span>
        </button>
      </div>
      <p v-else-if="activeMachines.length" class="muted empty-filter">{{ t('nodes.emptyFilter', { filter }) }}</p>
      <div v-else class="card empty-card">
        <h2>{{ t('nodes.noActive') }}</h2>
        <p class="muted">{{ t('nodes.allOffline', { days: RETENTION_DAYS }) }}</p>
        <button class="ghost small" @click="showHidden = true">{{ t('nodes.showHidden') }}</button>
      </div>
    </template>

    <CommunityRepoCard />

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
