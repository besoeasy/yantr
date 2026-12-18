<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Share2 } from '@lucide/vue'
import { state, summaryFor } from '../composables/useDashboard.js'

const { t } = useI18n()

const props = defineProps({
  machineId: { type: String, default: '' },
})

const totals = computed(() => {
  if (props.machineId) {
    const machine = state.machines.find((m) => m.id === props.machineId)
    if (!machine) return { links: 0, nodes: 0 }
    const snapshot = state.snapshots[machine.publicKey]
    const count = snapshot
      ? (snapshot.stacks || []).filter((s) => s.proxy).length
      : Math.max(0, Number(summaryFor(machine)?.shared) || 0)
    return { links: count, nodes: count ? 1 : 0 }
  }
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

const target = computed(() =>
  props.machineId ? `/nodes/${props.machineId}/sharing` : '/nodes',
)

const subtitle = computed(() => {
  if (!totals.value.links) return t('allSharing.emptyHint')
  if (props.machineId) {
    return t('allSharing.linkCount', { count: totals.value.links }, totals.value.links)
  }
  return t('allSharing.summary', totals.value, totals.value.links)
})
</script>

<template>
  <RouterLink :to="target" class="mv-viewall-card">
    <span class="tile mv-viewall-tile" aria-hidden="true"><Share2 :size="16" /></span>
    <span class="mv-viewall-copy">
      <strong>{{ t('allSharing.viewAll') }}</strong>
      <span class="mv-viewall-sub">{{ subtitle }}</span>
    </span>
    <span class="mv-viewall-count mv-num">{{ totals.links }}</span>
    <ArrowRight :size="14" class="mv-viewall-arrow" aria-hidden="true" />
  </RouterLink>
</template>
