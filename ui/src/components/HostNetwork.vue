<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { currentRates, formatBytes, formatRate } from '../lib/machineMetrics.js'

const props = defineProps({
  host: { type: Object, required: true },
  samples: { type: Array, default: () => [] },
})

const { t } = useI18n()

const rates = computed(() => currentRates(props.samples))
</script>

<template>
  <div class="mv-net-rates">
    <div>
      <span class="mv-kv-label">{{ t('machine.auto.df6a4708') }}</span>
      <strong class="mv-num">{{ formatRate(rates.netRxBps) }}</strong>
      <small class="mv-num">{{ t('machine.auto.b25928c6') }} {{ formatBytes(host.net_rx_bytes, 1) }}</small>
    </div>
    <div>
      <span class="mv-kv-label">{{ t('machine.auto.08b7dd2a') }}</span>
      <strong class="mv-num">{{ formatRate(rates.netTxBps) }}</strong>
      <small class="mv-num">{{ t('machine.auto.b25928c6') }} {{ formatBytes(host.net_tx_bytes, 1) }}</small>
    </div>
  </div>
  <div v-if="host.net_interfaces?.length" class="mv-table-wrap">
    <table class="mv-table">
      <thead>
        <tr>
          <th>{{ t('machine.auto.7b4db7ef') }}</th>
          <th>{{ t('machine.auto.d0517071') }}</th>
          <th class="mv-num">{{ t('machine.auto.7ec139ab') }}</th>
          <th class="mv-num">{{ t('machine.auto.353f1834') }}</th>
          <th class="mv-num">{{ t('machine.auto.27548c4f') }}</th>
          <th class="mv-num">{{ t('machine.auto.35f49dcf') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="iface in host.net_interfaces" :key="iface.name">
          <td class="mono">
            {{ iface.name }}
            <small v-if="iface.oper_state" class="mv-io-queue">
              {{ iface.oper_state }}
            </small>
          </td>
          <td class="mono">
            {{
              [iface.speed_mbps ? `${iface.speed_mbps} Mbps` : '', iface.duplex]
                .filter(Boolean)
                .join(' · ') || '—'
            }}
          </td>
          <td class="mv-num">{{ formatRate(iface.rx_bps) }}</td>
          <td class="mv-num">{{ formatRate(iface.tx_bps) }}</td>
          <td class="mv-num">{{ formatBytes(iface.rx_bytes, 1) }}</td>
          <td class="mv-num">{{ formatBytes(iface.tx_bytes, 1) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
  <p v-else class="mv-note">{{ t('machine.auto.7bf69669') }}</p>
</template>
