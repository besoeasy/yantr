<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Check,
  Copy,
  ExternalLink,
  RefreshCw,
  Server,
  Terminal,
} from '@lucide/vue'
import { fingerprint } from '../lib/keys.js'
import { copyText } from '../lib/clipboard.js'
import CommandText from '../components/CommandText.vue'
import AllStacksCard from '../components/AllStacksCard.vue'
import AllContainersCard from '../components/AllContainersCard.vue'
import AllSharingCard from '../components/AllSharingCard.vue'
import AllStorageCard from '../components/AllStorageCard.vue'
import PageBack from '../components/PageBack.vue'
import { hostFor } from '../lib/stackPorts.js'
import { installCommand, isOnline, relayEmpty, state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import { timeAgo } from '../lib/time.js'

const route = useRoute()
const { t, locale } = useI18n()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const online = computed(() => (machine.value ? isOnline(machine.value) : false))

const lastSeen = computed(() =>
  machine.value?.lastSeen
    ? new Date(machine.value.lastSeen).toLocaleString(locale.value)
    : t('nodePage.never'),
)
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

const command = computed(() => installCommand())
const copied = ref(false)
const keyCopied = ref(false)
const copyTimer = ref(null)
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
  [() => machine.value?.name, () => route.meta?.title],
  ([name, title]) => {
    if (name && title) document.title = `${title} · ${name} · yantr`
  },
  { immediate: true },
)

async function copy() {
  if (await copyText(command.value)) {
    copied.value = true
    clearTimeout(copyTimer.value)
    copyTimer.value = setTimeout(() => (copied.value = false), 1500)
  }
}

async function copyKey() {
  if (!machine.value) return
  if (await copyText(machine.value.publicKey)) {
    keyCopied.value = true
    clearTimeout(keyCopyTimer.value)
    keyCopyTimer.value = setTimeout(() => (keyCopied.value = false), 1500)
  }
}

onBeforeUnmount(() => {
  clearTimeout(copyTimer.value)
  clearTimeout(keyCopyTimer.value)
})
</script>

<template>
  <div v-if="machine" class="page machine-page">
    <div class="machine-view mv">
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

      <div v-if="error || notice" class="mv-feedback">
        <p v-if="error" class="banner error-banner">{{ error }}</p>
        <p v-if="notice" class="banner notice-banner">{{ notice }}</p>
      </div>

      <section v-if="!snapshot" class="mv-card mv-connect">
        <div class="modal-title">
          <div class="tile"><Terminal :size="17" /></div>
          <div>
            <h3>{{ t('nodePage.connectTitle') }}</h3>
            <p class="muted tiny">
              {{ t('nodePage.connectSub') }}
            </p>
          </div>
        </div>
        <p class="muted">
          {{ t('nodePage.connectCopy') }}
        </p>
        <div class="cmd">
          <code><CommandText :command="command" /></code>
          <button type="button" class="ghost small" :disabled="relayEmpty" :title="relayEmpty ? t('nodePage.setRelayFirst') : t('nodePage.copyInstall')" @click="copy">
            <Check v-if="copied" :size="12" />
            <Copy v-else :size="12" />
            {{ copied ? t('nodePage.copied') : t('nodePage.copy') }}
          </button>
        </div>
        <p v-if="relayEmpty" class="banner error-banner">
          {{ t('nodePage.noRelay') }}
        </p>
        <pre class="key-block">{{ machine.publicKey }}</pre>
        <p class="muted tiny">
          {{ t('nodePage.lastSeenLabel', { time: lastSeen }) }}
          <template v-if="state.relayError"> · {{ t('nodePage.relayInline', { error: state.relayError }) }}</template>
        </p>
      </section>

      <template v-else>
        <PageBack
          v-if="route.meta?.tab && route.meta.tab !== 'overview'"
          :to="`/nodes/${machine.id}`"
          :label="t('app.backToNode')"
        />
        <AllStacksCard v-if="route.meta?.tab === 'overview'" :machine-id="machine.id" />
        <AllContainersCard v-if="route.meta?.tab === 'overview'" :machine-id="machine.id" />
        <AllSharingCard v-if="route.meta?.tab === 'overview'" :machine-id="machine.id" />
        <AllStorageCard v-if="route.meta?.tab === 'overview'" />

        <RouterView />
      </template>
    </div>
  </div>

  <div v-else class="placeholder">
    <div class="tile big"><Server :size="22" /></div>
    <h2>{{ t('nodePage.notFound') }}</h2>
    <p class="muted">{{ t('nodePage.notFoundCopy') }}</p>
    <RouterLink to="/nodes" class="ghost small link-button">{{ t('nodePage.backToNodes') }}</RouterLink>
  </div>
</template>
