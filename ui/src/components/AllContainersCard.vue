<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Boxes } from '@lucide/vue'
import { state, summaryFor } from '../composables/useDashboard.js'

const { t } = useI18n()

const totals = computed(() => {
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

const subtitle = computed(() =>
  totals.value.containers
    ? t('allContainers.summary', totals.value, totals.value.containers)
    : t('allContainers.emptyHint'),
)
</script>

<template>
  <RouterLink to="/containers" class="mv-viewall-card">
    <span class="tile mv-viewall-tile" aria-hidden="true"><Boxes :size="16" /></span>
    <span class="mv-viewall-copy">
      <strong>{{ t('allContainers.viewAll') }}</strong>
      <span class="mv-viewall-sub">{{ subtitle }}</span>
    </span>
    <span class="mv-viewall-count mv-num">{{ totals.containers }}</span>
    <ArrowRight :size="14" class="mv-viewall-arrow" aria-hidden="true" />
  </RouterLink>
</template>
