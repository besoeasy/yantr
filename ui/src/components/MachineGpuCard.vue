<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { Gpu, Thermometer, Zap } from '@lucide/vue'
import { formatBytes, formatTemperature, formatWatts } from '../lib/machineMetrics.js'
const { t } = useI18n()

const props = defineProps({
  snapshot: { type: Object, default: null },
})

const gpus = computed(() => props.snapshot?.host?.gpus || [])

function vramPct(gpu) {
  if (!gpu.vram_total_bytes || gpu.vram_total_bytes < gpu.vram_used_bytes) return 0
  return Math.min(100, (gpu.vram_used_bytes / gpu.vram_total_bytes) * 100)
}

function isHot(gpu) {
  if (gpu.temp_c == null) return false
  const temp = Number(gpu.temp_c)
  const trip = gpu.trip_c != null ? Number(gpu.trip_c) : null
  return trip ? temp >= trip * 0.85 : temp >= 80
}

function busyText(gpu) {
  return gpu.busy_pct != null ? `${Math.round(Number(gpu.busy_pct))}%` : '—'
}

</script>

<template>
  <article class="mv-card mv-tel-card span-2">
    <header class="mv-card-head mv-tel-head">
      <div>
        <h3 class="mv-eyebrow"><Gpu :size="13" /> GPU</h3>
        <p class="mv-card-sub">{{ t('machine.auto.26237d93') }}</p>
      </div>
      <span v-if="gpus.length" class="pill">{{ gpus.length }} {{ t('machine.auto.2ab0591d') }}{{ gpus.length === 1 ? '' : 's' }}</span>
    </header>

    <template v-if="gpus.length">
      <div v-for="gpu in gpus" :key="gpu.card" class="mv-gpu-block">
        <div class="mv-gpu-top">
          <div class="mv-gpu-id">
            <strong>{{ gpu.busy_pct != null ? busyText(gpu) : '—' }}</strong>
            <span>{{ gpu.card }}<template v-if="gpu.driver"> · {{ gpu.driver }}</template></span>
          </div>
          <div class="mv-gpu-facts mv-num">
            <span v-if="gpu.temp_c != null" :class="{ 'is-hot': isHot(gpu) }">
              <Thermometer :size="12" /> {{ formatTemperature(gpu.temp_c, 0) }}
            </span>
            <span v-if="gpu.power_w != null">
              <Zap :size="12" /> {{ formatWatts(gpu.power_w) }}
            </span>
          </div>
        </div>

        <div v-if="gpu.vram_total_bytes" class="mv-gpu-vram">
          <div class="mv-spark-head">
            <span>VRAM</span>
            <span class="mv-num">
              {{ formatBytes(gpu.vram_used_bytes, 1) }} / {{ formatBytes(gpu.vram_total_bytes, 1) }}
            </span>
          </div>
          <div class="mv-meter" aria-hidden="true">
            <span :style="{ '--w': `${vramPct(gpu)}%` }" />
          </div>
        </div>
      </div>
    </template>

    <div v-else class="mv-tel-empty">
      <Gpu :size="16" />
      <p>{{ t('machine.auto.c2f7f5b0') }}</p>
    </div>
  </article>
</template>
