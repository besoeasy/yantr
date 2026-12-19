<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { RadioTower, RefreshCw, TriangleAlert } from '@lucide/vue'
import {
  formatRelayRevisionTitle,
  relayRevisionDrift,
  relayRevisionToMs,
  relaySyncState,
} from '../lib/relaySync.js'
import { compactDuration, timeAgo } from '../lib/time.js'
import { state, syncRelaysNow } from '../composables/useDashboard.js'

const props = defineProps({
  snapshot: { type: Object, default: null },
})

const { t } = useI18n()

const activeUrl = computed(() => String(props.snapshot?.active_relay || ''))
const activeLabel = computed(() => activeUrl.value.replace(/^https?:\/\//, '') || '—')
const appliedRev = computed(() => props.snapshot?.relay_rev ?? null)
function formatRev(rev) {
  if (rev == null || rev === '' || Number(rev) === 0) return t('nodePage.relayRevisionNotSet')
  const ms = relayRevisionToMs(rev)
  if (!ms) return `#${rev}`
  return timeAgo(ms, state.now)
}
const revSummary = computed(() => {
  const nodeLabel = formatRev(appliedRev.value)
  const panelLabel = formatRev(state.relayRev)
  if (Number(appliedRev.value) > 0 && Number(appliedRev.value) === Number(state.relayRev)) {
    return `${panelLabel} · ${t('nodePage.relaySynced')}`
  }
  return `${nodeLabel} / ${panelLabel}`
})
const revDrift = computed(() => relayRevisionDrift(appliedRev.value, state.relayRev))
const revDriftMessage = computed(() => {
  if (!revDrift.value.drifted) return ''
  const key = revDrift.value.direction === 'ahead' ? 'nodePage.relayDriftAhead' : 'nodePage.relayDriftBehind'
  return t(key, { duration: compactDuration(revDrift.value.driftMs) })
})
const revTitle = computed(() => {
  const node = appliedRev.value ? formatRelayRevisionTitle(appliedRev.value) : t('nodePage.relayRevisionNotSet')
  const panel = formatRelayRevisionTitle(state.relayRev)
  return `${t('nodePage.relayRevisionNode')}: ${node}\n${t('nodePage.relayRevisionPanel')}: ${panel}`
})
const relays = computed(() =>
  Array.isArray(props.snapshot?.relays)
    ? props.snapshot.relays.map((url) => ({
        url,
        label: String(url).replace(/^https?:\/\//, ''),
        active: activeUrl.value && String(url) === activeUrl.value,
      }))
    : [],
)
const syncStatus = computed(() =>
  relaySyncState(props.snapshot, state.relayRev, state.relay),
)
const statusLabel = computed(() => {
  if (syncStatus.value === 'synced') return t('nodePage.relaySynced')
  if (syncStatus.value === 'pending') return t('nodePage.relayPending')
  return t('nodePage.relayUnknown')
})
</script>

<template>
  <section class="mv-card mv-relay mv-reveal" style="--i: 7" :aria-label="t('nodePage.relayCard')">
    <header class="mv-card-head">
      <div>
        <h3 class="mv-eyebrow mv-relay-title">
          <RadioTower :size="12" />
          {{ t('nodePage.relayCard') }}
        </h3>
        <p class="mv-card-sub">{{ t('nodePage.relayCardSub') }}</p>
      </div>
      <span :class="['mv-relay-status', `is-${syncStatus}`]">
        <RefreshCw :size="11" :class="{ spin: syncStatus === 'pending' }" />
        {{ statusLabel }}
      </span>
    </header>

    <div class="mv-relay-grid">
      <div class="mv-relay-item" :title="activeUrl || t('nodePage.relayUnknown')">
        <span class="mv-relay-label">{{ t('nodePage.relayActive') }}</span>
        <strong class="mv-relay-value mono">{{ activeLabel }}</strong>
      </div>
      <div class="mv-relay-item" :title="revTitle">
        <span class="mv-relay-label">{{ t('nodePage.relayRevision') }}</span>
        <strong class="mv-relay-value">{{ revSummary }}</strong>
        <span class="mv-relay-hint">{{ t('nodePage.relayRevisionHint') }}</span>
      </div>
    </div>

    <div v-if="revDrift.drifted" class="relay-warning" role="alert">
      <TriangleAlert :size="13" />
      <span>{{ revDriftMessage }}</span>
    </div>

    <div class="mv-relay-actions">
      <button
        type="button"
        class="ghost small"
        :disabled="state.relaySyncing"
        @click="syncRelaysNow"
      >
        <RefreshCw :size="11" :class="{ spin: state.relaySyncing }" />
        {{ t('nodePage.relaySyncNow') }}
      </button>
    </div>
  </section>

  <section class="mv-card mv-relay mv-reveal" style="--i: 8" :aria-label="t('nodePage.relayList')">
    <header class="mv-card-head">
      <div>
        <h3 class="mv-eyebrow mv-relay-title">
          <RadioTower :size="12" />
          {{ t('nodePage.relayList') }}
        </h3>
        <p class="mv-card-sub">{{ activeLabel }}</p>
      </div>
      <span class="pill mv-num">{{ relays.length }}</span>
    </header>

    <ul v-if="relays.length" class="mv-relay-grid mv-relay-list">
      <li
        v-for="relay in relays"
        :key="relay.url"
        class="mv-relay-item mv-relay-row-item"
        :title="relay.url"
      >
        <span :class="relay.active ? 'dot-live' : 'dot-idle'" aria-hidden="true" />
        <strong class="mv-relay-value mono">{{ relay.label }}</strong>
        <span v-if="relay.active" class="pill ok mv-relay-active-pill">
          {{ t('nodePage.relayActive') }}
        </span>
      </li>
    </ul>
    <p v-else class="muted tiny">{{ t('nodePage.relayUnknown') }}</p>
  </section>
</template>

<style scoped>
.mv-relay-title { display: inline-flex; align-items: center; gap: 6px; }
.mv-relay-title svg { color: var(--accent-strong); }
.mv-relay-status {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 8px;
  border: 1px solid var(--border);
  border-radius: 999px;
  font-size: 0.65625rem;
  font-weight: 600;
  color: var(--muted);
  background: var(--panel);
  flex: none;
  transition: color 0.18s ease, border-color 0.18s ease, background-color 0.18s ease;
}
.mv-relay-status.is-synced {
  color: var(--ok);
  border-color: color-mix(in srgb, var(--ok) 45%, var(--border));
  background: color-mix(in srgb, var(--ok) 8%, transparent);
}
.mv-relay-status.is-pending {
  color: var(--warn);
  border-color: color-mix(in srgb, var(--warn) 45%, var(--border));
  background: color-mix(in srgb, var(--warn) 8%, transparent);
}
.mv-relay-status svg { flex: none; }
.mv-relay-status .spin,
.mv-relay-actions .spin { animation: mv-relay-spin 1.1s linear infinite; }
.mv-relay-actions {
  display: flex;
  justify-content: flex-end;
  margin-top: auto;
}
.mv-relay-actions button {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
@keyframes mv-relay-spin { to { transform: rotate(360deg); } }
.mv-relay-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1px;
  background: var(--border);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  overflow: hidden;
}
.mv-relay-list {
  list-style: none;
  margin: 0;
  padding: 0;
}
.mv-relay-item {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
  padding: 10px 12px;
  background: var(--bg);
  transition: background 0.16s ease;
}
.mv-relay-row-item {
  flex-direction: row;
  align-items: center;
  gap: 8px;
}
.mv-relay-row-item .dot-idle { width: 5px; height: 5px; flex: none; }
.mv-relay-row-item .dot-live { flex: none; }
.mv-relay-row-item .mv-relay-value { flex: 1; }
.mv-relay-active-pill { flex: none; }
.mv-relay-item:hover {
  background: var(--panel);
}
.mv-relay-label {
  font-size: max(9.5px, 0.5625rem);
  font-weight: 650;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  color: var(--muted);
}
.mv-relay-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.71875rem;
  font-weight: 550;
}
.mv-relay-hint {
  font-size: 0.625rem;
  line-height: 1.35;
  color: var(--subtle);
}
</style>
