<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Plus, RadioTower, RefreshCw, Search, Server, Trash2 } from '@lucide/vue'
import {
  fingerprint,
  isExpired,
  isOnline,
  OFFLINE_RETENTION_MS,
  pollStates,
  removeMachine,
  restoreMachine,
  state,
  summaryFor,
} from '../composables/useDashboard.js'
import { timeAgo } from '../lib/time.js'
import { formatLatency } from '../lib/latency.js'
import { diskPercent, formatPercent, memoryPercent } from '../lib/machineMetrics.js'
import { relaySyncState } from '../lib/relaySync.js'

const { t } = useI18n()
const router = useRouter()
const filter = ref('')
const refreshing = ref(false)
const showHidden = ref(false)

function openInstallPage() {
  router.push({ name: 'node-add' })
}

const RETENTION_DAYS = Math.round(OFFLINE_RETENTION_MS / (24 * 60 * 60 * 1000))

// A live snapshot wins; after a reload the persisted summary fills the card.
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

function relayLabel() {
  const first = (state.relay || '').split(',')[0]?.trim() || t('nodes.relayFallback')
  return first.replace(/^https?:\/\//, '')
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

function relayTitle() {
  if (state.relayError) return t('nodes.relayError', { error: state.relayError })
  if (state.relayConnected && Number.isFinite(state.relayLatencyMs)) {
    return t('nodes.relayConnectedLatency', { latency: formatLatency(state.relayLatencyMs) })
  }
  return state.relayConnected ? t('nodes.relayMeasuring') : t('nodes.relayWaiting')
}

function lastSeen(machine) {
  return machine.lastSeen ? timeAgo(machine.lastSeen, state.now) : t('nodes.never')
}

function metaLine(machine) {
  const stat = statFor(machine)
  if (!stat?.host) {
    return machine.lastSeen ? t('nodes.waitingCheckin') : t('nodes.notConnected')
  }
  const host = stat.host
  const parts = []
  if (host.os) parts.push(host.os)
  if (host.arch) parts.push(host.arch)
  if (host.podman_ok && host.podman_version) parts.push(t('nodes.podmanVersion', { version: host.podman_version }))
  return parts.join(' · ') || host.hostname || t('nodes.unknownHost')
}

function runningCount(machine) {
  return statFor(machine)?.running || 0
}

function clampPercent(value) {
  if (value == null || !Number.isFinite(Number(value))) return null
  return Math.max(0, Math.min(100, Number(value)))
}

// Live host load shown on each card while a snapshot is held in memory.
function hostMeters(machine) {
  const snap = state.snapshots[machine.publicKey]
  const host = snap?.host
  if (!host) return []
  const meters = [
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
  ]
  return meters.filter((meter) => meter.value != null)
}

function meterTone(value) {
  if (value >= 90) return 'danger'
  if (value >= 75) return 'warn'
  return ''
}

const hiddenMachines = computed(() => state.machines.filter(isExpired))

// Most recently seen first, so the node that just checked in sits on top and
// stale installs sink to the bottom. Never-seen cards fall in by add time.
const activeMachines = computed(() => {
  const list = showHidden.value ? state.machines : state.machines.filter((m) => !isExpired(m))
  return [...list].sort(
    (a, b) => (b.lastSeen || 0) - (a.lastSeen || 0) || (b.addedAt || 0) - (a.addedAt || 0),
  )
})

const facts = computed(() => {
  const online = activeMachines.value.filter((m) => isOnline(m)).length
  let stacks = 0
  let containers = 0
  let running = 0
  for (const machine of activeMachines.value) {
    const stat = statFor(machine)
    stacks += stat?.stacks || 0
    containers += stat?.containers || 0
    running += stat?.running || 0
  }
  return { online, stacks, containers, running }
})

const filteredMachines = computed(() => {
  const q = filter.value.trim().toLowerCase()
  if (!q) return activeMachines.value
  return activeMachines.value.filter((m) => {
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

async function refresh() {
  refreshing.value = true
  try {
    await pollStates()
  } finally {
    refreshing.value = false
  }
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2>{{ t('nodes.title') }}</h2>
        <p class="page-sub">
          {{ t('nodes.subtitle') }}
          <span :class="['relay-chip', { err: !!state.relayError }]" :title="relayTitle()">
            <i />
            {{ relayLabel() }}
            <template
              v-if="state.relayConnected && !state.relayError && Number.isFinite(state.relayLatencyMs)"
            >
              · {{ formatLatency(state.relayLatencyMs) }}
            </template>
          </span>
        </p>
      </div>
      <div class="head-actions">
        <button class="ghost small" :disabled="refreshing" @click="refresh">
          <RefreshCw :size="12" :class="{ spin: refreshing }" />
          {{ refreshing ? t('nodes.refreshing') : t('nodes.refresh') }}
        </button>
        <button class="primary small" @click="openInstallPage">
          <Plus :size="13" />
          {{ t('nodes.addNode') }}
        </button>
      </div>
    </div>

    <div class="facts">
      <div class="fact">
        <div class="fact-k">{{ t('nodes.online') }}</div>
        <div class="fact-v">{{ facts.online }} <small>{{ t('nodes.ofNodes', { n: activeMachines.length }) }}</small></div>
        <div class="fact-note">
          {{ facts.online ? t('nodes.liveNote') : t('nodes.noRecent') }}
        </div>
      </div>
      <div class="fact">
        <div class="fact-k">{{ t('nodes.stacks') }}</div>
        <div class="fact-v">{{ facts.stacks }}</div>
        <div class="fact-note">{{ t('nodes.deployedProjects') }}</div>
      </div>
      <div class="fact">
        <div class="fact-k">{{ t('nodes.containers') }}</div>
        <div class="fact-v">{{ facts.containers }} <small>{{ t('nodes.running', { n: facts.running }) }}</small></div>
        <div class="fact-note">{{ t('nodes.acrossNodes') }}</div>
      </div>
    </div>

    <div v-if="!state.machines.length" class="card empty-card">
      <div class="tile big"><Server :size="22" /></div>
      <h2>{{ t('nodes.emptyTitle') }}</h2>
      <p class="muted">
        {{ t('nodes.emptyCopy') }}
      </p>
      <button class="primary" @click="openInstallPage">
        <Plus :size="14" />
        {{ t('nodes.addNode') }}
      </button>
    </div>

    <template v-else>
      <div class="sec-head">
        <div class="sec-title">
          {{ t('nodes.yourNodes') }} <span class="count">{{ activeMachines.length }}</span>
        </div>
        <label class="search">
          <Search :size="11" />
          <input v-model="filter" :placeholder="t('nodes.filterPlaceholder')" :aria-label="t('nodes.filterAria')" />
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
          <div>
            <h3>{{ machine.name }}</h3>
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
            </div>
          </div>
          <div class="node-meta">{{ metaLine(machine) }}</div>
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
        <p class="muted">
          {{ t('nodes.allOffline', { days: RETENTION_DAYS }) }}
        </p>
        <button class="ghost small" @click="showHidden = true">{{ t('nodes.showHidden') }}</button>
      </div>
    </template>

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
