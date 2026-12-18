<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Activity,
  Box,
  Check,
  ChevronRight,
  Copy,
  ExternalLink,
  Globe,
  HardDrive,
  Layers,
  Plus,
  RefreshCw,
  Server,
  TriangleAlert,
} from '@lucide/vue'
import { fingerprint } from '../lib/keys.js'
import { copyText } from '../lib/clipboard.js'
import { metricDomain } from '../lib/metricDomains.js'
import { relayRevisionDrift } from '../lib/relaySync.js'
import { hostFor } from '../lib/stackPorts.js'
import { isOnline, state, syncRelaysNow } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import { compactDuration, timeAgo } from '../lib/time.js'

const route = useRoute()
const { t } = useI18n()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const online = computed(() => (machine.value ? isOnline(machine.value) : false))
const revDrift = computed(() =>
  relayRevisionDrift(snapshot.value?.relay_rev, state.relayRev),
)
const revDriftMessage = computed(() => {
  if (!revDrift.value.drifted) return ''
  const key = revDrift.value.direction === 'ahead' ? 'nodePage.relayDriftAhead' : 'nodePage.relayDriftBehind'
  return t(key, { duration: compactDuration(revDrift.value.driftMs) })
})

const lastSeenShort = computed(() =>
  machine.value?.lastSeen ? timeAgo(machine.value.lastSeen, state.now) : t('nodePage.never'),
)
const rememberedHost = computed(
  () => snapshot.value?.host || machine.value?.summary?.host || null,
)
const nodePageUrl = computed(() => {
  if (!snapshot.value && !rememberedHost.value) return ''
  const host = hostFor(snapshot.value || { host: rememberedHost.value })
  return host ? `http://${host}:2468/` : ''
})

const stackCount = computed(
  () => snapshot.value?.stacks?.length ?? machine.value?.summary?.stacks ?? null,
)
const containerCount = computed(
  () => snapshot.value?.containers?.length ?? machine.value?.summary?.containers ?? null,
)
const shareCount = computed(() => {
  if (snapshot.value?.stacks) {
    return snapshot.value.stacks.filter((s) => s.proxy).length
  }
  return machine.value?.summary?.shared ?? null
})

const tabs = computed(() => {
  if (!machine.value) return []
  const base = `/nodes/${machine.value.id}`
  return [
    { id: 'overview', to: base, label: t('nodePage.tabOverview'), icon: Activity, count: null },
    { id: 'stacks', to: `${base}/stacks`, label: t('overview.stacks'), icon: Layers, count: stackCount.value },
    { id: 'containers', to: `${base}/containers`, label: t('nodePage.tabContainers'), icon: Box, count: containerCount.value },
    { id: 'storage', to: `${base}/storage`, label: t('nodePage.tabStorage'), icon: HardDrive, count: null },
    { id: 'sharing', to: `${base}/sharing`, label: t('nodePage.tabSharing'), icon: Globe, count: shareCount.value },
  ]
})

const activeTab = computed(() => String(route.meta?.tab || 'overview'))

const currentStack = computed(() => {
  const stackId = route.params.stackId ? String(route.params.stackId) : ''
  if (!stackId) return null
  return snapshot.value?.stacks?.find((s) => s.id === stackId) || null
})

const breadcrumbs = computed(() => {
  if (!machine.value) return []
  const base = `/nodes/${machine.value.id}`
  const items = [
    { label: t('app.nodes'), to: '/nodes' },
    { label: machine.value.name, to: activeTab.value === 'overview' ? null : base },
  ]
  switch (activeTab.value) {
    case 'stacks':
      if (route.name === 'stack') {
        items.push({ label: t('overview.stacks'), to: `${base}/stacks` })
        items.push({
          label: currentStack.value?.metadata?.name || String(route.params.stackId || ''),
          to: null,
        })
      } else if (route.name === 'stack-files') {
        const stackId = String(route.params.stackId || '')
        items.push({ label: t('overview.stacks'), to: `${base}/stacks` })
        items.push({
          label: currentStack.value?.metadata?.name || stackId,
          to: `${base}/stacks/${encodeURIComponent(stackId)}`,
        })
        items.push({ label: t('stack.auto.6ce6c512'), to: null })
      } else {
        items.push({ label: t('overview.stacks'), to: null })
      }
      break
    case 'containers':
      items.push({ label: t('nodePage.tabContainers'), to: null })
      break
    case 'storage':
      items.push({ label: t('nodePage.tabStorage'), to: null })
      break
    case 'sharing':
      items.push({ label: t('nodePage.tabSharing'), to: null })
      break
    case 'deploy':
      items.push({ label: t('nodePage.deployStack'), to: null })
      break
    case 'metrics': {
      const domain = metricDomain(String(route.params.domain || ''))
      items.push({
        label: domain ? t(`metrics.${domain.id}.title`, domain.title) : String(route.params.domain || ''),
        to: null,
      })
      break
    }
  }
  return items
})

const keyCopied = ref(false)
const keyCopyTimer = ref(null)

const { busy, error, notice, refresh } = useMachineOps(() => machine.value)

watch(
  machine,
  (m) => {
    if (m) state.selectedId = m.id
  },
  { immediate: true },
)

watch(
  [() => machine.value?.name, () => route.meta?.title, () => currentStack.value?.metadata?.name],
  ([name, title, stackName]) => {
    if (!name) return
    if (route.name === 'stack' && stackName) {
      document.title = `${stackName} · ${name} · yantr`
    } else if (title) {
      document.title = `${title} · ${name} · yantr`
    }
  },
  { immediate: true },
)

async function copyKey() {
  if (!machine.value) return
  if (await copyText(machine.value.publicKey)) {
    keyCopied.value = true
    clearTimeout(keyCopyTimer.value)
    keyCopyTimer.value = setTimeout(() => (keyCopied.value = false), 1500)
  }
}

onBeforeUnmount(() => {
  clearTimeout(keyCopyTimer.value)
})
</script>

<template>
  <div v-if="machine" class="page machine-page">
    <div class="machine-view mv">
      <nav class="crumb" aria-label="Breadcrumb">
        <template v-for="(item, index) in breadcrumbs" :key="`${index}-${item.label}`">
          <ChevronRight v-if="index > 0" :size="11" />
          <RouterLink v-if="item.to" :to="item.to">{{ item.label }}</RouterLink>
          <b v-else>{{ item.label }}</b>
        </template>
      </nav>

      <header class="mv-head">
        <div class="mv-identity">
          <div class="tile big"><Server :size="18" /></div>
          <div class="mv-identity-text">
            <div class="mv-title-row">
              <h2>{{ machine.name }}</h2>
              <span :class="['status', { off: !online }]">
                <span :class="online ? 'dot-live' : 'dot-idle'" />
                {{
                  online
                    ? t('nodePage.online')
                    : snapshot || machine.lastSeen
                      ? t('nodePage.offline')
                      : t('nodePage.waitingFirstCheckin')
                }}
                <small v-if="online">· {{ lastSeenShort }}</small>
                <small v-else-if="snapshot || machine.lastSeen">
                  · {{ t('nodePage.lastSeen', { time: lastSeenShort }) }}
                </small>
              </span>
            </div>
            <div class="mv-meta-row">
              <button
                type="button"
                class="fp fp-btn mv-fp"
                :title="t('nodePage.copyKeyTitle', { key: machine.publicKey })"
                @click="copyKey"
              >
                {{ fingerprint(machine.publicKey) }}
                <Check v-if="keyCopied" :size="10" />
                <Copy v-else :size="10" />
              </button>
            </div>
          </div>
        </div>

        <div class="head-actions mv-head-actions">
          <RouterLink :to="`/nodes/${machine.id}/deploy`" class="primary small link-btn">
            <Plus :size="12" />
            {{ t('nodePage.deployStack') }}
          </RouterLink>
          <button type="button" class="ghost small" :disabled="!!busy" @click="refresh">
            <RefreshCw :size="12" :class="{ spin: busy === 'refresh' }" />
            {{ busy === 'refresh' ? t('nodePage.refreshing') : t('nodePage.refresh') }}
          </button>
          <a
            v-if="snapshot && nodePageUrl"
            class="ghost small link-btn"
            :href="nodePageUrl"
            target="_blank"
            rel="noopener noreferrer"
          >
            <ExternalLink :size="12" />
            {{ t('nodePage.nodePage') }}
          </a>
        </div>
      </header>

      <nav class="mv-tabs node-tabs" :aria-label="machine.name">
        <RouterLink
          v-for="tab in tabs"
          :key="tab.id"
          :to="tab.to"
          :class="['mv-tab-btn', { active: activeTab === tab.id }]"
        >
          <component :is="tab.icon" :size="13" />
          <span>{{ tab.label }}</span>
          <span v-if="tab.count != null" class="node-tab-count">{{ tab.count }}</span>
        </RouterLink>
      </nav>

      <div v-if="revDrift.drifted" class="relay-warning" role="alert">
        <TriangleAlert :size="13" />
        <span style="flex: 1">{{ revDriftMessage }}</span>
        <button
          type="button"
          class="ghost small"
          :disabled="state.relaySyncing"
          @click="syncRelaysNow"
        >
          <RefreshCw :size="11" :class="{ spin: state.relaySyncing }" />
          {{ t('settings.relayDriftSyncNow') }}
        </button>
      </div>

      <div v-if="error || notice" class="mv-feedback">
        <p v-if="error" class="banner error-banner">{{ error }}</p>
        <p v-if="notice" class="banner notice-banner">{{ notice }}</p>
      </div>

      <RouterView />
    </div>
  </div>

  <div v-else class="placeholder">
    <div class="tile big"><Server :size="22" /></div>
    <h2>{{ t('nodePage.notFound') }}</h2>
    <p class="muted">{{ t('nodePage.notFoundCopy') }}</p>
    <RouterLink to="/nodes" class="ghost small link-button">{{ t('nodePage.backToNodes') }}</RouterLink>
  </div>
</template>
