<script setup>
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
defineProps({
  data: { type: Object, default: null },
  error: { type: String, default: '' },
  loading: { type: Boolean, default: false },
})

function formatBytes(n) {
  if (!n) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = n
  let i = 0
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024
    i++
  }
  return `${value.toFixed(i ? 1 : 0)} ${units[i]}`
}

</script>

<template>
  <div class="stats-panel">
    <p v-if="loading" class="muted tiny">{{ t('stats.auto.33ce4174') }}</p>
    <p v-else-if="error" class="error">{{ error }}</p>
    <template v-else-if="data">
      <dl class="stats-grid">
        <div>
          <dt>CPU</dt>
          <dd>{{ data.cpu_percent.toFixed(1) }}%</dd>
        </div>
        <div>
          <dt>{{ t('stats.auto.89c8a285') }}</dt>
          <dd>{{ formatBytes(data.mem_usage_bytes) }} / {{ formatBytes(data.mem_limit_bytes) }}</dd>
        </div>
        <div>
          <dt>{{ t('stats.auto.6683f849') }}</dt>
          <dd>{{ data.mem_percent.toFixed(1) }}%</dd>
        </div>
        <div>
          <dt>{{ t('stats.auto.dbb68adf') }}</dt>
          <dd>{{ data.pids }}</dd>
        </div>
        <div>
          <dt>{{ t('stats.auto.aac66da2') }}</dt>
          <dd>{{ formatBytes(data.net_rx_bytes) }}</dd>
        </div>
        <div>
          <dt>{{ t('stats.auto.3a76fbaa') }}</dt>
          <dd>{{ formatBytes(data.net_tx_bytes) }}</dd>
        </div>
      </dl>
      <p class="muted tiny"> {{ t('stats.auto.ebc1c4c5') }} </p>
    </template>
  </div>
</template>
