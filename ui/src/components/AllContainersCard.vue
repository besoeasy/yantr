<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Boxes } from '@lucide/vue'
import { state, summaryFor } from '../composables/useDashboard.js'

const { t } = useI18n()

const props = defineProps({
  machineId: { type: String, default: '' },
})

const totals = computed(() => {
  if (props.machineId) {
    const machine = state.machines.find((m) => m.id === props.machineId)
    if (!machine) return { containers: 0, nodes: 0 }
    const snapshot = state.snapshots[machine.publicKey]
    const count = snapshot
      ? (snapshot.containers || []).length
      : Math.max(0, Number(summaryFor(machine)?.containers) || 0)
    return { containers: count, nodes: count ? 1 : 0 }
  }
  let containers = 0
  let nodes = 0
  for (const machine of state.machines) {
    const snapshot = state.snapshots[machine.publicKey]
    const count = snapshot
      ? (snapshot.containers || []).length
      : Math.max(0, Number(summaryFor(machine)?.containers) || 0)
    if (count > 0) {
      containers += count
      nodes += 1
    }
  }
  return { containers, nodes }
})

const target = computed(() =>
  props.machineId ? `/nodes/${props.machineId}/containers` : '/nodes',
)

const subtitle = computed(() => {
  if (props.machineId) return t('shortcuts.containersSub')
  if (!totals.value.containers) return t('allContainers.emptyHint')
  return t('allContainers.summary', totals.value, totals.value.containers)
})
</script>

<template>
  <RouterLink :to="target" class="mv-viewall-card">
    <span class="mv-viewall-top">
      <span class="tile mv-viewall-tile" aria-hidden="true"><Boxes :size="16" /></span>
      <ArrowRight :size="14" class="mv-viewall-arrow" aria-hidden="true" />
    </span>
    <span class="mv-viewall-label">{{ t('allContainers.title') }}</span>
    <span class="mv-viewall-value mv-num">{{ totals.containers }}</span>
    <span class="mv-viewall-sub">{{ subtitle }}</span>
  </RouterLink>
</template>
