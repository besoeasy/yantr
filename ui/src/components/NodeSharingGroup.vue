<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, Check, Copy, ExternalLink, Globe, Server } from '@lucide/vue'
import { useMachineOps } from '../composables/useMachineOps.js'
import { isOnline } from '../composables/useDashboard.js'
import { copyText } from '../lib/clipboard.js'
import { stackPath } from '../lib/stacks.js'
import { effectiveTunnelStatus, remainingLabel, retryLabel } from '../lib/access.js'

const props = defineProps({
  machine: { type: Object, required: true },
  snapshot: { type: Object, required: true },
  now: { type: Number, default: () => Date.now() },
})

const { t } = useI18n()
const { busy, error, notice, act } = useMachineOps(() => props.machine, {
  autoRefresh: false,
})

const rows = computed(() =>
  (props.snapshot.stacks || [])
    .filter((stack) => stack.proxy)
    .map((stack) => {
      const proxy = stack.proxy
      const status = effectiveTunnelStatus(proxy, props.now)
      return {
        stack,
        proxy,
        status,
        remaining: remainingLabel(proxy, props.now),
        retry: retryLabel(proxy, props.now),
      }
    }),
)

const online = computed(() => isOnline(props.machine))

const copiedUrl = ref('')
let copyTimer = null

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

async function stopShare(row) {
  const res = await act('proxy.remove', { id: row.stack.id })
  if (res) notice.value = t('access.unshareNotice', { name: row.stack.metadata.name })
}

async function copyUrl(url) {
  if (!(await copyText(url))) return
  copiedUrl.value = url
  clearTimeout(copyTimer)
  copyTimer = setTimeout(() => {
    if (copiedUrl.value === url) copiedUrl.value = ''
  }, 1500)
}

onBeforeUnmount(() => clearTimeout(copyTimer))
</script>

<template>
  <section class="allnodes-node allsharing-node">
    <header class="mv-sec-head allnodes-node-head">
      <div class="allnodes-node-id">
        <span class="tile allnodes-node-tile" aria-hidden="true"><Server :size="15" /></span>
        <div class="allnodes-node-copy">
          <div class="allnodes-node-title">
            <RouterLink :to="`/nodes/${machine.id}`" class="allnodes-node-name">
              {{ machine.name }}
            </RouterLink>
            <span :class="['status', { off: !online }]">
              <span :class="online ? 'dot-live' : 'dot-idle'" />
              {{ online ? t('nodePage.online') : t('nodePage.offline') }}
            </span>
          </div>
          <span class="allnodes-node-meta">
            {{ t('allSharing.linkCount', { count: rows.length }, rows.length) }}
          </span>
        </div>
      </div>
      <RouterLink :to="`/nodes/${machine.id}/sharing`" class="ghost small allnodes-open-node">
        {{ t('access.sharingSettings') }}
        <ArrowUpRight :size="12" />
      </RouterLink>
    </header>

    <p v-if="error" class="banner error-banner">{{ error }}</p>
    <p v-if="notice" class="banner notice-banner">{{ notice }}</p>

    <div class="port-list">
      <article
        v-for="row in rows"
        :key="row.stack.id"
        class="port-row"
        :class="{ openable: row.status === 'active' }"
      >
        <div class="tile"><Globe :size="15" /></div>
        <div class="port-info">
          <div class="stack-title">
            <RouterLink
              class="stack-name-link"
              :to="stackPath(row.stack.id)"
              :title="t('access.openStack', { name: row.stack.metadata.name })"
            >
              <strong>{{ row.stack.metadata.name }}</strong>
            </RouterLink>
            <span class="pill">{{ row.stack.status }}</span>
            <span :class="['pill', { ok: statusPill(row).ok }]">{{ statusPill(row).label }}</span>
            <span class="chip">{{ row.proxy.service }} :{{ row.proxy.container_port }}</span>
            <span class="chip">
              {{ row.proxy.mode === 'named' ? t('access.modeNamed') : t('access.modeQuick') }}
            </span>
            <span v-if="row.remaining && row.status === 'active'" class="chip">
              {{ row.remaining }}
            </span>
          </div>

          <template v-if="row.status === 'active'">
            <a
              class="port-url"
              :href="row.proxy.public_url"
              target="_blank"
              rel="noopener noreferrer"
            >
              {{ row.proxy.public_url }}
            </a>
            <p class="muted tiny">
              <template v-if="row.proxy.mode === 'named'">
                {{ t('access.activeNamed') }}
              </template>
              <template v-else>{{ t('access.activeQuick') }}</template>
            </p>
          </template>
          <p v-else-if="row.status === 'starting'" class="muted tiny">
            {{ row.proxy.mode === 'named' ? t('access.connectingNamed') : t('access.startingTunnel') }}
          </p>
          <p v-else-if="row.status === 'expired'" class="muted tiny">
            {{ t('access.expiredMessage') }}
          </p>
          <p v-else-if="row.status === 'error'" class="muted tiny">
            {{ row.proxy.error || t('access.tunnelFailed') }}
            <template v-if="row.retry"> · {{ t('access.retryMessage', { retry: row.retry }) }}</template>
          </p>
        </div>

        <div class="port-actions access-row-actions">
          <template v-if="row.status === 'active'">
            <a
              class="primary small port-open"
              :href="row.proxy.public_url"
              target="_blank"
              rel="noopener noreferrer"
            >
              <ExternalLink :size="12" />
              {{ t('access.open') }}
            </a>
            <button
              type="button"
              class="icon-btn"
              :title="t('access.copyPublicLink')"
              :aria-label="t('access.copyPublicLink')"
              @click="copyUrl(row.proxy.public_url)"
            >
              <Check v-if="copiedUrl === row.proxy.public_url" :size="12" />
              <Copy v-else :size="12" />
            </button>
          </template>
          <button
            type="button"
            class="ghost small danger"
            :disabled="!!busy"
            @click="stopShare(row)"
          >
            {{ busy === 'proxy.remove' ? t('access.stopping') : t('access.stopSharing') }}
          </button>
        </div>
      </article>
    </div>
  </section>
</template>
