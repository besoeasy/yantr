<script setup>
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronLeft, ChevronRight, History } from '@lucide/vue'
import { deriveActivity, formatClock } from '../lib/machineMetrics.js'
import { timeAgo } from '../lib/time.js'

const PAGE_SIZE = 5

const props = defineProps({
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
})

const { t, locale } = useI18n()

const page = ref(0)
const activity = computed(() => deriveActivity(props.samples, 40))
const pageCount = computed(() => Math.max(1, Math.ceil(activity.value.length / PAGE_SIZE)))
const currentPage = computed(() => Math.min(page.value, pageCount.value - 1))
const pageItems = computed(() => {
  const start = currentPage.value * PAGE_SIZE
  return activity.value.slice(start, start + PAGE_SIZE)
})

function goToPage(next) {
  page.value = Math.min(Math.max(0, next), pageCount.value - 1)
}

function ago(ts) {
  return timeAgo(ts, props.now)
}
</script>

<template>
  <div v-if="activity.length" class="mv-activity">
    <ol class="mv-timeline">
      <li v-for="ev in pageItems" :key="ev.key" class="mv-time-item">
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
    <div v-if="pageCount > 1" class="mv-pager">
      <button
        type="button"
        class="icon-btn"
        :disabled="currentPage === 0"
        :aria-label="t('machine.host.activityPrev')"
        :title="t('machine.host.activityPrev')"
        @click="goToPage(currentPage - 1)"
      >
        <ChevronLeft :size="13" />
      </button>
      <span class="mv-pager-label">
        {{ t('machine.host.activityPage', { page: currentPage + 1, pages: pageCount }) }}
      </span>
      <button
        type="button"
        class="icon-btn"
        :disabled="currentPage >= pageCount - 1"
        :aria-label="t('machine.host.activityNext')"
        :title="t('machine.host.activityNext')"
        @click="goToPage(currentPage + 1)"
      >
        <ChevronRight :size="13" />
      </button>
    </div>
  </div>
  <div v-else class="mv-empty-mini">
    <History :size="16" />
    <p>{{ t('machine.auto.c3e47125') }}</p>
  </div>
</template>
