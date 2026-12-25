<script setup>
import { computed, watch } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ChevronRight, RefreshCw, Server, TriangleAlert } from '@lucide/vue'
import { metricDomain } from '../lib/metricDomains.js'
import { relayRevisionDrift } from '../lib/relaySync.js'
import { isOnline, state, syncRelaysNow } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import { compactDuration } from '../lib/time.js'
import {
  nodeContainersPath,
  nodePath,
  nodesPath,
  stackPath,
  templatesPath,
} from '../lib/routes.js'
import NodeHeader from '../components/NodeHeader.vue'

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

const activeTab = computed(() => String(route.meta?.tab || 'overview'))

const currentStack = computed(() => {
  const stackId = route.params.stackId ? String(route.params.stackId) : ''
  if (!stackId) return null
  return snapshot.value?.stacks?.find((s) => s.id === stackId) || null
})

const currentContainer = computed(() => {
  const containerId = route.params.containerId ? String(route.params.containerId) : ''
  if (!containerId) return null
  return (
    snapshot.value?.containers?.find(
      (c) => c.id === containerId || c.id?.startsWith(containerId) || c.name === containerId,
    ) || null
  )
})

const breadcrumbs = computed(() => {
  if (!machine.value) return []
  const items = [
    { label: t('app.nodes'), to: nodesPath() },
    { label: machine.value.name, to: activeTab.value === 'overview' ? null : nodePath(machine.value.id) },
  ]
  if (route.name === 'stack') {
    items.push({ label: t('overview.stacks'), to: nodePath(machine.value.id) })
    items.push({
      label: currentStack.value?.metadata?.name || String(route.params.stackId || ''),
      to: null,
    })
  } else if (route.name === 'stack-files') {
    const stackId = String(route.params.stackId || '')
    items.push({ label: t('overview.stacks'), to: nodePath(machine.value.id) })
    items.push({
      label: currentStack.value?.metadata?.name || stackId,
      to: stackPath(machine.value.id, stackId),
    })
    items.push({ label: t('stack.auto.6ce6c512'), to: null })
  }
  switch (activeTab.value) {
    case 'containers':
      if (route.name === 'container') {
        const containerId = String(route.params.containerId || '')
        items.push({ label: t('nodePage.tabContainers'), to: nodeContainersPath(machine.value.id) })
        items.push({
          label: currentContainer.value?.name || containerId.slice(0, 12),
          to: null,
        })
      } else {
        items.push({ label: t('nodePage.tabContainers'), to: null })
      }
      break
    case 'storage':
      items.push({ label: t('nodePage.tabStorage'), to: null })
      break
    case 'browsers':
      items.push({ label: t('volumes.browsers'), to: null })
      break
    case 'sharing':
      items.push({ label: t('nodePage.tabSharing'), to: null })
      break
    case 'deploy':
      items.push({ label: t('app.templates'), to: templatesPath() })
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

useMachineOps(() => machine.value)

watch(
  machine,
  (m) => {
    if (m) state.selectedId = m.id
  },
  { immediate: true },
)

watch(
  [
    () => machine.value?.name,
    () => route.meta?.title,
    () => currentStack.value?.metadata?.name,
    () => currentContainer.value?.name,
  ],
  ([name, title, stackName, containerName]) => {
    if (!name) return
    if (route.name === 'stack' && stackName) {
      document.title = `${stackName} · ${name} · yantr`
    } else if (route.name === 'container' && containerName) {
      document.title = `${containerName} · ${name} · yantr`
    } else if (title) {
      document.title = `${title} · ${name} · yantr`
    }
  },
  { immediate: true },
)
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

      <NodeHeader
        :machine="machine"
        :snapshot="snapshot"
        :online="online"
      />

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
