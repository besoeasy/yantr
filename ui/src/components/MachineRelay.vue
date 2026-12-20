<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw, TriangleAlert } from '@lucide/vue'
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
const nodeRevLabel = computed(() => formatRev(appliedRev.value))
const panelRevLabel = computed(() => formatRev(state.relayRev))
const nodeRevTitle = computed(() =>
  appliedRev.value ? formatRelayRevisionTitle(appliedRev.value) : t('nodePage.relayRevisionNotSet'),
)
const panelRevTitle = computed(() => formatRelayRevisionTitle(state.relayRev))
const revDrift = computed(() => relayRevisionDrift(appliedRev.value, state.relayRev))
const revDriftMessage = computed(() => {
  if (!revDrift.value.drifted) return ''
  const key = revDrift.value.direction === 'ahead' ? 'nodePage.relayDriftAhead' : 'nodePage.relayDriftBehind'
  return t(key, { duration: compactDuration(revDrift.value.driftMs) })
})
const revState = computed(() => {
  if (revDrift.value.drifted) return 'pending'
  if (Number(appliedRev.value) > 0 && Number(appliedRev.value) === Number(state.relayRev)) {
    return 'synced'
  }
  return 'unknown'
})
const revStateLabel = computed(() => {
  if (revState.value === 'synced') return t('nodePage.relaySynced')
  if (revState.value === 'pending') return t('nodePage.relayPending')
  return t('nodePage.relayUnknown')
})
const relays = computed(() =>
  Array.isArray(props.snapshot?.relays) ? props.snapshot.relays : [],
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
  <section
    class="mv-card mv-relay mv-reveal"
    :class="`is-${syncStatus}`"
    style="--i: 7"
    :aria-label="t('nodePage.relayCard')"
  >
    <header class="mv-card-head">
      <h3 class="mv-eyebrow mv-relay-title">
        {{ t('nodePage.relayCard') }}
      </h3>
      <span :class="['mv-relay-status', `is-${syncStatus}`]">
        <RefreshCw :size="10" :class="{ spin: syncStatus === 'pending' }" />
        {{ statusLabel }}
      </span>
    </header>

    <div class="mv-relay-main">
      <strong class="mv-relay-primary mono" :title="activeUrl || t('nodePage.relayUnknown')">
        {{ activeLabel }}
      </strong>
      <span class="muted tiny" :title="relays.join(', ') || t('nodePage.relayUnknown')">
        {{ relays.length }} · {{ t('nodePage.relayList') }}
      </span>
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

  <section
    class="mv-card mv-relay mv-reveal"
    :class="`is-${revState}`"
    style="--i: 8"
    :aria-label="t('nodePage.relayRevision')"
  >
    <header class="mv-card-head">
      <h3 class="mv-eyebrow mv-relay-title">
        {{ t('nodePage.relayRevision') }}
      </h3>
      <span :class="['mv-relay-status', `is-${revState}`]">
        <TriangleAlert v-if="revDrift.drifted" :size="10" />
        <RefreshCw v-else :size="10" />
        {{ revStateLabel }}
      </span>
    </header>

    <div class="mv-relay-main">
      <strong class="mv-relay-primary mv-num" :title="`${t('nodePage.relayRevisionNode')}: ${nodeRevTitle}\n${t('nodePage.relayRevisionPanel')}: ${panelRevTitle}`">
        {{ nodeRevLabel }} / {{ panelRevLabel }}
      </strong>
      <span class="muted tiny">
        {{ t('nodePage.relayRevisionNode') }} / {{ t('nodePage.relayRevisionPanel') }}
      </span>
    </div>

    <div v-if="revDrift.drifted" class="relay-warning" role="alert">
      <TriangleAlert :size="13" />
      <span>{{ revDriftMessage }}</span>
    </div>
  </section>
</template>

<style scoped>
.mv-relay {
  --app-hue: 215;
  position: relative;
  border: 0;
  border-radius: 0;
  background: transparent;
  overflow: hidden;
  transition: background 0.18s ease, transform 0.18s ease;
}
.mv-relay.is-synced { --app-hue: 158; }
.mv-relay.is-pending { --app-hue: 38; }
.mv-relay::before {
  content: '';
  position: absolute;
  inset: 0 0 auto;
  height: 2px;
  background: hsl(var(--app-hue, 158) 65% 48%);
  opacity: 0.65;
  transition: opacity 0.18s ease;
}
.mv-relay:hover {
  border-color: transparent;
  background: var(--panel);
  transform: translateY(-1px);
}
.mv-relay:hover::before { opacity: 1; }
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
  background: transparent;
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
.mv-relay-main {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
  margin-top: auto;
}
.mv-relay-primary {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.9375rem;
  font-weight: 650;
  letter-spacing: -0.025em;
  color: var(--text);
}
.mv-relay-actions {
  display: flex;
  justify-content: flex-end;
}
.mv-relay-actions button {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
@keyframes mv-relay-spin { to { transform: rotate(360deg); } }
</style>
