<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { ArrowDown, ArrowDownUp, ArrowUp, Database } from '@lucide/vue'
import {
  formatBytes,
  formatPercent,
  formatRate,
  HISTORY_WINDOW_MS,
  seriesForMetric,
  seriesSummary,
} from '../lib/machineMetrics.js'
import MachineSpark from './MachineSpark.vue'
import { measure } from '../lib/diag.js'
const { t } = useI18n()

const props = defineProps({
  snapshot: { type: Object, default: null },
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
})

const host = computed(() => props.snapshot?.host || {})
const vm = computed(() => host.value.vm || null)
const swapTotal = computed(() => Number(host.value.swap_total_kb) || 0)
const swapUsed = computed(() => Number(host.value.swap_used_kb) || 0)
const noSwap = computed(() => swapTotal.value <= 0)

const ready = computed(() => !!vm.value?.ready)
const swapping = computed(
  () =>
    ready.value &&
    (Number(vm.value?.swap_in_bps || 0) > 0 || Number(vm.value?.swap_out_bps || 0) > 0),
)

const history = computed(() =>
  measure('vm.series', () =>
    seriesForMetric(props.samples, 'swap', { now: props.now, windowMs: HISTORY_WINDOW_MS }),
  ),
)
const summary = computed(() => seriesSummary(history.value))

const swapPct = computed(() => {
  if (swapTotal.value <= 0) return 0
  return Math.min(100, (swapUsed.value / swapTotal.value) * 100)
})

</script>

<template>
  <article class="mv-card mv-tel-card">
    <header class="mv-card-head mv-tel-head">
      <div>
        <h3 class="mv-eyebrow"><ArrowDownUp :size="13" /> {{ t('machine.auto.d6ef2c09') }}</h3>
        <p class="mv-card-sub">{{ t('machine.auto.954a58b7') }}</p>
      </div>
      <span v-if="vm" :class="['pill', swapping ? 'warn' : ready ? 'ok' : '']">
        {{ !ready ? t('machine.vm.sampling') : swapping ? t('machine.vm.swapping') : t('machine.vm.quiet') }}
      </span>
    </header>

    <template v-if="vm">
      <div class="mv-tel-figures">
        <div class="mv-tel-figure">
          <span class="mv-tel-label"><ArrowUp :size="12" /> {{ t('machine.auto.d375886d') }}</span>
          <strong class="mv-tel-medium mv-num" :class="{ 'is-warn': swapping }">
            {{ noSwap ? t('machine.vm.noSwap') : ready ? formatRate(vm.swap_out_bps) : '—' }}
          </strong>
        </div>
        <div class="mv-tel-figure">
          <span class="mv-tel-label"><ArrowDown :size="12" /> {{ t('machine.auto.1f927654') }}</span>
          <strong class="mv-tel-medium mv-num" :class="{ 'is-warn': swapping }">
            {{ noSwap ? t('machine.vm.noSwap') : ready ? formatRate(vm.swap_in_bps) : '—' }}
          </strong>
        </div>
      </div>

      <div v-if="!noSwap" class="mv-vm-swap">
        <div class="mv-spark-head">
          <span>{{ t('machine.auto.5862587a') }}</span>
          <span class="mv-num">
            {{ formatBytes(swapUsed * 1024, 1) }} / {{ formatBytes(swapTotal * 1024, 1) }}
            · {{ formatPercent(swapPct, 0) }}
          </span>
        </div>
        <div class="mv-meter" aria-hidden="true">
          <span :style="{ '--w': `${swapPct}%` }" />
        </div>
      </div>

      <div class="mv-vm-rows">
        <div class="mv-vm-row">
          <span><Database :size="12" /> {{ t('machine.auto.88221ac3') }}</span>
          <strong class="mv-num">{{ formatBytes(vm.dirty_bytes, 1) }}</strong>
        </div>
        <div class="mv-vm-row">
          <span><Database :size="12" /> {{ t('machine.auto.b519046e') }}</span>
          <strong class="mv-num">{{ formatBytes(vm.writeback_bytes, 1) }}</strong>
        </div>
      </div>

      <div class="mv-spark-box">
        <div class="mv-spark-head">
          <span>{{ t('machine.auto.7e619abb') }}</span>
          <span class="mv-num"> {{ t('machine.auto.6a28d069') }} {{ summary.peak != null ? formatRate(summary.peak) : '—' }}
          </span>
        </div>
        <MachineSpark
          :points="history"
          :min="0"
          :height="42"
          :aria-label="t('machine.auto.8453470a')"
        />
      </div>
    </template>

    <div v-else class="mv-tel-empty">
      <ArrowDownUp :size="16" />
      <p>{{ t('machine.vm.unreadable') }}</p>
    </div>
  </article>
</template>
