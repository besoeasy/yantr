<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Clock, RadioTower, RefreshCw, TriangleAlert } from '@lucide/vue'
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
    class="relay-card"
    :class="`is-${syncStatus}`"
    :aria-label="t('nodePage.relayCard')"
  >
    <div class="relay-card-head">
      <span class="relay-card-label">
        <RadioTower :size="12" aria-hidden="true" />
        {{ t('nodePage.relayCard') }}
      </span>
      <span :class="['fcard-status-pill', syncStatus === 'synced' ? 'healthy' : syncStatus === 'pending' ? 'warn' : 'offline']">
        <Check v-if="syncStatus === 'synced'" :size="10" aria-hidden="true" />
        <RefreshCw v-else :size="10" :class="{ spin: syncStatus === 'pending' }" aria-hidden="true" />
        {{ statusLabel }}
      </span>
    </div>

    <div class="relay-card-value-row">
      <strong class="relay-card-value mono" :title="activeUrl || t('nodePage.relayUnknown')">
        {{ activeLabel }}
      </strong>
    </div>

    <div class="relay-card-foot">
      <span class="relay-card-meta" :title="relays.join(', ') || t('nodePage.relayUnknown')">
        {{ relays.length }} · {{ t('nodePage.relayList') }}
      </span>
      <button
        type="button"
        class="ghost small relay-sync-btn"
        :disabled="state.relaySyncing"
        @click="syncRelaysNow"
      >
        <RefreshCw :size="11" :class="{ spin: state.relaySyncing }" />
        {{ t('nodePage.relaySyncNow') }}
      </button>
    </div>
  </section>

  <section
    class="relay-card"
    :class="`is-${revState}`"
    :aria-label="t('nodePage.relayRevision')"
  >
    <div class="relay-card-head">
      <span class="relay-card-label">
        <Clock :size="12" aria-hidden="true" />
        {{ t('nodePage.relayRevision') }}
      </span>
      <span :class="['fcard-status-pill', revState === 'synced' ? 'healthy' : revState === 'pending' ? 'warn' : 'offline']">
        <TriangleAlert v-if="revDrift.drifted" :size="10" aria-hidden="true" />
        <Check v-else-if="revState === 'synced'" :size="10" aria-hidden="true" />
        <RefreshCw v-else :size="10" aria-hidden="true" />
        {{ revStateLabel }}
      </span>
    </div>

    <div class="relay-card-value-row">
      <strong
        class="relay-card-value mv-num"
        :title="`${t('nodePage.relayRevisionNode')}: ${nodeRevTitle}\n${t('nodePage.relayRevisionPanel')}: ${panelRevTitle}`"
      >
        {{ nodeRevLabel }} / {{ panelRevLabel }}
      </strong>
    </div>

    <div v-if="revDrift.drifted" class="relay-warning" role="alert">
      <TriangleAlert :size="13" />
      <span>{{ revDriftMessage }}</span>
    </div>
    <div v-else class="relay-card-foot">
      <span class="relay-card-meta">
        {{ t('nodePage.relayRevisionNode') }} / {{ t('nodePage.relayRevisionPanel') }}
      </span>
    </div>
  </section>
</template>

<style scoped>
.relay-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 16px;
  border: 1px solid var(--border-card);
  border-radius: var(--radius-lg);
  background: var(--surface-card);
  box-shadow: var(--card-sheen), var(--shadow-card);
  min-width: 0;
  transition: border-color 0.2s ease, box-shadow 0.22s ease, transform 0.2s cubic-bezier(0.22, 1, 0.36, 1);
}

.relay-card:hover {
  border-color: var(--border-card-hover);
  box-shadow: var(--card-sheen), var(--shadow-card-hover);
  transform: translateY(-2px);
}

.relay-card.is-pending {
  border-color: color-mix(in srgb, var(--warn) 32%, var(--border-card));
}

.relay-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.relay-card-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: max(11px, 0.625rem);
  font-weight: 600;
  color: var(--muted);
  min-width: 0;
}

.relay-card-label svg {
  flex: none;
}

.relay-card-head .fcard-status-pill {
  gap: 4px;
  flex: none;
}

.relay-card-value-row {
  display: flex;
  align-items: baseline;
  min-width: 0;
}

.relay-card-value {
  font-size: 1.25rem;
  font-weight: 650;
  letter-spacing: -0.03em;
  line-height: 1.2;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.relay-card-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: auto;
  padding-top: 10px;
  border-top: 1px solid color-mix(in srgb, var(--border) 55%, transparent);
}

.relay-card-meta {
  font-size: max(10.5px, 0.59375rem);
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.relay-sync-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  flex: none;
}

.spin {
  animation: relay-spin 1.1s linear infinite;
}

@keyframes relay-spin {
  to { transform: rotate(360deg); }
}
</style>
