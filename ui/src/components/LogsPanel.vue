<script setup>
import { useI18n } from 'vue-i18n'
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import {
  Check,
  Clock,
  Copy,
  Download,
  Pause,
  Play,
  RefreshCw,
  Search,
  WrapText,
  X,
} from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import {
  filterLogLines,
  filteredLogText,
  logDownloadName,
  logLineSegments,
  readLogPrefs,
  writeLogPrefs,
} from '../lib/logs.js'
const { t } = useI18n()

const props = defineProps({
  // target identifies what the logs belong to; changing it resets the filters.
  target: { type: String, default: '' },
  title: { type: String, default: '' },
  text: { type: String, default: '' },
  loading: { type: Boolean, default: false },
  refreshing: { type: Boolean, default: false },
  live: { type: Boolean, default: true },
  error: { type: String, default: '' },
  timestamps: { type: Boolean, default: false },
})

const emit = defineEmits(['refresh', 'toggle-live', 'toggle-timestamps'])

function browserStorage() {
  try {
    return window.localStorage
  } catch {
    return null
  }
}

const savedPrefs = readLogPrefs(browserStorage())

const pre = ref(null)
const atBottom = ref(true)
const copied = ref(false)
const query = ref('')
const severity = ref(savedPrefs.severity)
const wrap = ref(savedPrefs.wrap)
let copyTimer = null

const filtered = computed(() => filterLogLines(props.text, query.value, severity.value))
const visibleText = computed(() =>
  filteredLogText(props.text, query.value, severity.value),
)
const displayRows = computed(() =>
  filtered.value.lines.map((line, index) => ({
    key: `${index}:${line}`,
    segments: logLineSegments(line, query.value),
  })),
)
const hasFilter = computed(
  () => filtered.value.query.length > 0 || filtered.value.severity !== 'all',
)
watch([wrap, severity], () => {
  writeLogPrefs(browserStorage(), { wrap: wrap.value, severity: severity.value })
})

const emptyFilterMessage = computed(() => {
  if (filtered.value.query) return t('logs.emptyQuery', { query: query.value.trim() })
  if (severity.value === 'error') return t('logs.emptyErrors')
  if (severity.value === 'warning') return t('logs.emptyWarnings')
  return t('logs.emptyFilter')
})

function setSeverity(level) {
  severity.value = level
}

function onScroll() {
  const el = pre.value
  if (!el) return
  atBottom.value = el.scrollHeight - el.scrollTop - el.clientHeight < 36
}

function scrollToBottom() {
  nextTick(() => {
    const el = pre.value
    if (!el) return
    el.scrollTop = el.scrollHeight
    atBottom.value = true
  })
}

watch(
  () => props.text,
  () => {
    if (props.live && atBottom.value && !hasFilter.value) scrollToBottom()
  },
)

watch(
  () => props.target,
  () => {
    query.value = ''
    atBottom.value = true
    scrollToBottom()
  },
)

watch([query, severity], () => {
  nextTick(() => {
    const el = pre.value
    if (el) el.scrollTop = 0
    atBottom.value = false
  })
})

async function copyLogs() {
  if (!visibleText.value) return
  if (await copyText(visibleText.value)) {
    copied.value = true
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      copied.value = false
    }, 1500)
  }
}

function downloadLogs() {
  const blob = new Blob([visibleText.value || ''], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = logDownloadName(props.title)
  document.body.appendChild(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(url), 0)
}

onBeforeUnmount(() => clearTimeout(copyTimer))

</script>

<template>
  <div class="logs-panel">
    <div class="logs-toolbar">
      <span class="logs-live-status">
        <span :class="['live-dot', { off: !live }]" />
        {{ live ? (refreshing ? t('logs.refreshing') : t('logs.liveEvery')) : t('logs.paused') }}
      </span>
      <div class="logs-toolbar-actions">
        <button
          type="button"
          class="ghost small"
          :disabled="refreshing"
          :title="t('logs.auto.7ca1442c')"
          @click="emit('refresh')"
        >
          <RefreshCw :size="11" :class="{ spin: refreshing }" /> {{ t('logs.auto.56e3badc') }} </button>
        <button
          type="button"
          class="ghost small"
          :title="live ? t('logs.pauseTitle') : t('logs.resumeTitle')"
          @click="emit('toggle-live')"
        >
          <Pause v-if="live" :size="11" />
          <Play v-else :size="11" />
          {{ live ? t('logs.pause') : t('logs.live') }}
        </button>
        <button
          type="button"
          class="ghost small logs-toggle"
          :class="{ active: timestamps }"
          :aria-pressed="timestamps"
          :title="timestamps ? t('logs.hideTimestamps') : t('logs.showTimestamps')"
          @click="emit('toggle-timestamps')"
        >
          <Clock :size="11" />
          {{ timestamps ? t('logs.timestampsOn') : t('logs.timestamps') }}
        </button>
        <button
          type="button"
          class="ghost small"
          :disabled="!visibleText"
          :title="hasFilter ? t('logs.copyTitleFiltered') : t('logs.copyTitle')"
          @click="copyLogs"
        >
          <Check v-if="copied" :size="11" />
          <Copy v-else :size="11" />
          {{ copied ? t('logs.copied') : hasFilter ? t('logs.copyFiltered') : t('logs.copy') }}
        </button>
        <button
          type="button"
          class="ghost small"
          :disabled="!visibleText"
          :title="hasFilter ? t('logs.downloadTitleFiltered') : t('logs.downloadTitle')"
          @click="downloadLogs"
        >
          <Download :size="11" /> {{ t('logs.auto.a479c9c3') }} </button>
      </div>
    </div>

    <div class="logs-searchbar">
      <label class="logs-search">
        <Search :size="11" />
        <input
          v-model="query"
          type="search"
          :placeholder="t('logs.auto.db17e5c3')"
          :aria-label="t('logs.auto.9cf55521')"
          spellcheck="false"
          autocomplete="off"
        />
        <button
          v-if="query"
          type="button"
          class="logs-search-clear"
          :aria-label="t('logs.auto.f686419c')"
          :title="t('logs.auto.b667d6f9')"
          @click="query = ''"
        >
          <X :size="10" />
        </button>
      </label>
      <div class="logs-severity" role="tablist" :aria-label="t('logs.auto.52ff8a2d')">
        <button
          type="button"
          role="tab"
          :aria-selected="severity === 'all'"
          :class="{ active: severity === 'all' }"
          @click="setSeverity('all')"
        > {{ t('logs.auto.6a720856') }} </button>
        <button
          type="button"
          role="tab"
          :aria-selected="severity === 'error'"
          :class="{ active: severity === 'error' }"
          @click="setSeverity('error')"
        > {{ t('logs.auto.805e86a8') }}<span v-if="filtered.errorCount" class="logs-sev-count">{{ filtered.errorCount }}</span>
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="severity === 'warning'"
          :class="{ active: severity === 'warning' }"
          @click="setSeverity('warning')"
        > {{ t('logs.auto.1430f976') }}<span v-if="filtered.warningCount" class="logs-sev-count">{{ filtered.warningCount }}</span>
        </button>
      </div>
      <span class="logs-match-count">
        <template v-if="hasFilter">
          {{ filtered.matched }} / {{ filtered.total }} {{ t('logs.auto.8525aaa8') }} </template>
        <template v-else>{{ filtered.total }} {{ t('logs.auto.8525aaa8') }}</template>
      </span>
      <button
        type="button"
        class="ghost small logs-wrap-toggle"
        :class="{ active: wrap }"
        :aria-pressed="wrap"
        :title="wrap ? t('logs.disableWrap') : t('logs.wrapLong')"
        @click="wrap = !wrap"
      >
        <WrapText :size="11" />
        {{ wrap ? t('logs.wrapOn') : t('logs.wrapOff') }}
      </button>
    </div>

    <p v-if="error" class="banner error-banner logs-error">{{ error }}</p>
    <div
      ref="pre"
      :class="['logs', { 'logs-wrap': wrap }]"
      role="log"
      aria-live="off"
      @scroll="onScroll"
    >
      <template v-if="loading && !text">
        <div class="log-line logs-empty">{{ t('logs.auto.33ce4174') }}</div>
      </template>
      <template v-else-if="!text">
        <div class="log-line logs-empty">{{ t('logs.auto.800c9b19') }}</div>
      </template>
      <template v-else-if="hasFilter && !filtered.matched">
        <div class="log-line logs-empty">{{ emptyFilterMessage }}</div>
      </template>
      <template v-else>
        <div v-for="row in displayRows" :key="row.key" class="log-line">
          <template v-for="(seg, i) in row.segments" :key="i">
            <mark v-if="seg.match" class="log-match">{{ seg.text }}</mark>
            <template v-else>{{ seg.text }}</template>
          </template>
        </div>
      </template>
    </div>
  </div>
</template>
