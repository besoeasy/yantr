<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { RefreshCw, ShieldCheck } from '@lucide/vue'
import { hostFor } from '../lib/stackPorts.js'
import { state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import StorageBrowsersGrid from '../components/StorageBrowsersGrid.vue'

const { t } = useI18n()
const route = useRoute()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const host = computed(() => hostFor(snapshot.value))
const sessions = computed(() => snapshot.value?.browsers || [])

const { busy, error, notice, act, refresh } = useMachineOps(() => machine.value, {
  autoRefresh: false,
})

async function stopBrowse(volume) {
  if (!volume || busy.value) return
  const res = await act('volume.browse.stop', { volume })
  if (!res) return
  error.value = ''
  notice.value = t('volumes.browserStopped', { volume })
}
</script>

<template>
  <div v-if="machine && snapshot" class="node-tab vol-tab">
    <p v-if="error" class="banner error-banner">{{ error }}</p>
    <p v-if="notice" class="banner notice-banner">{{ notice }}</p>

    <section class="mv-card storage-card" :aria-label="t('volumes.browsers')">
      <div class="storage-card-top">
        <div class="mv-title-row">
          <h3 class="mv-eyebrow">{{ t('volumes.browsers') }}</h3>
          <span class="count">{{ sessions.length }}</span>
        </div>
        <div class="storage-card-actions">
          <button
            type="button"
            class="ghost small"
            :disabled="!!busy"
            @click="refresh"
          >
            <RefreshCw :size="11" :class="{ spin: busy === 'refresh' }" />
            {{ busy === 'refresh' ? t('volumes.refreshing') : t('volumes.refresh') }}
          </button>
        </div>
      </div>

      <StorageBrowsersGrid
        :sessions="sessions"
        :containers="snapshot.containers || []"
        :machine-id="machine.id"
        :host="host"
        :busy="busy"
        @stop-browse="stopBrowse"
      />

      <div class="storage-card-foot">
        <ShieldCheck :size="11" />
        <span>{{ t('volumes.footNoteBrowsers') }}</span>
      </div>
    </section>
  </div>

  <p v-else class="empty-inline">{{ t('volumes.noLiveState') }}</p>
</template>
