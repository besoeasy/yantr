<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  currentRates,
  diskPercent,
  formatBytes,
  formatPercent,
  formatRate,
} from '../lib/machineMetrics.js'

const props = defineProps({
  host: { type: Object, required: true },
  snapshot: { type: Object, default: null },
  samples: { type: Array, default: () => [] },
})

const { t } = useI18n()

const rates = computed(() => currentRates(props.samples))

const storageRows = computed(() => {
  const h = props.host
  const r = rates.value
  return [
    { label: t('machine.host.mount'), value: h.disk_mount || '/', mono: true },
    { label: t('machine.host.filesystem'), value: h.disk_fs || t('machine.host.unknown'), mono: true },
    {
      label: t('machine.host.free'),
      value: h.disk_total_bytes ? formatBytes(h.disk_free_bytes, 1) : '—',
    },
    {
      label: t('machine.host.readNow'),
      value: r.diskReadBps == null ? '—' : formatRate(r.diskReadBps),
      mono: true,
    },
    {
      label: t('machine.host.writeNow'),
      value: r.diskWriteBps == null ? '—' : formatRate(r.diskWriteBps),
      mono: true,
    },
    {
      label: t('machine.host.totalRead'),
      value: h.disk_read_bytes ? formatBytes(h.disk_read_bytes, 1) : '—',
    },
    {
      label: t('machine.host.totalWritten'),
      value: h.disk_write_bytes ? formatBytes(h.disk_write_bytes, 1) : '—',
    },
  ]
})
</script>

<template>
  <div v-if="host.disk_total_bytes" class="mv-storage-summary">
    <div class="mv-storage-figure">
      <strong class="mv-num">{{ formatBytes(host.disk_used_bytes, 1) }}</strong>
      <span class="mv-num">/ {{ formatBytes(host.disk_total_bytes, 1) }}</span>
      <span class="pill">{{ formatPercent(diskPercent(snapshot), 0) }} {{ t('machine.auto.192a5675') }}</span>
    </div>
    <div class="mv-meter" aria-hidden="true">
      <span :style="{ '--w': `${diskPercent(snapshot)}%` }" />
    </div>
  </div>
  <p v-else class="mv-note"> {{ t('machine.auto.a0f27fae') }} </p>
  <dl class="mv-kv">
    <div v-for="row in storageRows" :key="row.label">
      <dt>{{ row.label }}</dt>
      <dd :class="{ mono: row.mono }">{{ row.value }}</dd>
    </div>
  </dl>
  <div v-if="host.disks?.length" class="mv-table-wrap">
    <table class="mv-table">
      <thead>
        <tr>
          <th>{{ t('machine.auto.25ee0959') }}</th>
          <th>{{ t('machine.auto.092fe85f') }}</th>
          <th class="mv-num">{{ t('machine.auto.02c0e4a1') }}</th>
          <th class="mv-num">{{ t('machine.auto.7adb6736') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="disk in host.disks" :key="disk.mount">
          <td class="mono">{{ disk.mount }}</td>
          <td>{{ disk.fs_type || '—' }}</td>
          <td class="mv-num">
            {{ formatBytes(disk.used_bytes, 1) }} / {{ formatBytes(disk.total_bytes, 1) }}
          </td>
          <td class="mv-num">{{ formatPercent(disk.used_pct, 0) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
  <div v-if="host.disk_io_devices?.length" class="mv-table-wrap">
    <table class="mv-table">
      <thead>
        <tr>
          <th>{{ t('machine.auto.a5a74a6d') }}</th>
          <th class="mv-num">{{ t('machine.auto.852b438f') }}</th>
          <th class="mv-num">{{ t('machine.auto.4a489327') }}</th>
          <th class="mv-num">{{ t('machine.auto.4c31156e') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="dev in host.disk_io_devices" :key="dev.device">
          <td class="mono">{{ dev.device }}</td>
          <td class="mv-num">{{ formatRate(dev.read_bps) }}</td>
          <td class="mv-num">{{ formatRate(dev.write_bps) }}</td>
          <td class="mv-num">{{ formatPercent(dev.util_pct, 0) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
