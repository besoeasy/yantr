<script setup>
import { onBeforeUnmount, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Check, Copy } from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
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

async function copyCommand() {
  if (await copyText(installCommand())) {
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
      <p class="muted">{{ t('app.installCopy') }}</p>

      <div class="cmd">
        <code>{{ installCommand() }}</code>
        <button
          type="button"
          class="ghost small"
          :disabled="relayEmpty"
          :title="relayEmpty ? t('app.setRelayFirst') : t('app.copyInstallCommand')"
          @click="copyCommand"
        >
          <Check v-if="copied" :size="12" />
          <Copy v-else :size="12" />
          {{ copied ? t('app.copied') : t('app.copy') }}
        </button>
      </div>
      <p v-if="relayEmpty" class="banner error-banner">
        {{ t('app.noRelayBanner') }}
      </p>

      <div class="modal-note">
        <span class="muted">{{ t('app.panelFingerprint') }}</span>
        <code>{{ fingerprint(state.identity.publicHex) }}</code>
      </div>

      <div v-if="state.ignored.length" class="ignored-nodes">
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
