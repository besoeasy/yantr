<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Share2 } from '@lucide/vue'
import { state, summaryFor } from '../composables/useDashboard.js'

const { t } = useI18n()

const totals = computed(() => {
  let links = 0
  let nodes = 0
  for (const machine of state.machines) {
    const snapshot = state.snapshots[machine.publicKey]
    const count = snapshot
      ? (snapshot.stacks || []).filter((s) => s.proxy).length
      : Math.max(0, Number(summaryFor(machine)?.shared) || 0)
    if (count > 0) {
      links += count
      nodes += 1
    }
  }
  return { links, nodes }
})

const subtitle = computed(() =>
  totals.value.links
    ? t('allSharing.summary', totals.value, totals.value.links)
    : t('allSharing.emptyHint'),
)
</script>

<template>
  <RouterLink to="/sharing" class="mv-viewall-card">
    <span class="tile mv-viewall-tile" aria-hidden="true"><Share2 :size="16" /></span>
    <span class="mv-viewall-copy">
      <strong>{{ t('allSharing.viewAll') }}</strong>
      <span class="mv-viewall-sub">{{ subtitle }}</span>
    </span>
    <span class="mv-viewall-count mv-num">{{ totals.links }}</span>
    <ArrowRight :size="14" class="mv-viewall-arrow" aria-hidden="true" />
  </RouterLink>
</template>
