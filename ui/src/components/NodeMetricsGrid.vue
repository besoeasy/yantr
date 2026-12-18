<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight } from '@lucide/vue'
import { METRIC_DOMAINS } from '../lib/metricDomains.js'
import { METRIC_ICONS } from '../lib/metricIcons.js'
import { metricFacts } from '../lib/metricFacts.js'

const props = defineProps({
  machineId: { type: String, required: true },
  snapshot: { type: Object, default: null },
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
  online: { type: Boolean, default: false },
})

const { t } = useI18n()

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
    return {
      id: domain.id,
      icon: METRIC_ICONS[domain.icon],
      title: t(`metrics.${domain.id}.title`),
      label: headline ? headline.label : t('common.unknown'),
      value: headline ? headline.value : '—',
      note: headline?.note || '',
      rows: rest.slice(0, 3),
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
      :style="{ '--i': index }"
    >
      <header class="metric-widget-head">
        <span class="metric-widget-icon" aria-hidden="true">
          <component :is="card.icon" :size="15" />
        </span>
        <div class="metric-widget-heading">
          <h3>{{ card.title }}</h3>
          <span class="metric-widget-state">
            <span :class="online ? 'dot-live' : 'dot-idle'" />
            {{ online ? t('metrics.live') : t('nodePage.offline') }}
          </span>
        </div>
        <ArrowUpRight class="metric-widget-go" :size="14" aria-hidden="true" />
      </header>

      <div class="metric-widget-body">
        <span class="metric-widget-label">{{ card.label }}</span>
        <strong class="metric-widget-value mv-num">{{ card.value }}</strong>
        <span v-if="card.note" class="metric-widget-note mv-num">{{ card.note }}</span>
      </div>

      <dl v-if="card.rows.length" class="metric-widget-rows">
        <div v-for="row in card.rows" :key="row.key" class="metric-widget-row">
          <dt>{{ row.label }}</dt>
          <dd class="mv-num">{{ row.value }}</dd>
        </div>
      </dl>
      <p v-else class="metric-widget-hint">{{ t(`metrics.${card.id}.hint`) }}</p>
    </RouterLink>
  </section>
</template>
