<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, HardDrive } from '@lucide/vue'
import { formatBytes } from '../lib/machineMetrics.js'
import { state, summaryFor } from '../composables/useDashboard.js'

const { t } = useI18n()

const props = defineProps({
  machineId: { type: String, default: '' },
})

const target = computed(() =>
  props.machineId ? `/nodes/${props.machineId}/storage` : '/nodes',
)

const totals = computed(() => {
  let used = 0
  let total = 0
  let nodes = 0
  for (const machine of state.machines) {
    const snapshot = state.snapshots[machine.publicKey]
    const host = snapshot?.host || summaryFor(machine)?.host
    if (!host) continue
    const usedBytes = Number(host.disk_used_bytes) || 0
    const totalBytes = Number(host.disk_total_bytes) || 0
    if (!totalBytes && !usedBytes) continue
    used += usedBytes
    total += totalBytes
    nodes += 1
  }
  return {
    nodes,
    used: formatBytes(used),
    total: formatBytes(total),
    percent: total ? Math.round((used / total) * 100) : 0,
  }
})

const value = computed(() =>
  totals.value.nodes ? `${totals.value.percent}%` : '—',
)

const subtitle = computed(() =>
  totals.value.nodes
    ? t('allStorage.summary', totals.value, totals.value.nodes)
    : t('allStorage.emptyHint'),
)
</script>

<template>
  <RouterLink :to="target" class="mv-viewall-card">
    <span class="mv-viewall-top">
      <span class="tile mv-viewall-tile" aria-hidden="true"><HardDrive :size="16" /></span>
      <ArrowRight :size="14" class="mv-viewall-arrow" aria-hidden="true" />
    </span>
    <span class="mv-viewall-label">{{ t('allStorage.title') }}</span>
    <span class="mv-viewall-value mv-num">{{ value }}</span>
    <span class="mv-viewall-sub">{{ subtitle }}</span>
  </RouterLink>
</template>
