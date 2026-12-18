<script setup>
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ArrowDownUp,
  Container,
  Cpu,
  Gauge,
  HardDrive,
  MemoryStick,
  Microchip,
  Network,
  Server,
  Thermometer,
} from '@lucide/vue'
import { METRIC_DOMAINS } from '../lib/metricDomains.js'

const props = defineProps({
  machineId: { type: String, default: '' },
})

const route = useRoute()
const { t } = useI18n()

const ICONS = {
  cpu: Cpu,
  memory: MemoryStick,
  network: Network,
  disk: HardDrive,
  thermal: Thermometer,
  pressure: Gauge,
  gpu: Microchip,
  swap: ArrowDownUp,
  podman: Container,
  host: Server,
}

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
      <component :is="ICONS[domain.icon]" :size="12" aria-hidden="true" />
      {{ t(`metrics.${domain.id}.title`) }}
    </RouterLink>
  </nav>
</template>
