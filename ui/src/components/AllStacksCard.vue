<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Layers } from '@lucide/vue'
import { state, summaryFor } from '../composables/useDashboard.js'

const { t } = useI18n()

const props = defineProps({
  machineId: { type: String, default: '' },
})

const totals = computed(() => {
  if (props.machineId) {
    const machine = state.machines.find((m) => m.id === props.machineId)
    if (!machine) return { stacks: 0, nodes: 0 }
    const snapshot = state.snapshots[machine.publicKey]
    const count = snapshot
      ? (snapshot.stacks || []).length
      : Math.max(0, Number(summaryFor(machine)?.stacks) || 0)
    return { stacks: count, nodes: count ? 1 : 0 }
  }
  let stacks = 0
  let nodes = 0
  for (const machine of state.machines) {
    const snapshot = state.snapshots[machine.publicKey]
    const count = snapshot
      ? (snapshot.stacks || []).length
      : Math.max(0, Number(summaryFor(machine)?.stacks) || 0)
    if (count > 0) {
      stacks += count
      nodes += 1
    }
  }
  return { stacks, nodes }
})

const target = computed(() =>
  props.machineId ? `/nodes/${props.machineId}/stacks` : '/stacks',
)

const subtitle = computed(() => {
  if (!totals.value.stacks) return t('allStacks.emptyHint')
  if (props.machineId) {
    return t('allStacks.stackCount', { count: totals.value.stacks }, totals.value.stacks)
  }
  return t('allStacks.summary', totals.value, totals.value.stacks)
})
</script>

<template>
  <RouterLink :to="target" class="mv-viewall-card">
    <span class="tile mv-viewall-tile" aria-hidden="true"><Layers :size="16" /></span>
    <span class="mv-viewall-copy">
      <strong>{{ t('allStacks.viewAll') }}</strong>
      <span class="mv-viewall-sub">{{ subtitle }}</span>
    </span>
    <span class="mv-viewall-count mv-num">{{ totals.stacks }}</span>
    <ArrowRight :size="14" class="mv-viewall-arrow" aria-hidden="true" />
  </RouterLink>
</template>
