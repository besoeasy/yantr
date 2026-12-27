<script setup>
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Check,
  ChevronDown,
  Database,
  EyeOff,
  Moon,
  Palette,
  RadioTower,
  Sun,
} from '@lucide/vue'
import {
  fingerprint,
  restoreMachine,
  state,
} from '../composables/useDashboard.js'
import { timeAgo } from '../lib/time.js'
import { formatLatency, latencyTone } from '../lib/latency.js'
import { normalizeRelayList } from '../lib/relaySync.js'
import { formatBytes } from '../lib/machineMetrics.js'
import { OFFLINE_RETENTION_MS } from '../lib/machineRetention.js'
import { eventCacheStats } from '../lib/eventCache.js'
import { setTheme, theme } from '../composables/useTheme.js'
import { SUPPORTED_LOCALES } from '../i18n/locales.js'
import { setLocale } from '../i18n/index.js'
import SettingsRelayCard from '../components/SettingsRelayCard.vue'
import SettingsLocalRabtaCard from '../components/SettingsLocalRabtaCard.vue'
import SettingsCacheCard from '../components/SettingsCacheCard.vue'

const { t, locale } = useI18n()

const openSection = ref('connection')
function toggleSection(key) {
  openSection.value = openSection.value === key ? '' : key
}

// ── Status cards ──────────────────────────────────────────────────────────
const relayList = computed(() => normalizeRelayList(state.relay))
const relayStatusText = computed(() =>
  state.relayError
    ? t('settings.statusError')
    : state.relayConnected
      ? t('settings.statusConnected')
      : t('settings.statusWaiting'),
)
const relayOk = computed(() => Boolean(state.relayConnected && !state.relayError))
const relayAvgLabel = computed(() =>
  Number.isFinite(state.relayLatencyMs) ? formatLatency(state.relayLatencyMs) : null,
)
const latencyBars = computed(() => {
  const shown = relayList.value.slice(0, 3)
  const max = shown.reduce((acc, relay) => {
    const ms = Number(state.relayLatencies[relay])
    return Number.isFinite(ms) && ms > acc ? ms : acc
  }, 0)
  return shown.map((relay) => {
    const ms = Number(state.relayLatencies[relay])
    return {
      url: relay.replace(/^https?:\/\//, ''),
      label: Number.isFinite(ms) ? formatLatency(ms) : '—',
      tone: latencyTone(ms),
      width: Number.isFinite(ms) && max > 0 ? Math.max(8, Math.round((ms / max) * 100)) : 0,
    }
  })
})

const cacheStats = ref({ entries: 0, bytes: 0 })
async function refreshCacheStats() {
  cacheStats.value = await eventCacheStats()
}
onMounted(() => void refreshCacheStats())
const cacheSizeLabel = computed(() => formatBytes(cacheStats.value.bytes, 1))

const hiddenOldestTs = computed(() => {
  let oldest = 0
  for (const entry of state.ignored) {
    if (entry.lastSeen && (!oldest || entry.lastSeen < oldest)) oldest = entry.lastSeen
  }
  return oldest || null
})
const hiddenRetentionPct = computed(() => {
  if (!hiddenOldestTs.value) return 0
  const age = state.now - hiddenOldestTs.value
  return Math.min(100, Math.round((age / OFFLINE_RETENTION_MS) * 100))
})

const localeNative = computed(
  () => SUPPORTED_LOCALES.find((item) => item.code === locale.value)?.native || locale.value,
)
const themeLabel = computed(() =>
  theme.value === 'dark' ? t('settings.themeDark') : t('settings.themeLight'),
)
function onLocaleSelect(event) {
  setLocale(event.target.value)
}

// ── Accordion summaries ───────────────────────────────────────────────────
const connectionSummary = computed(() =>
  relayAvgLabel.value ? `${relayStatusText.value} · ${relayAvgLabel.value}` : relayStatusText.value,
)
const appearanceSummary = computed(() => `${themeLabel.value} · ${localeNative.value}`)
const storageSummary = computed(
  () => `${cacheSizeLabel.value} · ${t('settings.eventCache.entries', { n: cacheStats.value.entries })}`,
)
const hiddenSummary = computed(() =>
  state.ignored.length ? `${state.ignored.length} · ${t('settings.hiddenNodesCopy')}` : t('settings.noHiddenNodes'),
)
</script>

<template>
  <div class="page settings-page">
    <header class="settings-hero">
      <h2>{{ t('settings.title') }}</h2>
      <p>{{ t('settings.subtitle') }}</p>
    </header>

    <div class="settings-status-grid">
      <div class="card settings-status-card">
        <span class="settings-status-label">{{ t('settings.relay') }}</span>
        <span class="settings-status-big">
          <span :class="relayOk ? 'dot-live' : 'dot-idle'" aria-hidden="true" />
          <strong :class="{ 'settings-status-alert': state.relayError }">{{ relayStatusText }}</strong>
        </span>
        <span v-if="relayAvgLabel" class="muted tiny">{{ t('settings.avgLatency', { latency: relayAvgLabel }) }}</span>
        <div v-if="latencyBars.length" class="settings-status-bars">
          <div v-for="bar in latencyBars" :key="bar.url" class="settings-status-bar-row">
            <span class="mono settings-status-bar-url" :title="bar.url">{{ bar.url }}</span>
            <span class="settings-status-bar-track" aria-hidden="true">
              <i :class="bar.tone" :style="{ width: `${bar.width}%` }" />
            </span>
            <span :class="['mono muted settings-status-bar-ms', bar.tone]">{{ bar.label }}</span>
          </div>
        </div>
        <span v-else class="muted tiny">{{ t('settings.waitingPoll') }}</span>
      </div>

      <div class="card settings-status-card">
        <span class="settings-status-label">{{ t('settings.eventCache.title') }}</span>
        <strong class="settings-status-value">{{ cacheSizeLabel }}</strong>
        <span class="muted tiny">{{ t('settings.eventCache.entries', { n: cacheStats.entries }) }}</span>
        <span class="muted tiny">{{ t('settings.eventCache.size', { size: cacheSizeLabel }) }}</span>
      </div>

      <div class="card settings-status-card">
        <span class="settings-status-label">{{ t('settings.hiddenNodes') }}</span>
        <strong class="settings-status-value">{{ state.ignored.length }}</strong>
        <div v-if="hiddenOldestTs" class="settings-status-bar-track" aria-hidden="true">
          <i class="warn" :style="{ width: `${hiddenRetentionPct}%` }" />
        </div>
        <span v-if="hiddenOldestTs" class="muted tiny">
          {{ t('settings.lastSeen', { time: timeAgo(hiddenOldestTs, state.now) }) }}
        </span>
        <span v-else class="muted tiny">{{ t('settings.noHiddenNodes') }}</span>
      </div>

      <div class="card settings-status-card">
        <span class="settings-status-label">{{ t('settings.appearance') }}</span>
        <div class="mv-seg mv-seg-mini settings-theme-seg" role="group" :aria-label="t('settings.themeAria')">
          <button type="button" :aria-pressed="theme === 'light'" @click="setTheme('light')">
            <Sun :size="12" />
            {{ t('settings.themeLight') }}
          </button>
          <button type="button" :aria-pressed="theme === 'dark'" @click="setTheme('dark')">
            <Moon :size="12" />
            {{ t('settings.themeDark') }}
          </button>
        </div>
        <label class="settings-locale-select">
          <span>{{ t('language.title') }}</span>
          <select :value="locale" :aria-label="t('language.label')" @change="onLocaleSelect">
            <option v-for="item in SUPPORTED_LOCALES" :key="item.code" :value="item.code">
              {{ item.native }}
            </option>
          </select>
        </label>
      </div>
    </div>

    <section class="settings-acc" :aria-label="t('settings.relay')">
      <button
        type="button"
        class="settings-acc-head"
        :aria-expanded="openSection === 'connection'"
        @click="toggleSection('connection')"
      >
        <span class="tile"><RadioTower :size="15" /></span>
        <span class="settings-acc-title">{{ t('settings.relay') }}</span>
        <span class="settings-acc-sum">{{ connectionSummary }}</span>
        <ChevronDown :size="15" class="settings-acc-car" aria-hidden="true" />
      </button>
      <div v-if="openSection === 'connection'" class="settings-acc-body">
        <SettingsRelayCard />
        <SettingsLocalRabtaCard />
      </div>
    </section>

    <section class="settings-acc" :aria-label="t('settings.appearance')">
      <button
        type="button"
        class="settings-acc-head"
        :aria-expanded="openSection === 'appearance'"
        @click="toggleSection('appearance')"
      >
        <span class="tile"><Palette :size="15" /></span>
        <span class="settings-acc-title">{{ t('settings.appearance') }}</span>
        <span class="settings-acc-sum">{{ appearanceSummary }}</span>
        <ChevronDown :size="15" class="settings-acc-car" aria-hidden="true" />
      </button>
      <div v-if="openSection === 'appearance'" class="settings-acc-body">
        <div class="theme-preview-choice" role="group" :aria-label="t('settings.themeAria')">
          <button
            type="button"
            :class="['theme-preview-option', { active: theme === 'light' }]"
            :aria-pressed="theme === 'light'"
            @click="setTheme('light')"
          >
            <span class="theme-preview-window is-light" aria-hidden="true">
              <span class="theme-preview-side"><i /><i /><i /></span>
              <span class="theme-preview-main"><i /><i /><i /></span>
            </span>
            <span class="theme-preview-label">
              <span>
                <strong>{{ t('settings.themeLight') }}</strong>
                <small>{{ t('settings.themeLightSub') }}</small>
              </span>
              <Check v-if="theme === 'light'" :size="14" class="theme-preview-check" />
            </span>
          </button>
          <button
            type="button"
            :class="['theme-preview-option', { active: theme === 'dark' }]"
            :aria-pressed="theme === 'dark'"
            @click="setTheme('dark')"
          >
            <span class="theme-preview-window is-dark" aria-hidden="true">
              <span class="theme-preview-side"><i /><i /><i /></span>
              <span class="theme-preview-main"><i /><i /><i /></span>
            </span>
            <span class="theme-preview-label">
              <span>
                <strong>{{ t('settings.themeDark') }}</strong>
                <small>{{ t('settings.themeDarkSub') }}</small>
              </span>
              <Check v-if="theme === 'dark'" :size="14" class="theme-preview-check" />
            </span>
          </button>
        </div>

        <div class="settings-divider" />

        <div class="settings-subhead">
          <strong>{{ t('language.title') }}</strong>
          <p class="muted tiny">{{ t('language.description') }}</p>
        </div>
        <div class="language-grid" role="radiogroup" :aria-label="t('language.label')">
          <button
            v-for="item in SUPPORTED_LOCALES"
            :key="item.code"
            type="button"
            role="radio"
            :aria-checked="item.code === locale"
            :class="['language-option', { active: item.code === locale }]"
            :lang="item.code"
            @click="setLocale(item.code)"
          >
            <span class="language-option-flag" aria-hidden="true">{{ item.flag }}</span>
            <span class="language-option-meta">
              <span class="language-option-native">{{ item.native }}</span>
              <span class="language-option-english">{{ item.english }}</span>
            </span>
            <Check v-if="item.code === locale" :size="13" class="language-option-check" />
          </button>
        </div>
      </div>
    </section>

    <section class="settings-acc" :aria-label="t('settings.eventCache.title')">
      <button
        type="button"
        class="settings-acc-head"
        :aria-expanded="openSection === 'storage'"
        @click="toggleSection('storage')"
      >
        <span class="tile"><Database :size="15" /></span>
        <span class="settings-acc-title">{{ t('settings.eventCache.title') }}</span>
        <span class="settings-acc-sum">{{ storageSummary }}</span>
        <ChevronDown :size="15" class="settings-acc-car" aria-hidden="true" />
      </button>
      <div v-if="openSection === 'storage'" class="settings-acc-body">
        <SettingsCacheCard @changed="refreshCacheStats" />
      </div>
    </section>

    <section class="settings-acc" :aria-label="t('settings.hiddenNodes')">
      <button
        type="button"
        class="settings-acc-head"
        :aria-expanded="openSection === 'hidden'"
        @click="toggleSection('hidden')"
      >
        <span class="tile"><EyeOff :size="15" /></span>
        <span class="settings-acc-title">{{ t('settings.hiddenNodes') }}</span>
        <span class="settings-acc-sum">{{ hiddenSummary }}</span>
        <ChevronDown :size="15" class="settings-acc-car" aria-hidden="true" />
      </button>
      <div v-if="openSection === 'hidden'" class="settings-acc-body">
        <p class="muted tiny settings-acc-copy">
          {{ state.ignored.length ? t('settings.hiddenNodesCopy') : t('settings.noHiddenNodes') }}
        </p>
        <ul v-if="state.ignored.length" class="ignored-list">
          <li v-for="entry in state.ignored" :key="entry.key">
            <div class="ignored-node">
              <strong>{{ entry.name || fingerprint(entry.key) }}</strong>
              <span class="muted tiny">
                <code :title="entry.key">{{ fingerprint(entry.key) }}</code>
                <template v-if="entry.lastSeen">
                  · {{ t('settings.lastSeen', { time: timeAgo(entry.lastSeen, state.now) }) }}
                </template>
              </span>
            </div>
            <button type="button" class="ghost small" @click="restoreMachine(entry.key)">
              {{ t('settings.restore') }}
            </button>
          </li>
        </ul>
      </div>
    </section>
  </div>
</template>
