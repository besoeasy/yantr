<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Check, ChevronRight, Copy } from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { highlightCommand } from '../lib/command.js'
import { formatLatency, latencyTone } from '../lib/latency.js'
import { parseRelays } from '../lib/rabta.js'
import { timeAgo } from '../lib/time.js'
import {
  fingerprint,
  installCommand,
  relayEmpty,
  restoreMachine,
  state,
} from '../composables/useDashboard.js'

const { t } = useI18n()
const copied = ref(false)
let copyTimer = null

const command = computed(() => installCommand())
const commandParts = computed(() => highlightCommand(command.value))
const relayHost = computed(
  () => (parseRelays(state.relay)[0] || t('nodes.relayFallback')).replace(/^https?:\/\//, ''),
)
const relayTone = computed(() =>
  state.relayConnected ? latencyTone(state.relayLatencyMs) : state.relayError ? 'err' : 'none',
)
const relayPill = computed(() => {
  if (!state.relayConnected) return t('app.relayWaiting')
  if (Number.isFinite(state.relayLatencyMs)) {
    return `${relayHost.value} · ${formatLatency(state.relayLatencyMs)}`
  }
  return relayHost.value
})
const relayPillTitle = computed(() => {
  if (state.relayError) return t('app.relayError', { error: state.relayError })
  if (state.relayConnected && Number.isFinite(state.relayLatencyMs)) {
    return t('app.relayConnectedLatency', { latency: formatLatency(state.relayLatencyMs) })
  }
  return state.relayConnected ? t('app.relayMeasuringLatency') : t('app.relayWaiting')
})

async function copyCommand() {
  if (await copyText(command.value)) {
    copied.value = true
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => (copied.value = false), 1500)
  }
}

onBeforeUnmount(() => clearTimeout(copyTimer))
</script>

<template>
  <div class="page install-node-page">
    <div class="page-head">
      <div>
        <h2>{{ t('app.installNode') }}</h2>
        <p class="page-sub">{{ t('app.installNodeSub') }}</p>
      </div>
      <RouterLink to="/nodes" class="ghost small link-button">
        <ArrowLeft :size="12" />
        {{ t('app.backToNodes') }}
      </RouterLink>
    </div>

    <section class="card install-node-card">
      <div class="install-card-top">
        <span class="install-label">{{ t('app.installCommandLabel') }}</span>
        <span class="install-note">{{ t('app.installIncludes') }}</span>
      </div>

      <div class="install-command">
        <code
          ><template v-for="(part, index) in commandParts" :key="index"
            ><span :class="`tok-${part.kind}`">{{ part.text }}</span></template
          ></code
        >
        <button
          type="button"
          :class="['install-copy', { done: copied }]"
          :disabled="relayEmpty"
          :title="relayEmpty ? t('app.setRelayFirst') : t('app.copyInstallCommand')"
          @click="copyCommand"
        >
          <Check v-if="copied" :size="11" />
          <Copy v-else :size="11" />
          {{ copied ? t('app.copied') : t('app.copy') }}
        </button>
      </div>

      <p v-if="relayEmpty" class="banner error-banner">
        {{ t('app.noRelayBanner') }}
      </p>

      <div class="install-flow">
        <span class="flow-step">
          <span class="flow-n">1</span>
          {{ t('app.installStepRun') }}
        </span>
        <ChevronRight :size="12" class="flow-sep" />
        <span class="flow-step">
          <span class="flow-n">2</span>
          {{ t('app.installStepKey') }}
        </span>
        <ChevronRight :size="12" class="flow-sep" />
        <span class="flow-step">
          <span class="flow-n">3</span>
          {{ t('app.installStepCheckin') }}
        </span>
      </div>

      <div class="install-foot">
        <div class="install-fingerprint">
          <span>{{ t('app.panelFingerprint') }}</span>
          <code>{{ fingerprint(state.identity.publicHex) }}</code>
        </div>
        <span
          :class="['install-relay-pill', `tone-${relayTone}`]"
          :title="relayPillTitle"
        >
          <i />
          {{ relayPill }}
        </span>
      </div>

      <div v-if="state.ignored.length" class="install-ignored">
        <h3>{{ t('app.hiddenNodes') }}</h3>
        <ul class="ignored-list">
          <li v-for="entry in state.ignored" :key="entry.key">
            <div class="ignored-node">
              <strong>{{ entry.name || fingerprint(entry.key) }}</strong>
              <span class="muted tiny">
                <code :title="entry.key">{{ fingerprint(entry.key) }}</code>
                <template v-if="entry.lastSeen">
                  · {{ t('app.lastSeen', { time: timeAgo(entry.lastSeen, state.now) }) }}
                </template>
              </span>
            </div>
            <button
              type="button"
              class="ghost small"
              @click="restoreMachine(entry.key)"
            >
              {{ t('app.restore') }}
            </button>
          </li>
        </ul>
      </div>
    </section>
  </div>
</template>
