<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Clock, KeyRound, Moon, Plus, RadioTower, Sun, Trash2, TriangleAlert } from '@lucide/vue'
import {
  fingerprint,
  forgetIdentity,
  relayEmpty,
  restoreMachine,
  state,
} from '../composables/useDashboard.js'
import { openBackupModal } from '../composables/useShell.js'
import { compactDuration, timeAgo } from '../lib/time.js'
import { formatLatency, latencyTone } from '../lib/latency.js'
import { isValidRelayUrl, normalizeRelayList, relayTransitionSummary } from '../lib/relaySync.js'
import { setTheme, theme } from '../composables/useTheme.js'
import { SUPPORTED_LOCALES } from '../i18n/locales.js'
import { setLocale } from '../i18n/index.js'

const { t, locale } = useI18n()
const relayList = computed(() => normalizeRelayList(state.relay))
const relayTransitionState = computed(() =>
  relayTransitionSummary(
    state.relay,
    state.discoveryRelays,
    state.machines,
    state.snapshots,
    state.relayRev,
    state.now,
  ),
)

function rowsFromState() {
  const list = normalizeRelayList(state.relay)
  return list.length ? list : ['']
}

function rowsToRelay(rows) {
  return rows.map((row) => row.trim().replace(/\/+$/, '')).filter(Boolean).join(',')
}

const relayRows = ref(rowsFromState())
const invalidRows = computed(() =>
  relayRows.value.filter((row) => row.trim() && !isValidRelayUrl(row)),
)

function commitRelayRows() {
  if (invalidRows.value.length) return
  state.relay = rowsToRelay(relayRows.value)
}

function setRelayRow(index, value) {
  relayRows.value[index] = value
}

function addRelayRow() {
  relayRows.value.push('')
}

function removeRelayRow(index) {
  relayRows.value.splice(index, 1)
  if (!relayRows.value.length) relayRows.value.push('')
  commitRelayRows()
}

watch(
  () => state.relay,
  (value) => {
    if (value === rowsToRelay(relayRows.value)) return
    relayRows.value = rowsFromState()
  },
)

function relayLatency(relay) {
  const ms = state.relayLatencies[relay]
  return Number.isFinite(ms) ? formatLatency(ms) : '—'
}

function relayLatencyClass(relay) {
  return latencyTone(state.relayLatencies[relay])
}

function signOut() {
  const ok = window.confirm(t('settings.signOutConfirm'))
  if (!ok) return
  forgetIdentity()
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h2>{{ t('settings.title') }}</h2>
        <p class="page-sub">{{ t('settings.subtitle') }}</p>
      </div>
    </div>

    <div class="settings-grid">
      <section class="card">
        <div class="card-head">
          <h3>{{ t('settings.relay') }}</h3>
          <span :class="['pill', { ok: state.relayConnected && !state.relayError }]">
            <span :class="state.relayError ? 'dot-idle' : state.relayConnected ? 'dot-live' : 'dot-idle'" />
            {{ state.relayError ? t('settings.statusError') : state.relayConnected ? t('settings.statusConnected') : t('settings.statusWaiting') }}
          </span>
        </div>
        <p class="muted">
          <i18n-t keypath="settings.relayCopy">
            <template #bootstrap><code class="inline-code">BOOTSTRAP_NODES</code></template>
          </i18n-t>
        </p>
        <p class="muted tiny relay-revision">
          <RadioTower :size="11" />
          {{ t('settings.relayRevision', { rev: state.relayRev }) }}
          <template v-if="state.discoveryRelays.length">
            · {{ t('settings.relayTransition', { n: state.discoveryRelays.length, rev: state.relayRev }) }}
          </template>
        </p>
        <div class="field">
          <span>{{ t('settings.relayUrls') }}</span>
          <div class="relay-list">
            <div v-for="(relay, index) in relayRows" :key="index" class="relay-row">
              <input
                :value="relay"
                placeholder="https://rabta.space"
                spellcheck="false"
                :aria-label="t('settings.relayUrlAria', { n: index + 1 })"
                @input="setRelayRow(index, $event.target.value)"
                @change="commitRelayRows"
                @keydown.enter="$event.target.blur()"
              />
              <button
                type="button"
                class="icon-btn danger"
                :title="t('settings.removeRelay', { n: index + 1 })"
                :aria-label="t('settings.removeRelay', { n: index + 1 })"
                @click="removeRelayRow(index)"
              >
                <Trash2 :size="12" />
              </button>
            </div>
            <button type="button" class="ghost small" @click="addRelayRow">
              <Plus :size="11" />
              {{ t('settings.addRelay') }}
            </button>
          </div>
        </div>
        <div v-if="invalidRows.length" class="relay-warning" role="alert">
          <TriangleAlert :size="13" />
          <span>{{ t('settings.relayInvalid') }}</span>
        </div>
        <div v-else-if="relayEmpty" class="relay-warning" role="alert">
          <TriangleAlert :size="13" />
          <span>
            {{ t('settings.relayEmptyWarning') }}
          </span>
        </div>
        <p v-else-if="state.relayError" class="error tiny">{{ state.relayError }}</p>
        <p v-else class="muted tiny">
          <template v-if="state.relayConnected">
            {{ t('settings.connectedPolling') }}
            <template v-if="Number.isFinite(state.relayLatencyMs)">
              {{ t('settings.avgLatency', { latency: formatLatency(state.relayLatencyMs) }) }}
            </template>
          </template>
          <template v-else>{{ t('settings.waitingPoll') }}</template>
        </p>
        <p class="muted tiny relay-local-note">{{ t('settings.relayLocalNote') }}</p>
        <div v-if="relayTransitionState.entries.length" class="relay-transition">
          <div class="relay-transition-head">
            <Clock :size="12" />
            <span>{{ t('settings.relayTransitionTitle', { rev: state.relayRev }) }}</span>
          </div>
          <ul class="relay-transition-list">
            <li
              v-for="entry in relayTransitionState.entries"
              :key="entry.url"
              :class="['relay-transition-item', { active: entry.activeNodes.length }]"
            >
              <div class="relay-transition-row">
                <span class="relay-transition-url" :title="entry.url">
                  {{ entry.url.replace(/^https?:\/\//, '') }}
                </span>
                <span class="relay-transition-badge">
                  <template v-if="entry.activeNodes.length">
                    {{ t('settings.relayTransitionActiveNodes', { n: entry.activeNodes.length }) }}
                  </template>
                  <template v-else>{{ t('settings.relayTransitionIdle') }}</template>
                </span>
              </div>
              <div class="relay-transition-bar" role="presentation">
                <i :style="{ width: `${Math.round(entry.ratio * 100)}%` }" />
              </div>
              <span class="relay-transition-meta">
                {{ t('settings.relayTransitionAdded', { time: timeAgo(entry.addedAt, state.now) }) }}
                · {{ t('settings.relayTransitionRemaining', { time: compactDuration(entry.remainingMs) }) }}
              </span>
            </li>
          </ul>
          <p v-if="relayTransitionState.pending.length" class="muted tiny relay-transition-pending">
            {{ t('settings.relayTransitionPending', { n: relayTransitionState.pending.length }) }}
            <template
              v-for="(item, index) in relayTransitionState.pending"
              :key="item.machine.publicKey"
            >
              <span :title="item.snapshot?.active_relay || ''">
                {{ item.machine.name || fingerprint(item.machine.publicKey) }}
              </span><template v-if="index < relayTransitionState.pending.length - 1">, </template>
            </template>
          </p>
        </div>
        <div v-if="relayList.length > 1" class="relay-breakdown">
          <div v-for="relay in relayList" :key="relay" class="relay-latency-row">
            <span class="relay-breakdown-url" :title="relay">
              {{ relay.replace(/^https?:\/\//, '') }}
            </span>
            <span :class="['relay-breakdown-ms', relayLatencyClass(relay)]">
              {{ relayLatency(relay) }}
            </span>
          </div>
        </div>
      </section>

      <section class="card">
        <div class="card-head">
          <h3>{{ t('settings.appearance') }}</h3>
        </div>
        <p class="muted">{{ t('settings.appearanceDesc') }}</p>
        <div class="theme-choice" role="group" :aria-label="t('settings.themeAria')">
          <button
            type="button"
            :class="['theme-option', { active: theme === 'light' }]"
            @click="setTheme('light')"
          >
            <Sun :size="15" />
            <span>
              <strong>{{ t('settings.themeLight') }}</strong>
              <small>{{ t('settings.themeLightSub') }}</small>
            </span>
            <Check v-if="theme === 'light'" :size="13" />
          </button>
          <button
            type="button"
            :class="['theme-option', { active: theme === 'dark' }]"
            @click="setTheme('dark')"
          >
            <Moon :size="15" />
            <span>
              <strong>{{ t('settings.themeDark') }}</strong>
              <small>{{ t('settings.themeDarkSub') }}</small>
            </span>
            <Check v-if="theme === 'dark'" :size="13" />
          </button>
        </div>
      </section>

      <section class="card span-2">
        <div class="card-head">
          <h3>{{ t('language.title') }}</h3>
        </div>
        <p class="muted">{{ t('language.description') }}</p>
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
            <span class="language-option-meta">
              <span class="language-option-native">{{ item.native }}</span>
              <span class="language-option-english">{{ item.english }}</span>
            </span>
            <Check v-if="item.code === locale" :size="13" class="language-option-check" />
          </button>
        </div>
      </section>

      <section class="card span-2">
        <div class="card-head">
          <h3>{{ t('settings.panelKey') }}</h3>
          <button class="ghost small" @click="openBackupModal">
            <KeyRound :size="12" />
            {{ t('settings.backupPrivateKey') }}
          </button>
        </div>
        <p class="muted">
          {{ t('settings.panelKeyCopy') }}
        </p>
        <dl class="facts compact">
          <div>
            <dt>{{ t('settings.fingerprint') }}</dt>
            <dd><code>{{ fingerprint(state.identity.publicHex) }}</code></dd>
          </div>
        </dl>
        <pre class="key-block">{{ state.identity.publicHex }}</pre>
      </section>

      <section class="card">
        <h3>{{ t('settings.hiddenNodes') }}</h3>
        <p v-if="!state.ignored.length" class="muted">{{ t('settings.noHiddenNodes') }}</p>
        <template v-else>
          <p class="muted">
            {{ t('settings.hiddenNodesCopy') }}
          </p>
          <ul class="ignored-list">
            <li v-for="entry in state.ignored" :key="entry.key">
              <div class="ignored-node">
                <strong>{{ entry.name || fingerprint(entry.key) }}</strong>
                <span class="muted tiny">
                  <code :title="entry.key">{{ fingerprint(entry.key) }}</code>
                  <template v-if="entry.lastSeen"> · {{ t('settings.lastSeen', { time: timeAgo(entry.lastSeen, state.now) }) }}</template>
                </span>
              </div>
              <button class="ghost small" @click="restoreMachine(entry.key)">{{ t('settings.restore') }}</button>
            </li>
          </ul>
        </template>
      </section>

      <section class="card">
        <h3>{{ t('settings.thisBrowser') }}</h3>
        <p class="muted">
          {{ t('settings.thisBrowserCopy') }}
        </p>
        <div class="card-actions">
          <button class="ghost small danger" @click="signOut">{{ t('settings.signOutClear') }}</button>
        </div>
      </section>
    </div>
  </div>
</template>
