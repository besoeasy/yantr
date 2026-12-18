<script setup>
import { useI18n } from 'vue-i18n'
import { Activity, X } from '@lucide/vue'
import StatsPanel from './StatsPanel.vue'
const { t } = useI18n()

defineProps({
  open: { type: Boolean, default: false },
  title: { type: String, default: '' },
  data: { type: Object, default: null },
  error: { type: String, default: '' },
  loading: { type: Boolean, default: false },
})

const emit = defineEmits(['close'])

</script>

<template>
  <div v-if="open" class="modal-backdrop" @click.self="emit('close')">
    <div class="modal">
      <div class="modal-head">
        <div class="modal-title">
          <div class="tile"><Activity :size="17" /></div>
          <div>
            <h2>{{ t('stats.auto.be763e9a') }}</h2>
            <p class="muted tiny">{{ title }}</p>
          </div>
        </div>
        <button type="button" class="icon-btn" :aria-label="t('stats.auto.bbfa773e')" @click="emit('close')">
          <X :size="14" />
        </button>
      </div>
      <StatsPanel :data="data" :error="error" :loading="loading" />
    </div>
  </div>
</template>
