<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { Activity, Info, Terminal, X } from '@lucide/vue'
import LogsPanel from './LogsPanel.vue'
import StatsPanel from './StatsPanel.vue'
import InspectPanel from './InspectPanel.vue'
const { t } = useI18n()

defineProps({
  open: { type: Boolean, default: false },
  title: { type: String, default: '' },
  subtitle: { type: String, default: '' },
  status: { type: String, default: '' },
  tab: { type: String, default: 'logs' },
  // Logs
  logsText: { type: String, default: '' },
  logsLoading: { type: Boolean, default: false },
  logsRefreshing: { type: Boolean, default: false },
  logsError: { type: String, default: '' },
  logsLive: { type: Boolean, default: true },
  logsTimestamps: { type: Boolean, default: false },
  // Stats
  statsData: { type: Object, default: null },
  statsError: { type: String, default: '' },
  statsLoading: { type: Boolean, default: false },
  // Details
  inspectData: { type: Object, default: null },
  inspectError: { type: String, default: '' },
  inspectLoading: { type: Boolean, default: false },
})

const emit = defineEmits([
  'close',
  'select-tab',
  'refresh',
  'toggle-live',
  'toggle-timestamps',
])

const tabs = computed(() => [
  { id: 'logs', label: t('drawer.logs'), icon: Terminal },
  { id: 'stats', label: t('drawer.stats'), icon: Activity },
  { id: 'details', label: t('drawer.details'), icon: Info },
])

</script>

<template>
  <div v-if="open" class="drawer-backdrop" @click.self="emit('close')">
    <aside class="service-drawer" role="dialog" aria-modal="true" :aria-label="t('drawer.auto.d439c090')">
      <header class="drawer-head">
        <div class="drawer-title">
          <span :class="['c-dot', { off: status && status !== 'running' }]" />
          <div class="drawer-title-text">
            <strong>{{ title }}</strong>
            <span class="muted tiny">{{ subtitle }}</span>
          </div>
          <span v-if="status" :class="['pill', { ok: status === 'running' }]">{{ status }}</span>
        </div>
        <button type="button" class="icon-btn" :aria-label="t('drawer.auto.bbfa773e')" @click="emit('close')">
          <X :size="14" />
        </button>
      </header>

      <nav class="drawer-tabs" :aria-label="t('drawer.auto.c9d7ce7f')">
        <button
          v-for="t in tabs"
          :key="t.id"
          type="button"
          :class="['drawer-tab', { active: tab === t.id }]"
          :aria-selected="tab === t.id"
          role="tab"
          @click="emit('select-tab', t.id)"
        >
          <component :is="t.icon" :size="12" />
          {{ t.label }}
        </button>
      </nav>

      <div class="drawer-body">
        <LogsPanel
          v-if="tab === 'logs'"
          :target="title"
          :title="title"
          :text="logsText"
          :loading="logsLoading"
          :refreshing="logsRefreshing"
          :live="logsLive"
          :error="logsError"
          :timestamps="logsTimestamps"
          @refresh="emit('refresh')"
          @toggle-live="emit('toggle-live')"
          @toggle-timestamps="emit('toggle-timestamps')"
        />
        <StatsPanel
          v-else-if="tab === 'stats'"
          :data="statsData"
          :error="statsError"
          :loading="statsLoading"
        />
        <InspectPanel
          v-else
          :data="inspectData"
          :error="inspectError"
          :loading="inspectLoading"
        />
      </div>
    </aside>
  </div>
</template>
