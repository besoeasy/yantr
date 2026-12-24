<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Clock, Plus, RadioTower, RefreshCw, Trash2, TriangleAlert } from '@lucide/vue'
import { fingerprint, relayEmpty, state, syncRelaysNow } from '../composables/useDashboard.js'
import { compactDuration, timeAgo } from '../lib/time.js'
import { formatLatency, latencyTone } from '../lib/latency.js'
import {
  formatRelayRevisionTitle,
  isValidRelayUrl,
  normalizeRelayList,
  relayRevisionDrift,
  relayRevisionToMs,
  relayTransitionSummary,
} from '../lib/relaySync.js'

const { t } = useI18n()

const relayList = computed(() => normalizeRelayList(state.relay))
const relayProfiles = computed(() => {
  const out = {}
  for (const machine of state.machines) {
    const profile = state.snapshots[machine.publicKey] || machine.summary
    if (profile) out[machine.publicKey] = profile
  }
  return out
})
const relayTransitionState = computed(() =>
  relayTransitionSummary(
    state.relay,
    state.discoveryRelays,
    state.machines,
    relayProfiles.value,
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

const maxLatencyMs = computed(() => {
  let max = 0
  for (const relay of relayList.value) {
    const ms = Number(state.relayLatencies[relay])
    if (Number.isFinite(ms) && ms > max) max = ms
  }
  return max
})

function relayLatency(relay) {
  const ms = state.relayLatencies[relay]
  return Number.isFinite(ms) ? formatLatency(ms) : '—'
}

function relayLatencyWidth(relay) {
  const ms = Number(state.relayLatencies[relay])
  if (!Number.isFinite(ms) || maxLatencyMs.value <= 0) return 0
  return Math.max(8, Math.round((ms / maxLatencyMs.value) * 100))
}

const relayRevLabel = computed(() => {
  const ms = relayRevisionToMs(state.relayRev)
  return ms ? timeAgo(ms, state.now) : `#${state.relayRev}`
})
const relayRevTitle = computed(() => formatRelayRevisionTitle(state.relayRev))
const driftedNodes = computed(() =>
  state.machines.filter((m) =>
    relayRevisionDrift(
      state.snapshots[m.publicKey]?.relay_rev ?? m.summary?.relay_rev,
      state.relayRev,
    ).drifted,
  ),
)
const driftedNames = computed(() =>
  driftedNodes.value.map((m) => m.name || fingerprint(m.publicKey)).join(', '),
)

function relayLatencyClass(relay) {
  return latencyTone(state.relayLatencies[relay])
}
</script>

<template>
  <section id="settings-relay" class="card settings-card">
    <div class="card-head settings-card-head">
      <div class="settings-card-title">
        <span class="tile"><RadioTower :size="15" /></span>
        <div>
          <h3>{{ t('settings.relay') }}</h3>
          <p class="muted tiny" :title="relayRevTitle">
            {{ t('settings.relayRevision', { rev: relayRevLabel }) }}
            <template v-if="state.discoveryRelays.length">
              · {{ t('settings.relayTransition', { n: state.discoveryRelays.length, rev: relayRevLabel }) }}
            </template>
          </p>
        </div>
      </div>
      <span :class="['pill', { ok: state.relayConnected && !state.relayError }]">
        <span :class="state.relayError ? 'dot-idle' : state.relayConnected ? 'dot-live' : 'dot-idle'" />
        {{
          state.relayError
            ? t('settings.statusError')
            : state.relayConnected
              ? t('settings.statusConnected')
              : t('settings.statusWaiting')
        }}
      </span>
    </div>

    <p class="muted">
      <i18n-t keypath="settings.relayCopy">
        <template #bootstrap><code class="inline-code">BOOTSTRAP_NODES</code></template>
      </i18n-t>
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
      <span>{{ t('settings.relayEmptyWarning') }}</span>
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

    <div v-if="relayList.length" class="relay-chart">
      <div
        v-for="relay in relayList"
        :key="relay"
        class="relay-chart-row"
      >
        <div class="relay-chart-meta">
          <span class="relay-breakdown-url" :title="relay">
            {{ relay.replace(/^https?:\/\//, '') }}
          </span>
          <span :class="['relay-breakdown-ms', relayLatencyClass(relay)]">
            {{ relayLatency(relay) }}
          </span>
        </div>
        <div class="relay-chart-track" role="presentation">
          <i
            :class="relayLatencyClass(relay)"
            :style="{ width: `${relayLatencyWidth(relay)}%` }"
          />
        </div>
      </div>
    </div>

    <div v-if="driftedNodes.length" class="relay-warning" role="alert">
      <TriangleAlert :size="13" />
      <span style="flex: 1">
        {{ t('settings.relayDriftWarning', { n: driftedNodes.length, names: driftedNames }) }}
      </span>
      <button
        type="button"
        class="ghost small"
        :disabled="state.relaySyncing"
        @click="syncRelaysNow"
      >
        <RefreshCw :size="11" :class="{ spin: state.relaySyncing }" />
        {{ t('settings.relayDriftSyncNow') }}
      </button>
    </div>

    <div v-if="relayTransitionState.entries.length" class="relay-transition">
      <div class="relay-transition-head">
        <Clock :size="12" />
        <span :title="relayRevTitle">{{ t('settings.relayTransitionTitle', { rev: relayRevLabel }) }}</span>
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

    <p class="muted tiny relay-local-note">{{ t('settings.relayLocalNote') }}</p>
  </section>
</template>
