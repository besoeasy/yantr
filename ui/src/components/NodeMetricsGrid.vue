<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Activity,
  ArrowLeftRight,
  ArrowUpRight,
  Box,
  Cpu,
  Gauge,
  HardDrive,
  MemoryStick,
  Monitor,
  Network,
  Server,
  Thermometer,
} from '@lucide/vue'
import { METRIC_DOMAINS } from '../lib/metricDomains.js'
import { metricFacts } from '../lib/metricFacts.js'
import { diskPercent, memoryUsedKb, seriesForMetric } from '../lib/machineMetrics.js'
import { nodeMetricPath } from '../lib/routes.js'
import MachineSpark from './MachineSpark.vue'
import TelemetryCardArt from './TelemetryCardArt.vue'

const DOMAIN_ICONS = {
  cpu: Cpu,
  memory: MemoryStick,
  network: Network,
  disk: HardDrive,
  thermal: Thermometer,
  pressure: Gauge,
  gpu: Monitor,
  swap: ArrowLeftRight,
  podman: Box,
  host: Server,
}

const SPARK_METRICS = {
  cpu: { metric: 'cpu', min: 0, max: 100 },
  network: { metric: 'network', min: 0 },
  thermal: { metric: 'temperature' },
  pressure: { metric: 'pressure', min: 0 },
  swap: { metric: 'swap', min: 0 },
}

const props = defineProps({
  machineId: { type: String, required: true },
  snapshot: { type: Object, default: null },
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
  online: { type: Boolean, default: false },
  domains: { type: Array, default: null },
})

const { t } = useI18n()

function barTone(pct) {
  if (pct >= 90) return 'danger'
  if (pct >= 75) return 'warn'
  return ''
}

function memorySegments(snapshot) {
  const h = snapshot?.host || {}
  const total = Number(h.mem_total_kb) || 0
  if (total <= 0) return []
  const used = memoryUsedKb(snapshot)
  const cached = Math.max(0, Number(h.cached_kb) || 0)
  const usedPct = Math.min(100, (used / total) * 100)
  const cachedPct = Math.min(Math.max(0, 100 - usedPct), (cached / total) * 100)
  return [
    { key: 'used', pct: usedPct, kind: 'used' },
    { key: 'cached', pct: cachedPct, kind: 'cached' },
  ].filter((seg) => seg.pct > 0)
}

const cards = computed(() =>
  METRIC_DOMAINS.filter((domain) => !props.domains || props.domains.includes(domain.id)).map((domain) => {
    const facts = props.snapshot
      ? metricFacts(domain.id, {
          snapshot: props.snapshot,
          samples: props.samples,
          now: props.now,
          t,
        })
      : []
    const [headline, ...rest] = facts
    const sparkSpec = SPARK_METRICS[domain.id]
    const spark = sparkSpec
      ? {
          points: props.samples.length
            ? seriesForMetric(props.samples, sparkSpec.metric, { now: props.now })
            : [],
          min: sparkSpec.min,
          max: sparkSpec.max,
        }
      : null

    let bar = null
    if (domain.id === 'memory' && props.snapshot) {
      const segments = memorySegments(props.snapshot)
      const totalPct = segments.reduce((sum, s) => sum + s.pct, 0)
      if (segments.length) bar = { segments, tone: barTone(totalPct) }
    } else if (domain.id === 'disk' && props.snapshot) {
      const pct = diskPercent(props.snapshot)
      bar = { segments: [{ key: 'disk', pct, kind: 'used' }], tone: barTone(pct) }
    }

    return {
      id: domain.id,
      icon: DOMAIN_ICONS[domain.id] || Activity,
      title: t(`metrics.${domain.id}.title`),
      label: headline ? headline.label : t('common.unknown'),
      value: headline ? headline.value : '—',
      note: headline?.note || '',
      rows: rest.slice(0, 3),
      spark,
      bar,
    }
  }),
)
</script>

<template>
  <RouterLink
    v-for="card in cards"
    :key="card.id"
    :to="nodeMetricPath(machineId, card.id)"
    :class="['no-vital', 'nr-card', { offline: !online }]"
  >
    <div class="nr-top">
      <div class="nr-icon">
        <component :is="card.icon" :size="16" aria-hidden="true" />
      </div>
      <TelemetryCardArt :kind="card.id" :active="online" />
      <ArrowUpRight :size="14" class="no-vital-go nr-go" aria-hidden="true" />
    </div>

    <div class="nr-copy">
      <span class="nr-title">{{ card.title }}</span>
      <div class="no-vital-value-row">
        <strong class="no-vital-value">{{ card.value }}</strong>
        <span v-if="card.note" class="no-vital-sub">{{ card.note }}</span>
        <span v-else class="no-vital-sub">{{ card.label }}</span>
      </div>
    </div>

    <div v-if="card.spark && card.spark.points.length" class="no-vital-spark">
      <MachineSpark
        :points="card.spark.points"
        :min="card.spark.min"
        :max="card.spark.max"
        :height="32"
        :aria-label="card.title"
      />
    </div>
    <div
      v-else-if="card.bar"
      :class="['no-vital-bar', card.bar.tone]"
      role="presentation"
    >
      <i
        v-for="seg in card.bar.segments"
        :key="seg.key"
        :class="`seg-${seg.kind}`"
        :style="{ width: `${seg.pct}%` }"
      />
    </div>

    <dl v-if="card.rows.length" class="no-vital-rows">
      <div v-for="row in card.rows" :key="row.key" class="no-vital-row">
        <dt>{{ row.label }}</dt>
        <dd>{{ row.value }}</dd>
      </div>
    </dl>
    <p v-else class="no-vital-hint">{{ t(`metrics.${card.id}.hint`) }}</p>
  </RouterLink>
</template>
