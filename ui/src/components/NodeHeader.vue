<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ExternalLink, Plus, RefreshCw } from '@lucide/vue'
import { hostFor } from '../lib/stackPorts.js'
import { nodeHealth, nodeHostLabel } from '../lib/fleet.js'
import { nodeDeployPath } from '../lib/routes.js'
import { relaySyncState } from '../lib/relaySync.js'
import { imageStatus } from '../lib/buildInfo.js'
import { timeAgo } from '../lib/time.js'
import { state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'

const { t } = useI18n()

const props = defineProps({
  machine: { type: Object, required: true },
  snapshot: { type: Object, default: null },
  online: { type: Boolean, default: false },
})

const { busy, error, refresh } = useMachineOps(() => props.machine, { autoRefresh: false })

const summary = computed(() => props.machine?.summary || null)
const hostObj = computed(() => props.snapshot?.host || summary.value?.host || null)
const hostLabel = computed(() => nodeHostLabel(props.snapshot, summary.value))

const healthStatus = computed(() => {
  const relayStatus = props.snapshot
    ? relaySyncState(props.snapshot, state.relayRev, state.relay)
    : 'unknown'
  const buildTime = props.snapshot?.build_time || summary.value?.buildTime
  const build = imageStatus(buildTime, state.now)
  const updateLevel = build.level === 'stale' || build.level === 'outdated' ? build.level : ''
  return nodeHealth({
    online: props.online,
    snapshot: props.snapshot,
    summary: summary.value,
    relayStatus,
    updateLevel,
  }).status
})

const statusClass = computed(() => {
  if (!props.online) return 'offline'
  if (healthStatus.value === 'critical') return 'critical'
  if (healthStatus.value === 'warn') return 'warn'
  return 'online'
})

const statusLabel = computed(() => {
  if (!props.online) {
    return props.snapshot || props.machine.lastSeen
      ? t('nodePage.offline')
      : t('nodePage.waitingFirstCheckin')
  }
  return t(`nodes.health.${healthStatus.value}`)
})

const lastSeenShort = computed(() =>
  props.machine?.lastSeen ? timeAgo(props.machine.lastSeen, state.now) : t('nodePage.never'),
)

const nodePageUrl = computed(() => {
  if (!props.snapshot && !hostObj.value) return ''
  const host = hostFor(props.snapshot || { host: hostObj.value })
  return host ? `http://${host}:2468/` : ''
})
</script>

<template>
  <header class="nshell-header">
    <div class="nshell-top">
      <div class="nshell-identity">
        <div class="nshell-title-row">
          <span :class="['nshell-dot', statusClass]" aria-hidden="true" />
          <h2 class="nshell-name">{{ machine.name }}</h2>
          <span v-if="hostLabel" class="nshell-host" :title="hostLabel">{{ hostLabel }}</span>
          <span :class="['nshell-status', statusClass]">
            {{ statusLabel }}
            <small v-if="machine.lastSeen">· {{ lastSeenShort }}</small>
          </span>
        </div>
      </div>

      <div class="nshell-actions">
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
        <RouterLink :to="nodeDeployPath(machine.id)" class="primary small link-button">
          <Plus :size="13" />
          {{ t('overview.deployStack') }}
        </RouterLink>
      </div>
    </div>
  </header>

  <p v-if="error" class="banner error-banner">{{ error }}</p>
</template>
