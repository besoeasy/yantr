<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Clock } from '@lucide/vue'
import { nodePath } from '../lib/routes.js'
import FleetNodeMenu from './FleetNodeMenu.vue'

const props = defineProps({
  entry: { type: Object, required: true },
})

const emit = defineEmits(['open', 'remove'])
const { t } = useI18n()

const machine = computed(() => props.entry.machine)

const metaLine = computed(() => {
  const parts = []
  if (props.entry.ip) parts.push(props.entry.ip)
  if (props.entry.capacity?.length) parts.push(props.entry.capacity.join(' · '))
  if (props.entry.stat?.stacks) parts.push(t('nodes.kpiStacksCount', { n: props.entry.stat.stacks }))
  return parts.join(' · ')
})
</script>

<template>
  <RouterLink :to="nodePath(machine.id)" class="fleet-offline-bar">
    <span class="fcard-dot offline" aria-hidden="true" />
    <span class="fleet-offline-name mono">{{ machine.name }}</span>
    <span v-if="metaLine" class="fleet-offline-meta">{{ metaLine }}</span>
    <span class="fleet-offline-seen">
      <Clock :size="11" aria-hidden="true" />
      {{ t('nodes.lastSnapshot', { age: entry.lastSeenLabel }) }}
    </span>
    <span class="fcard-status-pill offline">{{ t('nodes.health.offline') }}</span>
    <FleetNodeMenu
      :machine="machine"
      :ip="entry.ip"
      @open="emit('open', $event)"
      @remove="emit('remove', $event)"
    />
  </RouterLink>
</template>
