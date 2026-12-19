<script setup>
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Box, ChevronRight, Globe, HardDrive, Layers, Plus, Search, Timer, X } from '@lucide/vue'
import MachineStackCard from './MachineStackCard.vue'
import { state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import { resolveStackPorts } from '../lib/stackPorts.js'

const { t } = useI18n()

const props = defineProps({
  machine: { type: Object, required: true },
  snapshot: { type: Object, default: null },
})

const stacks = computed(() => props.snapshot?.stacks || [])

const { busy, error, notice, stackAction } = useMachineOps(() => props.machine, {
  autoRefresh: false,
})

const query = ref('')
const statusFilter = ref('all')

const portsById = computed(() => {
  const out = {}
  if (!props.snapshot) return out
  for (const stack of stacks.value) {
    out[stack.id] = resolveStackPorts(props.snapshot, stack)
  }
  return out
})

const stats = computed(() => {
  let runningStacks = 0
  let stoppedStacks = 0
  let runningContainers = 0
  let totalContainers = 0
  let shared = 0
  let expiring = 0
  for (const stack of stacks.value) {
    if (stack.status === 'running') runningStacks++
    else stoppedStacks++
    runningContainers += Number(stack.running) || 0
    totalContainers += Number(stack.containers) || 0
    if (stack.proxy) shared++
    if (Number(stack.expires_at) > 0) expiring++
  }
  return {
    total: stacks.value.length,
    runningStacks,
    stoppedStacks,
    runningContainers,
    totalContainers,
    shared,
    expiring,
    stackRatio: stacks.value.length ? Math.round((runningStacks / stacks.value.length) * 100) : 0,
    containerRatio: totalContainers ? Math.round((runningContainers / totalContainers) * 100) : 0,
  }
})

const filteredStacks = computed(() => {
  const q = query.value.trim().toLowerCase()
  return stacks.value.filter((stack) => {
    if (statusFilter.value === 'running' && stack.status !== 'running') return false
    if (statusFilter.value === 'stopped' && stack.status === 'running') return false
    if (!q) return true
    return (
      stack.metadata?.name?.toLowerCase().includes(q) ||
      stack.id?.toLowerCase().includes(q) ||
      stack.metadata?.description?.toLowerCase().includes(q)
    )
  })
})

const containerCounts = computed(() => {
  const containers = props.snapshot?.containers || []
  return {
    total: containers.length,
    running: containers.filter((c) => String(c.state || '').toLowerCase() === 'running').length,
  }
})

function clearFilters() {
  query.value = ''
  statusFilter.value = 'all'
}
</script>

<template>
  <div v-if="snapshot && stacks.length" id="stacks" class="node-tab overview-stacks">
    <section class="fleet-strip" :aria-label="t('overview.stacks')">
      <article class="fleet-kpi">
        <div class="fleet-kpi-head">
          <span class="fleet-kpi-label"><Layers :size="12" /> {{ t('overview.stacks') }}</span>
          <span class="fleet-kpi-chip">{{ stats.stackRatio }}%</span>
        </div>
        <div class="fleet-kpi-value">
          <strong>{{ stats.runningStacks }}</strong>
          <span class="muted">/ {{ stats.total }}</span>
        </div>
        <div class="fleet-kpi-bar" role="presentation">
          <i class="is-ok" :style="{ width: `${stats.stackRatio}%` }" />
        </div>
      </article>

      <article class="fleet-kpi">
        <div class="fleet-kpi-head">
          <span class="fleet-kpi-label"><Box :size="12" /> {{ t('nodes.containers') }}</span>
          <span class="fleet-kpi-chip">{{ stats.containerRatio }}%</span>
        </div>
        <div class="fleet-kpi-value">
          <strong>{{ stats.runningContainers }}</strong>
          <span class="muted">/ {{ stats.totalContainers }}</span>
        </div>
        <div class="fleet-kpi-bar" role="presentation">
          <i :style="{ width: `${stats.containerRatio}%` }" />
        </div>
      </article>

      <RouterLink :to="`/nodes/${machine.id}/sharing`" class="fleet-kpi fleet-kpi-link">
        <div class="fleet-kpi-head">
          <span class="fleet-kpi-label"><Globe :size="12" /> {{ t('nodePage.tabSharing') }}</span>
        </div>
        <div class="fleet-kpi-value">
          <strong>{{ stats.shared }}</strong>
          <span class="muted">/ {{ stats.total }}</span>
        </div>
        <div class="fleet-kpi-bar" role="presentation">
          <i :style="{ width: `${stats.total ? Math.round((stats.shared / stats.total) * 100) : 0}%` }" />
        </div>
      </RouterLink>

      <article :class="['fleet-kpi', { warn: stats.expiring > 0 }]">
        <div class="fleet-kpi-head">
          <span class="fleet-kpi-label"><Timer :size="12" /> {{ t('machine.expiring.title') }}</span>
        </div>
        <div class="fleet-kpi-value">
          <strong>{{ stats.expiring }}</strong>
          <span class="muted">/ {{ stats.total }}</span>
        </div>
        <div class="fleet-kpi-bar" role="presentation">
          <i :style="{ width: `${stats.total ? Math.round((stats.expiring / stats.total) * 100) : 0}%` }" />
        </div>
      </article>
    </section>

    <div class="fleet-toolbar">
      <div class="mv-seg mv-seg-mini" role="tablist" :aria-label="t('overview.stacks')">
        <button
          type="button"
          role="tab"
          :aria-selected="statusFilter === 'all'"
          :class="{ active: statusFilter === 'all' }"
          @click="statusFilter = 'all'"
        >
          {{ t('volumes.filterAll') }} <span class="mv-seg-count">{{ stats.total }}</span>
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="statusFilter === 'running'"
          :class="{ active: statusFilter === 'running' }"
          @click="statusFilter = 'running'"
        >
          {{ t('machine.status.running') }} <span class="mv-seg-count">{{ stats.runningStacks }}</span>
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="statusFilter === 'stopped'"
          :class="{ active: statusFilter === 'stopped' }"
          @click="statusFilter = 'stopped'"
        >
          {{ t('machine.status.stopped') }} <span class="mv-seg-count">{{ stats.stoppedStacks }}</span>
        </button>
      </div>

      <div class="stack-list-tools">
        <label class="search fleet-search">
          <Search :size="11" />
          <input
            v-model="query"
            type="search"
            :placeholder="t('overview.stacks')"
            :aria-label="t('overview.stacks')"
          />
          <button
            v-if="query"
            type="button"
            class="mv-search-clear"
            :aria-label="t('app.close')"
            @click="query = ''"
          >
            <X :size="10" />
          </button>
        </label>
      </div>
    </div>

    <p v-if="error" class="banner error-banner">{{ error }}</p>
    <p v-if="notice" class="banner notice-banner">{{ notice }}</p>

    <div class="mv-stack-grid">
      <MachineStackCard
        v-for="(stack, index) in filteredStacks"
        :key="stack.id"
        :machine-id="machine.id"
        :stack="stack"
        :ports="portsById[stack.id] || []"
        :busy="busy"
        :index="index"
        :now="state.now"
        @stack-action="stackAction"
      />
      <RouterLink :to="`/nodes/${machine.id}/deploy`" class="mv-stack mv-stack-create">
        <div class="mv-stack-create-inner">
          <span class="mv-stack-create-icon">
            <Plus :size="22" />
          </span>
          <strong>{{ t('overview.newStack') }}</strong>
          <span class="muted">{{ t('overview.deployStack') }}</span>
        </div>
      </RouterLink>
    </div>
    <div v-if="!filteredStacks.length && (query.trim() || statusFilter !== 'all')" class="card empty-card">
      <Search :size="18" />
      <p class="muted">{{ t('machine.auto.54f6de51') }}</p>
      <button type="button" class="ghost small" @click="clearFilters">
        {{ t('machine.auto.41222671') }}
      </button>
    </div>

    <div class="overview-nav-grid">
      <RouterLink :to="`/nodes/${machine.id}/containers`" class="overview-containers-card">
        <span class="tile"><Box :size="15" /></span>
        <span class="overview-containers-text">
          <strong>{{ t('nodes.containers') }}</strong>
          <small>{{ t('machine.stack.containers', { running: containerCounts.running, total: containerCounts.total }) }}</small>
        </span>
        <ChevronRight :size="16" class="overview-containers-chevron" aria-hidden="true" />
      </RouterLink>
      <RouterLink :to="`/nodes/${machine.id}/storage`" class="overview-containers-card">
        <span class="tile"><HardDrive :size="15" /></span>
        <span class="overview-containers-text">
          <strong>{{ t('nodePage.tabStorage') }}</strong>
          <small>{{ t('volumes.images') }} · {{ t('volumes.volumes') }}</small>
        </span>
        <ChevronRight :size="16" class="overview-containers-chevron" aria-hidden="true" />
      </RouterLink>
      <RouterLink :to="`/nodes/${machine.id}/sharing`" class="overview-containers-card">
        <span class="tile"><Globe :size="15" /></span>
        <span class="overview-containers-text">
          <strong>{{ t('nodePage.tabSharing') }}</strong>
          <small>{{ stats.shared }} / {{ stats.total }}</small>
        </span>
        <ChevronRight :size="16" class="overview-containers-chevron" aria-hidden="true" />
      </RouterLink>
    </div>
  </div>

  <div v-else-if="snapshot" id="stacks" class="card empty-card">
    <div class="tile big"><Layers :size="22" /></div>
    <h2>{{ t('overview.noStacks') }}</h2>
    <p class="muted">{{ t('overview.noStacksHint') }}</p>
    <RouterLink :to="`/nodes/${machine.id}/deploy`" class="primary small">
      <Plus :size="13" />
      {{ t('overview.deployStack') }}
    </RouterLink>
  </div>

</template>
