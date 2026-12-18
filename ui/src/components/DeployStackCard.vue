<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Plus } from '@lucide/vue'

const props = defineProps({
  machineId: { type: String, default: '' },
})

const { t } = useI18n()

const target = computed(() =>
  props.machineId ? `/nodes/${props.machineId}/deploy` : '/nodes',
)
</script>

<template>
  <RouterLink :to="target" class="mv-viewall-card mv-viewall-card-primary">
    <span class="tile mv-viewall-tile" aria-hidden="true"><Plus :size="16" /></span>
    <span class="mv-viewall-copy">
      <strong>{{ t('nodePage.deployStack') }}</strong>
      <span class="mv-viewall-sub">{{ t('nodePage.deployTitle') }}</span>
    </span>
    <ArrowRight :size="14" class="mv-viewall-arrow" aria-hidden="true" />
  </RouterLink>
</template>
