<script setup>
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { METRIC_DOMAINS } from '../lib/metricDomains.js'
import { METRIC_ICONS } from '../lib/metricIcons.js'

const props = defineProps({
  machineId: { type: String, default: '' },
})

const route = useRoute()
const { t } = useI18n()

const id = computed(() => props.machineId || String(route.params.id || ''))
</script>

<template>
  <nav class="mv-metrics-nav" :aria-label="t('metrics.nav')">
    <RouterLink
      v-for="domain in METRIC_DOMAINS"
      :key="domain.id"
      :to="`/nodes/${id}/metrics/${domain.id}`"
      class="mv-metrics-chip"
    >
      <component :is="METRIC_ICONS[domain.icon]" :size="12" aria-hidden="true" />
      {{ t(`metrics.${domain.id}.title`) }}
    </RouterLink>
  </nav>
</template>
