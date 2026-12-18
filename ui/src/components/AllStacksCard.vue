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
  <RouterLink to="/stacks" class="mv-viewall-card">
    <span class="tile mv-viewall-tile" aria-hidden="true"><Layers :size="16" /></span>
    <span class="mv-viewall-copy">
      <strong>{{ t('allStacks.viewAll') }}</strong>
      <span class="mv-viewall-sub">{{ subtitle }}</span>
    </span>
    <span class="mv-viewall-count mv-num">{{ totals.stacks }}</span>
    <ArrowRight :size="14" class="mv-viewall-arrow" aria-hidden="true" />
  </RouterLink>
</template>
