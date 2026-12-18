<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Activity, Box, Cpu, Layers, RadioTower, Server } from '@lucide/vue'
import { formatLatency, latencyTone } from '../lib/latency.js'
import { formatPercent } from '../lib/machineMetrics.js'

const { t } = useI18n()

const props = defineProps({
  totalNodes: { type: Number, default: 0 },
  onlineNodes: { type: Number, default: 0 },
  totalStacks: { type: Number, default: 0 },
  totalContainers: { type: Number, default: 0 },
  runningContainers: { type: Number, default: 0 },
  avgCpu: { type: Number, default: null },
  relayConnected: { type: Boolean, default: false },
  relayError: { type: String, default: '' },
  relayLatencyMs: { type: Number, default: null },
})

const onlineRatio = computed(() =>
  props.totalNodes > 0 ? Math.round((props.onlineNodes / props.totalNodes) * 100) : 0,
)
const runningRatio = computed(() =>
  props.totalContainers > 0 ? Math.round((props.runningContainers / props.totalContainers) * 100) : 0,
)
const cpuPercent = computed(() =>
  props.avgCpu == null ? 0 : Math.max(0, Math.min(100, Math.round(props.avgCpu))),
)
const cpuTone = computed(() => {
  if (props.avgCpu == null) return ''
  if (props.avgCpu >= 90) return 'danger'
  if (props.avgCpu >= 75) return 'warn'
  return ''
})
const relayTone = computed(() => (props.relayError ? 'danger' : latencyTone(props.relayLatencyMs)))
</script>

<template>
  <section class="fleet-strip" :aria-label="t('nodes.yourNodes')">
    <article class="fleet-kpi">
      <div class="fleet-kpi-head">
        <span class="fleet-kpi-label"><Server :size="12" /> {{ t('nodes.online') }}</span>
        <span class="fleet-kpi-chip">{{ onlineRatio }}%</span>
      </div>
      <div class="fleet-kpi-value">
        <strong>{{ onlineNodes }}</strong>
        <span class="muted">/ {{ totalNodes }}</span>
      </div>
      <div class="fleet-kpi-bar" role="presentation">
        <i class="is-ok" :style="{ width: `${onlineRatio}%` }" />
      </div>
    </article>

    <article class="fleet-kpi">
      <div class="fleet-kpi-head">
        <span class="fleet-kpi-label"><Layers :size="12" /> {{ t('nodes.stacks') }}</span>
        <span class="fleet-kpi-chip"><Box :size="10" /> {{ totalContainers }}</span>
      </div>
      <div class="fleet-kpi-value">
        <strong>{{ totalStacks }}</strong>
        <span v-if="totalContainers" class="muted">
          · {{ runningContainers }}/{{ totalContainers }}
        </span>
      </div>
      <div class="fleet-kpi-bar" role="presentation">
        <i :style="{ width: `${runningRatio}%` }" />
      </div>
    </article>

    <article :class="['fleet-kpi', cpuTone]">
      <div class="fleet-kpi-head">
        <span class="fleet-kpi-label"><Cpu :size="12" /> {{ t('machine.vitals.cpu') }}</span>
        <Activity :size="11" class="fleet-kpi-ico" />
      </div>
      <div class="fleet-kpi-value">
        <strong>{{ avgCpu != null ? formatPercent(avgCpu, 0) : '—' }}</strong>
        <span class="muted">{{ t('nodes.online') }}</span>
      </div>
      <div class="fleet-kpi-bar" role="presentation">
        <i :style="{ width: `${cpuPercent}%` }" />
      </div>
    </article>

    <RouterLink to="/settings" :class="['fleet-kpi', 'fleet-kpi-link', relayTone]">
      <div class="fleet-kpi-head">
        <span class="fleet-kpi-label"><RadioTower :size="12" /> {{ t('settings.relay') }}</span>
        <span
          :class="['dot-live', { off: !relayConnected || !!relayError }]"
          aria-hidden="true"
        />
      </div>
      <div class="fleet-kpi-value">
        <strong>
          {{
            relayError
              ? t('settings.statusError')
              : relayConnected
                ? Number.isFinite(relayLatencyMs)
                  ? formatLatency(relayLatencyMs)
                  : t('settings.statusConnected')
                : t('settings.statusWaiting')
          }}
        </strong>
      </div>
      <div class="fleet-kpi-sub muted">
        {{ relayError ? t('settings.statusError') : relayConnected ? t('settings.statusConnected') : t('settings.statusWaiting') }}
      </div>
    </RouterLink>
  </section>
</template>
