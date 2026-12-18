<script setup>
import { useI18n } from 'vue-i18n'
import { Terminal, X } from '@lucide/vue'
import LogsPanel from './LogsPanel.vue'
const { t } = useI18n()

defineProps({
  open: { type: Boolean, default: false },
  title: { type: String, default: '' },
  text: { type: String, default: '' },
  loading: { type: Boolean, default: false },
  refreshing: { type: Boolean, default: false },
  live: { type: Boolean, default: true },
  error: { type: String, default: '' },
  timestamps: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'refresh', 'toggle-live', 'toggle-timestamps'])

</script>

<template>
  <div v-if="open" class="modal-backdrop" @click.self="emit('close')">
    <div class="modal logs-modal">
      <div class="modal-head">
        <div class="modal-title">
          <div class="tile"><Terminal :size="17" /></div>
          <div>
            <h2>{{ t('logs.auto.126dd3b7') }}</h2>
            <p class="muted tiny">{{ title }}</p>
          </div>
        </div>
        <button type="button" class="icon-btn" :aria-label="t('logs.auto.bbfa773e')" @click="emit('close')">
          <X :size="14" />
        </button>
      </div>

      <LogsPanel
        :target="title"
        :title="title"
        :text="text"
        :loading="loading"
        :refreshing="refreshing"
        :live="live"
        :error="error"
        :timestamps="timestamps"
        @refresh="emit('refresh')"
        @toggle-live="emit('toggle-live')"
        @toggle-timestamps="emit('toggle-timestamps')"
      />
    </div>
  </div>
</template>
