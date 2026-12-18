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
  <RouterLink :to="target" class="mv-viewall-card mv-viewall-deploy">
    <span class="mv-viewall-top">
      <span class="tile mv-viewall-tile" aria-hidden="true"><Plus :size="18" /></span>
      <span class="mv-viewall-go" aria-hidden="true"><ArrowRight :size="15" /></span>
    </span>
    <span class="mv-viewall-deploy-copy">
      <strong>{{ t('shortcuts.deployTitle') }}</strong>
      <span class="mv-viewall-sub">{{ t('shortcuts.deploySub') }}</span>
    </span>
  </RouterLink>
</template>
