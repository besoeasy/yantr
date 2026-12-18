<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { ArrowDown, ArrowUp, Network } from '@lucide/vue'
import { formatBytes, formatRate } from '../lib/machineMetrics.js'
const { t } = useI18n()

const props = defineProps({
  snapshot: { type: Object, default: null },
})

const host = computed(() => props.snapshot?.host || {})
const interfaces = computed(() => host.value.net_interfaces || [])

function linkText(iface) {
  const parts = []
  if (iface.speed_mbps) parts.push(`${iface.speed_mbps} Mbps`)
  if (iface.duplex) parts.push(iface.duplex)
  return parts.join(' · ') || '—'
}

function stateTone(state) {
  const s = String(state || '').toLowerCase()
  if (s === 'up') return 'up'
  if (s === 'down' || s === 'lowerlayerdown' || s === 'notpresent') return 'down'
  return 'unknown'
}

function linkPct(iface) {
  const max = Math.max(
    ...interfaces.value.map((i) => Number(i.rx_bps || 0) + Number(i.tx_bps || 0)),
    1,
  )
  return Math.min(100, ((Number(iface.rx_bps || 0) + Number(iface.tx_bps || 0)) / max) * 100)
}

</script>

<template>
  <article class="mv-card mv-tel-card span-2">
    <header class="mv-card-head mv-tel-head">
      <div>
        <h3 class="mv-eyebrow"><Network :size="13" /> {{ t('machine.auto.51ca4f88') }}</h3>
        <p class="mv-card-sub">{{ t('machine.auto.404bcce8') }}</p>
      </div>
      <span v-if="interfaces.length" class="pill">{{ t('machine.network.interfaceCount', { count: interfaces.length }, interfaces.length) }}</span>
    </header>

    <div v-if="interfaces.length" class="mv-iface-list">
      <div v-for="iface in interfaces" :key="iface.name" class="mv-iface-row">
        <div class="mv-iface-top">
          <span class="mv-iface-name">
            <span :class="['mv-link-dot', stateTone(iface.oper_state)]" :title="iface.oper_state || t('common.unknown')" />
            <strong class="mono">{{ iface.name }}</strong>
            <span class="mv-iface-state">{{ iface.oper_state || t('common.unknown') }}</span>
          </span>
          <span class="mv-iface-link mv-num">{{ linkText(iface) }}</span>
        </div>
        <div class="mv-iface-rates mv-num">
          <span><ArrowDown :size="12" /> {{ iface.rx_bps != null ? formatRate(iface.rx_bps) : '—' }}</span>
          <span><ArrowUp :size="12" /> {{ iface.tx_bps != null ? formatRate(iface.tx_bps) : '—' }}</span>
          <span class="mv-iface-totals"> {{ t('machine.auto.5a537e20') }} {{ formatBytes(iface.rx_bytes, 1) }} {{ t('machine.auto.5d52b74e') }} {{ formatBytes(iface.tx_bytes, 1) }} up
          </span>
        </div>
        <div class="mv-meter mv-iface-meter" aria-hidden="true">
          <span :style="{ '--w': `${linkPct(iface)}%` }" />
        </div>
      </div>
    </div>
    <div v-else class="mv-tel-empty">
      <Network :size="16" />
      <p>{{ t('machine.auto.7bf69669') }}</p>
    </div>
  </article>
</template>
