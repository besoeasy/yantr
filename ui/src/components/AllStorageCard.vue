<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, HardDrive } from '@lucide/vue'
import { formatBytes } from '../lib/machineMetrics.js'
import { state, summaryFor } from '../composables/useDashboard.js'

const { t } = useI18n()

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
  }
})

const subtitle = computed(() =>
  totals.value.nodes
    ? t('allStorage.summary', totals.value, totals.value.nodes)
    : t('allStorage.emptyHint'),
)
</script>

<template>
  <RouterLink to="/storage" class="mv-viewall-card">
    <span class="tile mv-viewall-tile" aria-hidden="true"><HardDrive :size="16" /></span>
    <span class="mv-viewall-copy">
      <strong>{{ t('allStorage.viewAll') }}</strong>
      <span class="mv-viewall-sub">{{ subtitle }}</span>
    </span>
    <span class="mv-viewall-count mv-num">{{ totals.nodes }}</span>
    <ArrowRight :size="14" class="mv-viewall-arrow" aria-hidden="true" />
  </RouterLink>
</template>
