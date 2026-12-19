<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Copy, ExternalLink, RefreshCw, Server } from '@lucide/vue'
import { fingerprint } from '../lib/keys.js'
import { copyText } from '../lib/clipboard.js'
import { hostFor } from '../lib/stackPorts.js'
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

const lastSeenShort = computed(() =>
  props.machine?.lastSeen ? timeAgo(props.machine.lastSeen, state.now) : t('nodePage.never'),
)
const rememberedHost = computed(
  () => props.snapshot?.host || props.machine?.summary?.host || null,
)
const nodePageUrl = computed(() => {
  if (!props.snapshot && !rememberedHost.value) return ''
  const host = hostFor(props.snapshot || { host: rememberedHost.value })
  return host ? `http://${host}:2468/` : ''
})

const keyCopied = ref(false)
let keyCopyTimer = null

async function copyKey() {
  if (await copyText(props.machine.publicKey)) {
    keyCopied.value = true
    clearTimeout(keyCopyTimer)
    keyCopyTimer = setTimeout(() => (keyCopied.value = false), 1500)
  }
}

onBeforeUnmount(() => {
  clearTimeout(keyCopyTimer)
})
</script>

<template>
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
  <p v-if="error" class="banner error-banner">{{ error }}</p>
</template>
