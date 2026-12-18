<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { ArrowDownUp, HardDrive } from '@lucide/vue'
import {
  diskPercent,
  formatBytes,
  formatPercent,
  formatRate,
} from '../lib/machineMetrics.js'
const { t } = useI18n()

const props = defineProps({
  snapshot: { type: Object, default: null },
})

const host = computed(() => props.snapshot?.host || {})

const filesystems = computed(() => {
  const list = host.value.disks || []
  if (list.length) return list
  if (!Number(host.value.disk_total_bytes)) return []
  return [
    {
      mount: host.value.disk_mount || '/',
      fs_type: host.value.disk_fs || '',
      used_pct: diskPercent(props.snapshot),
      total_bytes: Number(host.value.disk_total_bytes),
      used_bytes: Number(host.value.disk_used_bytes),
      free_bytes: Number(host.value.disk_free_bytes),
    },
  ]
})

const devices = computed(() => host.value.disk_io_devices || [])

function fsTone(pct) {
  if (pct >= 90) return 'hot'
  if (pct >= 75) return 'warn'
  return ''
}

function utilTone(pct) {
  return pct >= 90 ? 'hot' : ''
}

function iops(value) {
  const n = Number(value || 0)
  return n >= 1000 ? `${(n / 1000).toFixed(1)}k` : `${Math.round(n)}`
}

</script>

<template>
  <article class="mv-card mv-tel-card span-2">
    <header class="mv-card-head mv-tel-head">
      <div>
        <h3 class="mv-eyebrow"><HardDrive :size="13" /> {{ t('machine.auto.9e092dda') }}</h3>
        <p class="mv-card-sub">{{ t('machine.auto.43a4d3fd') }}</p>
      </div>
      <span v-if="filesystems.length" class="pill">{{ filesystems.length }} fs</span>
    </header>

    <div v-if="filesystems.length" class="mv-fs-list">
      <div v-for="disk in filesystems" :key="disk.mount" class="mv-fs-row">
        <div class="mv-fs-top">
          <strong class="mono">{{ disk.mount }}</strong>
          <span class="mv-fs-fs">{{ disk.fs_type || 'unknown' }}</span>
          <span class="mv-fs-pct mv-num" :class="fsTone(disk.used_pct)">
            {{ formatPercent(disk.used_pct, 0) }}
          </span>
        </div>
        <div class="mv-meter" aria-hidden="true">
          <span :class="fsTone(disk.used_pct)" :style="{ '--w': `${Math.min(100, disk.used_pct)}%` }" />
        </div>
        <div class="mv-fs-meta mv-num">
          {{ formatBytes(disk.used_bytes, 1) }} {{ t('machine.auto.e3482290') }} {{ formatBytes(disk.free_bytes, 1) }} {{ t('machine.auto.fc819fb6') }} {{ formatBytes(disk.total_bytes, 1) }} {{ t('machine.auto.5a537e20') }} </div>
      </div>
    </div>
    <div v-else class="mv-tel-empty">
      <HardDrive :size="16" />
      <p>{{ t('machine.auto.8f7dbb66') }}</p>
    </div>

    <div class="mv-tel-divider" />

    <div class="mv-io-head">
      <span><ArrowDownUp :size="12" /> {{ t('machine.auto.5d434d5a') }}</span>
      <span class="mv-card-sub">{{ t('machine.auto.3f568368') }}</span>
    </div>

    <div v-if="devices.length" class="mv-table-wrap mv-tel-table-wrap">
      <table class="mv-table">
        <thead>
          <tr>
            <th>{{ t('machine.auto.a5a74a6d') }}</th>
            <th class="mv-num">{{ t('machine.auto.852b438f') }}</th>
            <th class="mv-num">{{ t('machine.auto.4a489327') }}</th>
            <th class="mv-num">IOPS</th>
            <th>{{ t('machine.auto.4c31156e') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="dev in devices" :key="dev.device">
            <td class="mono">
              {{ dev.device }}
              <small v-if="dev.in_flight" class="mv-io-queue" :title="t('machine.auto.f47d177c')">q {{ dev.in_flight }}</small>
            </td>
            <td class="mv-num">{{ formatRate(dev.read_bps) }}</td>
            <td class="mv-num">{{ formatRate(dev.write_bps) }}</td>
            <td class="mv-num">{{ iops(dev.reads_per_sec) }}r · {{ iops(dev.writes_per_sec) }}w</td>
            <td>
              <div class="mv-io-util">
                <div class="mv-meter" aria-hidden="true">
                  <span :class="utilTone(dev.util_pct)" :style="{ '--w': `${Math.min(100, dev.util_pct)}%` }" />
                </div>
                <span class="mv-num" :class="utilTone(dev.util_pct)">{{ Math.round(dev.util_pct) }}%</span>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="mv-tel-note"> {{ t('machine.auto.2c52a3d7') }} </p>
  </article>
</template>
