<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  formatBytes,
  formatKb,
  formatLoad,
  formatRpm,
  formatTemperature,
  formatUptime,
  formatWatts,
} from '../lib/machineMetrics.js'

const props = defineProps({
  host: { type: Object, required: true },
})

const { t } = useI18n()

const hardwareRows = computed(() => {
  const h = props.host
  const rows = [
    { label: t('machine.host.hostname'), value: h.hostname || '—', mono: true },
    {
      label: t('machine.host.os'),
      value: h.os_name || h.os || '—',
    },
    { label: t('machine.host.kernel'), value: h.kernel || '—', mono: true },
    { label: t('machine.host.arch'), value: h.arch || '—', mono: true },
    { label: t('machine.host.cpu'), value: h.cpu_model || '—', wide: true },
    { label: t('machine.host.threads'), value: h.cpus != null ? String(h.cpus) : '—' },
    {
      label: t('machine.host.loadAverage'),
      value: `${formatLoad(h.load1)} · ${formatLoad(h.load5)} · ${formatLoad(h.load15)}`,
      mono: true,
    },
    {
      label: t('machine.host.memory'),
      value:
        Number(h.mem_total_kb) > 0
          ? `${formatKb(Number(h.mem_total_kb) - Number(h.mem_available_kb), 1)} / ${formatKb(h.mem_total_kb, 1)}`
          : '—',
    },
    {
      label: t('machine.host.swap'),
      value:
        Number(h.swap_total_kb) > 0
          ? `${formatKb(h.swap_used_kb, 1)} / ${formatKb(h.swap_total_kb, 1)}`
          : t('machine.host.none'),
    },
    { label: t('machine.host.uptime'), value: formatUptime(h.uptime_sec) },
  ]
  if (h.temp_c != null) {
    rows.push({ label: t('machine.host.hotSensor'), value: formatTemperature(h.temp_c, 1), mono: true })
  }
  if (h.fan_rpm != null) {
    rows.push({ label: t('machine.host.fastFan'), value: formatRpm(h.fan_rpm), mono: true })
  }
  const pressure = h.pressure?.ready ? h.pressure : null
  if (pressure) {
    const psi = (entry) =>
      entry?.ready
        ? t('machine.host.psiValue', {
            some: Number(entry.some_avg10 || 0).toFixed(2),
            full: Number(entry.full_avg10 || 0).toFixed(2),
          })
        : '—'
    rows.push({ label: t('machine.host.psiCpu'), value: psi(pressure.cpu), mono: true })
    rows.push({ label: t('machine.host.psiMem'), value: psi(pressure.mem), mono: true })
    rows.push({ label: t('machine.host.psiIo'), value: psi(pressure.io), mono: true, wide: true })
  }
  for (const gpu of h.gpus || []) {
    const bits = []
    if (gpu.busy_pct != null) {
      bits.push(t('machine.host.busyPct', { pct: Math.round(Number(gpu.busy_pct)) }))
    }
    if (gpu.vram_total_bytes) {
      bits.push(
        t('machine.host.vram', {
          used: formatBytes(gpu.vram_used_bytes, 1),
          total: formatBytes(gpu.vram_total_bytes, 1),
        }),
      )
    }
    if (gpu.temp_c != null) bits.push(formatTemperature(gpu.temp_c, 0))
    if (gpu.power_w != null) bits.push(formatWatts(gpu.power_w))
    rows.push({
      label: t('machine.host.gpu', { card: gpu.card }) + (gpu.driver ? ` (${gpu.driver})` : ''),
      value: bits.join(' · ') || '—',
      wide: true,
    })
  }
  if (h.board) {
    if (h.board.vendor) rows.push({ label: t('machine.host.boardVendor'), value: h.board.vendor })
    if (h.board.board) rows.push({ label: t('machine.host.board'), value: h.board.board })
    if (h.board.product) rows.push({ label: t('machine.host.product'), value: h.board.product })
    if (h.board.bios) rows.push({ label: t('machine.host.bios'), value: h.board.bios, wide: true })
  }
  return rows
})
</script>

<template>
  <dl class="mv-kv">
    <div v-for="row in hardwareRows" :key="row.label" :class="{ wide: row.wide }">
      <dt>{{ row.label }}</dt>
      <dd :class="{ mono: row.mono }">{{ row.value }}</dd>
    </div>
  </dl>
  <p v-if="!host.board" class="mv-note"> {{ t('machine.auto.a498fbcf') }} </p>
</template>
