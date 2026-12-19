<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight } from '@lucide/vue'
import { METRIC_DOMAINS } from '../lib/metricDomains.js'
import { METRIC_ICONS } from '../lib/metricIcons.js'
import { metricFacts } from '../lib/metricFacts.js'
import {
  diskPercent,
  memoryUsedKb,
  seriesForMetric,
} from '../lib/machineMetrics.js'
import MachineSpark from './MachineSpark.vue'

const DOMAIN_HUES = {
  cpu: 262,
  memory: 346,
  network: 200,
  disk: 158,
  thermal: 24,
  pressure: 38,
  gpu: 280,
  swap: 215,
  podman: 192,
  host: 158,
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
  METRIC_DOMAINS.map((domain) => {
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
    const spark = sparkSpec && props.samples.length
      ? {
          points: seriesForMetric(props.samples, sparkSpec.metric, { now: props.now }),
          min: sparkSpec.min,
          max: sparkSpec.max,
        }
      : sparkSpec
        ? { points: [], min: sparkSpec.min, max: sparkSpec.max }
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
      hue: DOMAIN_HUES[domain.id] ?? 158,
      icon: METRIC_ICONS[domain.icon],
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
  <section class="mv-metrics-grid" :aria-label="t('metrics.nav')">
    <RouterLink
      v-for="(card, index) in cards"
      :key="card.id"
      :to="`/nodes/${machineId}/metrics/${card.id}`"
      class="metric-widget mv-card"
      :style="{ '--i': index, '--app-hue': card.hue }"
    >
      <header class="metric-widget-head">
        <span class="metric-widget-icon" aria-hidden="true">
          <component :is="card.icon" :size="16" />
        </span>
        <div class="metric-widget-heading">
          <h3>{{ card.title }}</h3>
          <span :class="['metric-widget-state', { 'is-off': !online }]">
            <span :class="online ? 'dot-live' : 'dot-idle'" />
            {{ online ? t('metrics.live') : t('nodePage.offline') }}
          </span>
        </div>
        <ArrowUpRight class="metric-widget-go" :size="14" aria-hidden="true" />
      </header>

      <div :class="['metric-widget-body', { 'is-offline': !online }]">
        <div class="metric-widget-headline">
          <span class="metric-widget-label">{{ card.label }}</span>
          <strong class="metric-widget-value mv-num">{{ card.value }}</strong>
        </div>
        <span v-if="card.note" class="metric-widget-note mv-num">{{ card.note }}</span>

        <div v-if="card.spark" class="metric-widget-spark">
          <MachineSpark
            :points="card.spark.points"
            :min="card.spark.min"
            :max="card.spark.max"
            :height="38"
            :aria-label="card.title"
          />
        </div>
        <div
          v-else-if="card.bar"
          :class="['metric-widget-bar', card.bar.tone ? `is-${card.bar.tone}` : '']"
          role="presentation"
        >
          <i
            v-for="seg in card.bar.segments"
            :key="seg.key"
            :class="`seg-${seg.kind}`"
            :style="{ width: `${seg.pct}%` }"
          />
        </div>

        <dl v-if="card.rows.length" class="metric-widget-rows">
          <div v-for="row in card.rows" :key="row.key" class="metric-widget-row">
            <dt>{{ row.label }}</dt>
            <dd class="mv-num">{{ row.value }}</dd>
          </div>
        </dl>
        <p v-else class="metric-widget-hint">{{ t(`metrics.${card.id}.hint`) }}</p>
      </div>
    </RouterLink>
  </section>
</template>
