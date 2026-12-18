<script setup>
import { useI18n } from 'vue-i18n'
import { Info, X } from '@lucide/vue'
import InspectPanel from './InspectPanel.vue'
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
    <div class="modal inspect-modal" role="dialog" aria-modal="true" aria-labelledby="inspect-modal-title">
      <div class="modal-head">
        <div class="modal-title">
          <div class="tile"><Info :size="17" /></div>
          <div>
            <h2 id="inspect-modal-title">{{ t('inspect.auto.3d849ee8') }}</h2>
            <p class="muted tiny">{{ title }}</p>
          </div>
        </div>
        <button type="button" class="icon-btn" :aria-label="t('inspect.auto.bbfa773e')" @click="emit('close')">
          <X :size="14" />
        </button>
      </div>

      <InspectPanel :data="data" :error="error" :loading="loading" />
    </div>
  </div>
</template>
