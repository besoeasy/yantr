<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { History } from '@lucide/vue'
import { deriveActivity, formatClock } from '../lib/machineMetrics.js'
import { timeAgo } from '../lib/time.js'

const props = defineProps({
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
})

const { t, locale } = useI18n()

const activity = computed(() => deriveActivity(props.samples, 40))

function ago(ts) {
  return timeAgo(ts, props.now)
}
</script>

<template>
  <ol v-if="activity.length" class="mv-timeline">
    <li v-for="ev in activity" :key="ev.key" class="mv-time-item">
      <span :class="['mv-time-dot', `tone-${ev.tone}`]" />
      <div class="mv-time-main">
        <div class="mv-time-title">{{ ev.title }}</div>
        <div class="mv-time-detail">{{ ev.detail }}</div>
      </div>
      <time
        class="mv-time-clock"
        :title="new Date(ev.t).toLocaleString(locale)"
      >
        {{ ago(ev.t) }}
        <span>{{ formatClock(ev.t) }}</span>
      </time>
    </li>
  </ol>
  <div v-else class="mv-empty-mini">
    <History :size="16" />
    <p>{{ t('machine.auto.c3e47125') }}</p>
  </div>
</template>
