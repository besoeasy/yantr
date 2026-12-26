<script setup>
import { RouterLink } from 'vue-router'
import { Check, Copy, ExternalLink, Globe, Terminal } from '@lucide/vue'
import { portKey } from '../lib/access.js'
import { stackPath } from '../lib/routes.js'
import { useI18n } from 'vue-i18n'

defineProps({
  row: { type: Object, required: true },
  machineId: { type: String, required: true },
  highlighted: { type: Boolean, default: false },
  busy: { type: String, default: '' },
  copiedUrl: { type: String, default: '' },
  logsOpen: { type: Boolean, default: false },
  chosenPort: { type: Object, default: null },
  canShare: { type: Boolean, default: false },
  shareTitle: { type: String, default: '' },
})

const emit = defineEmits(['share', 'unshare', 'toggle-logs', 'copy-url', 'select-port'])
const { t } = useI18n()

function statusPill(row) {
  switch (row.status) {
    case 'active':
      return { label: t('access.statusShared'), ok: true }
    case 'starting':
      return { label: t('access.statusStarting'), ok: false }
    case 'expired':
      return { label: t('access.statusExpired'), ok: false }
    case 'error':
      return {
        label: row.retry ? t('access.statusRetrying') : t('access.statusError'),
        ok: false,
      }
    default:
      return { label: row.stack.status, ok: row.stack.status === 'running' }
  }
}

function showLines(row, logsOpen) {
  if (!row.proxy || !row.lines.length) return false
  return row.status === 'starting' || row.status === 'error' || logsOpen
}
</script>

<template>
  <article
    :data-stack-row="row.stack.id"
    class="port-row"
    :class="{ openable: row.status === 'active', 'is-focused': highlighted }"
  >
    <div class="tile"><Globe :size="15" /></div>
    <div class="port-info">
      <div class="stack-title">
        <RouterLink
          class="stack-name-link"
          :to="stackPath(machineId, row.stack.id)"
          :title="t('access.openStack', { name: row.stack.metadata.name })"
        >
          <strong>{{ row.stack.metadata.name }}</strong>
        </RouterLink>
        <span class="pill">{{ row.stack.status }}</span>
        <span :class="['pill', { ok: statusPill(row).ok }]">{{ statusPill(row).label }}</span>
        <span v-if="row.proxy" class="chip">
          {{ row.proxy.service }} :{{ row.proxy.container_port }}
        </span>
        <span v-if="row.proxy" class="chip">
          {{ row.proxy.mode === 'named' ? t('access.modeNamed') : t('access.modeQuick') }}
        </span>
      </div>

      <template v-if="row.proxy && row.status === 'active'">
        <a class="port-url" :href="row.proxy.public_url" target="_blank" rel="noopener noreferrer">
          {{ row.proxy.public_url }}
        </a>
        <p class="muted tiny">
          <template v-if="row.proxy.mode === 'named'">{{ t('access.activeNamed') }}</template>
          <template v-else>{{ t('access.activeQuick') }}</template>
          <template v-if="row.remaining"> · {{ t('access.stopsIn', { remaining: row.remaining }) }}</template>
        </p>
        <button
          v-if="row.lines.length"
          type="button"
          class="ghost small tunnel-logs-btn"
          @click="emit('toggle-logs')"
        >
          <Terminal :size="12" />
          {{ logsOpen ? t('access.hideTunnelLogs') : t('access.tunnelLogs') }}
        </button>
      </template>
      <template v-else-if="row.proxy && row.status === 'starting'">
        <p class="muted tiny">
          {{ row.proxy.mode === 'named' ? t('access.connectingNamed') : t('access.startingTunnel') }}
        </p>
      </template>
      <template v-else-if="row.proxy && row.status === 'expired'">
        <p class="muted tiny">{{ t('access.expiredMessage') }}</p>
      </template>
      <template v-else-if="row.proxy && row.status === 'error'">
        <p class="muted tiny">{{ row.proxy.error || t('access.tunnelFailed') }}</p>
        <p v-if="row.retry" class="muted tiny">{{ t('access.retryMessage', { retry: row.retry }) }}</p>
      </template>
      <p v-else class="muted tiny">
        <template v-if="row.ports.length">{{ t('access.notSharedDirect') }}</template>
        <template v-else>{{ t('access.noShareablePort') }}</template>
      </p>
      <pre v-if="showLines(row, logsOpen)" class="logs tunnel-log">{{ row.lines.join('\n') }}</pre>
    </div>

    <div class="port-actions access-row-actions">
      <template v-if="row.proxy">
        <a
          v-if="row.status === 'active'"
          class="primary small port-open"
          :href="row.proxy.public_url"
          target="_blank"
          rel="noopener noreferrer"
        >
          <ExternalLink :size="12" />
          {{ t('access.open') }}
        </a>
        <button
          v-if="row.status === 'active'"
          type="button"
          class="icon-btn"
          :title="t('access.copyPublicLink')"
          :aria-label="t('access.copyPublicLink')"
          @click="emit('copy-url', row.proxy.public_url)"
        >
          <Check v-if="copiedUrl === row.proxy.public_url" :size="12" />
          <Copy v-else :size="12" />
        </button>
        <button
          v-if="row.status === 'expired' || row.status === 'error'"
          type="button"
          class="primary small"
          :disabled="!canShare"
          :title="shareTitle"
          @click="emit('share')"
        >
          {{ busy === 'proxy.set' ? t('access.sharingBusy') : t('access.shareAgain') }}
        </button>
        <button type="button" class="ghost small danger" :disabled="!!busy" @click="emit('unshare')">
          {{ busy === 'proxy.remove' ? t('access.stopping') : t('access.stopSharing') }}
        </button>
      </template>
      <template v-else>
        <select
          v-if="row.ports.length > 1"
          class="access-select"
          :value="portKey(chosenPort)"
          :aria-label="t('access.webPortToShare')"
          @change="emit('select-port', $event.target.value)"
        >
          <option v-for="p in row.ports" :key="portKey(p)" :value="portKey(p)">
            {{ p.label }} · :{{ p.containerPort }}
          </option>
        </select>
        <button
          v-if="row.ports.length"
          type="button"
          class="primary small"
          :disabled="!canShare"
          :title="shareTitle"
          @click="emit('share')"
        >
          {{ busy === 'proxy.set' ? t('access.sharingBusy') : t('access.shareViaTunnel') }}
        </button>
      </template>
    </div>
  </article>
</template>
