<script setup>
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Copy, ExternalLink, LoaderCircle, Lock, Unlock } from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { browserUrl } from '../lib/volumes.js'

const { t } = useI18n()

const props = defineProps({
  sessions: { type: Array, default: () => [] },
  host: { type: String, default: '' },
  busy: { type: String, default: '' },
})

const emit = defineEmits(['stop-browse'])

const copied = ref('')
let copyTimer = null

function browserAuthText(b) {
  if (!b) return ''
  return b.auth
    ? t('volumes.signInUser', { user: b.username || t('volumes.userFallback') })
    : t('volumes.noSignIn')
}

async function copyLink(browser) {
  const url = browserUrl(props.host, browser.port)
  if (!url) return
  if (await copyText(url)) {
    copied.value = browser.volume
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => (copied.value = ''), 1500)
  }
}

onBeforeUnmount(() => clearTimeout(copyTimer))
</script>

<template>
  <div v-if="!sessions.length" class="empty-inline storage-empty">
    {{ t('volumes.noSessions') }}
  </div>
  <div v-else class="vol-session-grid storage-browser-grid">
    <article v-for="b in sessions" :key="b.volume" class="vol-session">
      <div class="vol-session-info">
        <strong class="mono" :title="b.volume">{{ b.volume }}</strong>
        <div class="vol-session-meta">
          <span :class="['vol-badge', b.auth ? 'is-auth' : 'is-open']">
            <Lock v-if="b.auth" :size="10" />
            <Unlock v-else :size="10" />
            {{ browserAuthText(b) }}
          </span>
          <span class="muted tiny">{{ host }}:{{ b.port }}</span>
        </div>
      </div>
      <div class="vol-session-actions">
        <a
          v-if="browserUrl(host, b.port)"
          class="primary small"
          :href="browserUrl(host, b.port)"
          target="_blank"
          rel="noopener noreferrer"
        >
          <ExternalLink :size="11" />
          {{ t('volumes.open') }}
        </a>
        <button
          type="button"
          class="icon-btn"
          :title="t('volumes.copyLink')"
          :aria-label="t('volumes.copyLinkForAria', { volume: b.volume })"
          @click="copyLink(b)"
        >
          <Check v-if="copied === b.volume" :size="12" />
          <Copy v-else :size="12" />
        </button>
        <button
          type="button"
          class="ghost small danger"
          :disabled="busy === 'volume.browse.stop'"
          @click="emit('stop-browse', b.volume)"
        >
          <LoaderCircle
            v-if="busy === 'volume.browse.stop'"
            :size="11"
            class="spin"
          />
          {{ t('volumes.stop') }}
        </button>
      </div>
    </article>
  </div>
</template>
