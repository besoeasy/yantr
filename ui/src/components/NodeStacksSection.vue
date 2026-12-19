<script setup>
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Box, ChevronRight, Globe, HardDrive, Layers, Plus, Search, X } from '@lucide/vue'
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
  return { total, running, ratio, tone }
})

const sharedRatio = computed(() =>
  stats.value.total ? Math.round((stats.value.shared / stats.value.total) * 100) : 0,
)
</script>

<template>
  <div v-if="snapshot && stacks.length" id="stacks" class="node-tab overview-stacks">
    <label class="search stack-search">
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
      <RouterLink :to="`/nodes/${machine.id}/deploy`" class="mv-stack mv-stack-create">
        <div class="mv-stack-create-inner">
          <span class="mv-stack-create-icon">
            <Plus :size="22" />
          </span>
          <strong>{{ t('overview.newStack') }}</strong>
          <span class="muted">{{ t('overview.deployStack') }}</span>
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
        :to="`/nodes/${machine.id}/containers`"
        class="mv-stack mv-stack-clickable mv-nav-card"
        :data-tone="containerCounts.tone"
        style="--app-hue: 215"
      >
        <header class="mv-stack-head">
          <div class="tile mv-stack-tile">
            <Box :size="16" />
            <span class="mv-stack-dot" :data-tone="containerCounts.tone" aria-hidden="true" />
          </div>
          <div class="mv-stack-title">
            <div class="mv-stack-name-row">
              <span class="mv-stack-link"><strong>{{ t('nodes.containers') }}</strong></span>
            </div>
          </div>
          <div class="mv-stack-head-end">
            <span
              :class="['pill', 'mv-stack-status', 'mv-num', { ok: containerCounts.tone === 'ok' }]"
              :data-tone="containerCounts.tone"
            >
              {{ containerCounts.ratio }}%
            </span>
            <span class="mv-stack-open" aria-hidden="true">
              <ChevronRight :size="15" />
            </span>
          </div>
        </header>
        <div class="mv-stack-meter" role="presentation">
          <i :data-tone="containerCounts.tone" :style="{ width: `${containerCounts.ratio}%` }" />
        </div>
        <footer class="mv-stack-foot">
          <span class="muted tiny mv-num mv-stack-meta">
            <Box :size="11" aria-hidden="true" />
            {{ t('machine.stack.containers', { running: containerCounts.running, total: containerCounts.total }) }}
          </span>
        </footer>
      </RouterLink>

      <RouterLink
        :to="`/nodes/${machine.id}/storage`"
        class="mv-stack mv-stack-clickable mv-nav-card"
        style="--app-hue: 262"
      >
        <header class="mv-stack-head">
          <div class="tile mv-stack-tile">
            <HardDrive :size="16" />
          </div>
          <div class="mv-stack-title">
            <div class="mv-stack-name-row">
              <span class="mv-stack-link"><strong>{{ t('nodePage.tabStorage') }}</strong></span>
            </div>
          </div>
          <div class="mv-stack-head-end">
            <span class="mv-stack-open" aria-hidden="true">
              <ChevronRight :size="15" />
            </span>
          </div>
        </header>
        <footer class="mv-stack-foot">
          <span class="muted tiny mv-stack-meta">
            <HardDrive :size="11" aria-hidden="true" />
            {{ t('volumes.images') }} · {{ t('volumes.volumes') }}
          </span>
        </footer>
      </RouterLink>

      <RouterLink
        :to="`/nodes/${machine.id}/sharing`"
        class="mv-stack mv-stack-clickable mv-nav-card"
        :data-tone="stats.shared > 0 ? 'ok' : 'muted'"
        style="--app-hue: 158"
      >
        <header class="mv-stack-head">
          <div class="tile mv-stack-tile">
            <Globe :size="16" />
            <span class="mv-stack-dot" :data-tone="stats.shared > 0 ? 'ok' : 'muted'" aria-hidden="true" />
          </div>
          <div class="mv-stack-title">
            <div class="mv-stack-name-row">
              <span class="mv-stack-link"><strong>{{ t('nodePage.tabSharing') }}</strong></span>
            </div>
          </div>
          <div class="mv-stack-head-end">
            <span v-if="stats.shared > 0" class="pill ok mv-stack-status">
              {{ t('access.statusShared') }}
            </span>
            <span class="mv-stack-open" aria-hidden="true">
              <ChevronRight :size="15" />
            </span>
          </div>
        </header>
        <div class="mv-stack-meter" role="presentation">
          <i :data-tone="stats.shared > 0 ? 'ok' : 'muted'" :style="{ width: `${sharedRatio}%` }" />
        </div>
        <footer class="mv-stack-foot">
          <span class="muted tiny mv-num mv-stack-meta">
            <Globe :size="11" aria-hidden="true" />
            {{ stats.shared }} / {{ stats.total }}
          </span>
        </footer>
      </RouterLink>
    </div>

    <div v-if="!filteredStacks.length && query.trim()" class="card empty-card">
      <Search :size="18" />
      <p class="muted">{{ t('machine.auto.54f6de51') }}</p>
      <button type="button" class="ghost small" @click="query = ''">
        {{ t('machine.auto.41222671') }}
      </button>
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
