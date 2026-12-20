<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Check, Copy, ExternalLink, LoaderCircle, Lock, Unlock } from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { containerPath } from '../lib/stacks.js'
import { browserUrl } from '../lib/volumes.js'

const { t } = useI18n()

const props = defineProps({
  sessions: { type: Array, default: () => [] },
  containers: { type: Array, default: () => [] },
  machineId: { type: String, default: '' },
  host: { type: String, default: '' },
  busy: { type: String, default: '' },
})

const emit = defineEmits(['stop-browse'])

const copied = ref('')
let copyTimer = null

const containerById = computed(() => {
  const out = {}
  for (const c of props.containers) {
    if (c?.id) out[c.id] = c
  }
  return out
})

const containerByName = computed(() => {
  const out = {}
  for (const c of props.containers) {
    if (!c?.id || !c?.name) continue
    out[c.name] = c
    out[c.name.replace(/^\//, '')] = c
  }
  return out
})

function parentContainer(b) {
  if (!b) return null
  if (b.container_id) {
    const live = containerById.value[b.container_id]
    if (live) return { id: live.id, name: live.name || b.container_name || live.id.slice(0, 12), live: true }
    if (b.container_name) {
      const byName = containerByName.value[b.container_name]
      if (byName) return { id: byName.id, name: byName.name, live: true }
    }
    return {
      id: b.container_id,
      name: b.container_name || b.container_id.slice(0, 12),
      live: false,
    }
  }
  if (b.container_name) {
    const byName = containerByName.value[b.container_name]
    if (byName) return { id: byName.id, name: byName.name, live: true }
    return { id: '', name: b.container_name, live: false }
  }
  return null
}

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
  <div v-else class="mv-table-wrap storage-table-wrap">
    <table class="mv-table storage-table">
      <thead>
        <tr>
          <th>{{ t('volumes.colVolume') }}</th>
          <th>{{ t('machine.auto.e6443af9') }}</th>
          <th>{{ t('volumes.colState') }}</th>
          <th class="mv-num">{{ t('ports.auto.c3d3f941') }}</th>
          <th class="mv-num">{{ t('volumes.colActions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="b in sessions" :key="b.volume">
          <td class="storage-res-cell" :title="b.volume">
            <div class="storage-res-name mono">{{ b.volume }}</div>
          </td>
          <td class="storage-res-cell">
            <template v-if="parentContainer(b)">
              <RouterLink
                v-if="machineId && parentContainer(b).id && parentContainer(b).live"
                :to="containerPath(machineId, parentContainer(b).id)"
                class="storage-container-link"
                :title="parentContainer(b).name"
              >
                {{ parentContainer(b).name }}
              </RouterLink>
              <span v-else class="muted" :title="parentContainer(b).name">
                {{ parentContainer(b).name }}
              </span>
            </template>
            <span v-else class="muted">—</span>
          </td>
          <td>
            <span :class="['vol-badge', b.auth ? 'is-auth' : 'is-open']">
              <Lock v-if="b.auth" :size="10" />
              <Unlock v-else :size="10" />
              {{ browserAuthText(b) }}
            </span>
          </td>
          <td class="mv-num mono">
            {{ host }}:{{ b.port }}
          </td>
          <td class="mv-num">
            <div class="vol-row-actions">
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
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
