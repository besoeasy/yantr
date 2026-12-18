<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Layers } from '@lucide/vue'
import { state, summaryFor } from '../composables/useDashboard.js'

const { t } = useI18n()

const totals = computed(() => {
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

const subtitle = computed(() =>
  totals.value.stacks
    ? t('allStacks.summary', totals.value, totals.value.stacks)
    : t('allStacks.emptyHint'),
)
</script>

<template>
  <RouterLink to="/stacks" class="mv-allstacks-card">
    <span class="tile mv-allstacks-tile" aria-hidden="true"><Layers :size="16" /></span>
    <span class="mv-allstacks-copy">
      <strong>{{ t('allStacks.viewAll') }}</strong>
      <span class="mv-allstacks-sub">{{ subtitle }}</span>
    </span>
    <span class="mv-allstacks-count mv-num">{{ totals.stacks }}</span>
    <ArrowRight :size="14" class="mv-allstacks-arrow" aria-hidden="true" />
  </RouterLink>
</template>
