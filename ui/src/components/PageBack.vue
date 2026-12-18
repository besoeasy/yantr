<script setup>
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft } from '@lucide/vue'

defineProps({
  to: { type: [String, Object], required: true },
  label: { type: String, default: '' },
})

const { t } = useI18n()
</script>

<template>
  <div class="page-back">
    <RouterLink :to="to" class="ghost small page-back-link">
      <ArrowLeft :size="12" />
      {{ label || t('app.backToNodes') }}
    </RouterLink>
  </div>
</template>
