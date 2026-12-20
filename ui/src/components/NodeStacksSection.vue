<script setup>
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ChevronRight, Plus, Search, X } from '@lucide/vue'
import {
  nodeBrowsersPath,
  nodeContainersPath,
  nodeDeployPath,
  nodeSharingPath,
  nodeStoragePath,
} from '../lib/routes.js'
import { templates } from '../lib/templates.js'
import MachineStackCard from './MachineStackCard.vue'
import { state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'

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

const stats = computed(() => ({
  total: stacks.value.length,
  shared: stacks.value.filter((stack) => stack.proxy).length,
}))

const filteredStacks = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return stacks.value
  return stacks.value.filter(
    (stack) =>
      stack.metadata?.name?.toLowerCase().includes(q) ||
      stack.id?.toLowerCase().includes(q) ||
      stack.metadata?.description?.toLowerCase().includes(q),
  )
})

const containerCounts = computed(() => {
  const containers = props.snapshot?.containers || []
  const total = containers.length
  const running = containers.filter((c) => String(c.state || '').toLowerCase() === 'running').length
  const ratio = total ? Math.round((running / total) * 100) : 0
  const tone = !total ? 'muted' : running === total ? 'ok' : running > 0 ? 'warn' : 'muted'
  const statusKey = !total
    ? ''
    : running === total
      ? 'machine.status.running'
      : running > 0
        ? 'machine.status.partial'
        : 'machine.status.stopped'
  return { total, running, ratio, tone, statusKey }
})

const sharedRatio = computed(() =>
  stats.value.total ? Math.round((stats.value.shared / stats.value.total) * 100) : 0,
)

const storageInfo = computed(() => {
  const info = props.snapshot?.host?.podman_info
  const images = info && info.images != null ? Number(info.images) : null
  const driver = info?.driver ? String(info.driver) : ''
  return { images, driver }
})

const browserCount = computed(() =>
  Array.isArray(props.snapshot?.browsers) ? props.snapshot.browsers.length : 0,
)
</script>

<template>
  <div v-if="snapshot" id="stacks" class="node-tab overview-stacks">
    <label v-if="stacks.length" class="search stack-search">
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

    <p v-if="error" class="banner error-banner">{{ error }}</p>
    <p v-if="notice" class="banner notice-banner">{{ notice }}</p>

    <div class="mv-stack-grid">
      <RouterLink
        :to="nodeDeployPath(machine.id)"
        class="mv-stack mv-stack-clickable mv-nav-card mv-stack-create"
      >
        <header class="mv-stack-head">
          <div class="mv-stack-title">
            <strong class="mv-nav-title">{{ t('overview.newStack') }}</strong>
            <span class="mv-nav-state">{{ t('templates.auto.184f7757') }}</span>
          </div>
          <span class="mv-stack-open" aria-hidden="true">
            <ChevronRight :size="15" />
          </span>
        </header>
        <div class="mv-nav-body">
          <div class="mv-nav-headline">
            <span class="mv-nav-label mv-stack-create-label">
              <Plus :size="13" aria-hidden="true" />
              {{ t('overview.deployStack') }}
            </span>
            <strong class="mv-nav-value mv-num">
              {{ templates.length ? templates.length : '—' }}
            </strong>
          </div>
        </div>
      </RouterLink>

      <MachineStackCard
        v-for="(stack, index) in filteredStacks"
        :key="stack.id"
        :machine-id="machine.id"
        :stack="stack"
        :busy="busy"
        :index="index"
        :now="state.now"
        @stack-action="stackAction"
      />

      <RouterLink
        :to="nodeContainersPath(machine.id)"
        class="mv-stack mv-stack-clickable mv-nav-card"
        :data-tone="containerCounts.tone"
        style="--app-hue: 215"
      >
        <header class="mv-stack-head">
          <div class="mv-stack-title">
            <strong class="mv-nav-title">{{ t('nodes.containers') }}</strong>
            <span v-if="containerCounts.statusKey" class="mv-nav-state" :data-tone="containerCounts.tone">
              <span :class="containerCounts.tone === 'ok' ? 'dot-live' : 'dot-idle'" aria-hidden="true" />
              {{ t(containerCounts.statusKey) }}
            </span>
          </div>
          <span class="mv-stack-open" aria-hidden="true">
            <ChevronRight :size="15" />
          </span>
        </header>
        <div class="mv-nav-body">
          <div class="mv-nav-headline">
            <span class="mv-nav-label mv-num">
              {{ t('machine.stack.containers', { running: containerCounts.running, total: containerCounts.total }) }}
            </span>
            <strong class="mv-nav-value mv-num">{{ containerCounts.ratio }}%</strong>
          </div>
          <div class="mv-stack-meter" role="presentation">
            <i :data-tone="containerCounts.tone" :style="{ width: `${containerCounts.ratio}%` }" />
          </div>
        </div>
      </RouterLink>

      <RouterLink
        :to="nodeStoragePath(machine.id)"
        class="mv-stack mv-stack-clickable mv-nav-card"
        style="--app-hue: 262"
      >
        <header class="mv-stack-head">
          <div class="mv-stack-title">
            <strong class="mv-nav-title">{{ t('nodePage.tabStorage') }}</strong>
            <span class="mv-nav-state">
              {{ storageInfo.driver || `${t('volumes.images')} · ${t('volumes.volumes')}` }}
            </span>
          </div>
          <span class="mv-stack-open" aria-hidden="true">
            <ChevronRight :size="15" />
          </span>
        </header>
        <div class="mv-nav-body">
          <div class="mv-nav-headline">
            <span class="mv-nav-label">{{ t('volumes.images') }}</span>
            <strong class="mv-nav-value mv-num">
              {{ storageInfo.images != null ? storageInfo.images : '—' }}
            </strong>
          </div>
        </div>
      </RouterLink>

      <RouterLink
        :to="nodeBrowsersPath(machine.id)"
        class="mv-stack mv-stack-clickable mv-nav-card"
        :data-tone="browserCount > 0 ? 'ok' : 'muted'"
        style="--app-hue: 38"
      >
        <header class="mv-stack-head">
          <div class="mv-stack-title">
            <strong class="mv-nav-title">{{ t('volumes.browsers') }}</strong>
            <span v-if="browserCount > 0" class="mv-nav-state" data-tone="ok">
              <span class="dot-live" aria-hidden="true" />
              {{ t('volumes.activeBrowsersCount', { count: browserCount }, browserCount) }}
            </span>
          </div>
          <span class="mv-stack-open" aria-hidden="true">
            <ChevronRight :size="15" />
          </span>
        </header>
        <div class="mv-nav-body">
          <div class="mv-nav-headline">
            <span class="mv-nav-label">dufs</span>
            <strong class="mv-nav-value mv-num">{{ browserCount }}</strong>
          </div>
        </div>
      </RouterLink>

      <RouterLink
        :to="nodeSharingPath(machine.id)"
        class="mv-stack mv-stack-clickable mv-nav-card"
        :data-tone="stats.shared > 0 ? 'ok' : 'muted'"
        style="--app-hue: 158"
      >
        <header class="mv-stack-head">
          <div class="mv-stack-title">
            <strong class="mv-nav-title">{{ t('nodePage.tabSharing') }}</strong>
            <span v-if="stats.shared > 0" class="mv-nav-state" data-tone="ok">
              <span class="dot-live" aria-hidden="true" />
              {{ t('access.statusShared') }}
            </span>
          </div>
          <span class="mv-stack-open" aria-hidden="true">
            <ChevronRight :size="15" />
          </span>
        </header>
        <div class="mv-nav-body">
          <div class="mv-nav-headline">
            <span class="mv-nav-label">{{ t('overview.stacks') }}</span>
            <strong class="mv-nav-value mv-num">{{ stats.shared }} / {{ stats.total }}</strong>
          </div>
          <div class="mv-stack-meter" role="presentation">
            <i :data-tone="stats.shared > 0 ? 'ok' : 'muted'" :style="{ width: `${sharedRatio}%` }" />
          </div>
        </div>
      </RouterLink>

      <slot />
    </div>

    <div v-if="!filteredStacks.length && query.trim()" class="card empty-card">
      <Search :size="18" />
      <p class="muted">{{ t('machine.auto.54f6de51') }}</p>
      <button type="button" class="ghost small" @click="query = ''">
        {{ t('machine.auto.41222671') }}
      </button>
    </div>
  </div>
</template>
