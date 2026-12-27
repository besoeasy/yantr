<script setup>
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Database, Trash2 } from '@lucide/vue'
import {
  clearEventCache,
  eventCacheStats,
  flushPendingEventCacheWrites,
} from '../lib/eventCache.js'

const { t } = useI18n()
const emit = defineEmits(['changed'])
const stats = ref({ entries: 0, bytes: 0 })
const busy = ref(false)
const status = ref('')
const failed = ref(false)

function formatBytes(bytes) {
  const value = Number(bytes) || 0
  if (value < 1024) return `${value} B`
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`
  return `${(value / (1024 * 1024)).toFixed(1)} MB`
}

async function refresh() {
  stats.value = await eventCacheStats()
}

async function clearCache() {
  busy.value = true
  status.value = ''
  failed.value = false
  try {
    await flushPendingEventCacheWrites()
    await clearEventCache()
    await refresh()
    emit('changed')
    status.value = t('settings.eventCache.cleared')
  } catch {
    failed.value = true
    status.value = t('settings.eventCache.clearError')
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  void refresh()
})
</script>

<template>
  <section id="settings-event-cache" class="card settings-card cache-card">
    <div class="card-head settings-card-head">
      <div class="settings-card-title">
        <span class="tile"><Database :size="15" /></span>
        <div>
          <h3>{{ t('settings.eventCache.title') }}</h3>
          <p class="muted tiny">{{ t('settings.eventCache.subtitle') }}</p>
        </div>
      </div>
      <button type="button" class="ghost small" :disabled="busy" @click="clearCache">
        <Check v-if="status && !failed" :size="12" />
        <Trash2 v-else :size="12" />
        {{ t('settings.eventCache.clear') }}
      </button>
    </div>
    <p class="muted tiny cache-stats">
      {{ t('settings.eventCache.entries', { n: stats.entries }) }} ·
      {{ t('settings.eventCache.size', { size: formatBytes(stats.bytes) }) }}
    </p>
    <p v-if="status" :class="['tiny', failed ? 'cache-error' : 'cache-ok']" role="status">
      {{ status }}
    </p>
  </section>
</template>

<style scoped>
.cache-card {
  display: grid;
  gap: 8px;
}
.cache-stats {
  margin: 0;
}
.cache-ok {
  color: var(--ok);
  margin: 0;
}
.cache-error {
  color: var(--danger);
  margin: 0;
}
</style>
