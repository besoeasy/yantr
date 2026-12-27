<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Globe, Save, TriangleAlert } from '@lucide/vue'
import { nodeNetworkHosts, validateNetworkIdentity } from '../lib/stackPorts.js'
import { refreshSnapshot, runCommand } from '../composables/useDashboard.js'

const props = defineProps({
  snapshot: { type: Object, default: null },
  machine: { type: Object, default: null },
})

const { t } = useI18n()

const hostname = ref('')
const lanIp = ref('')
const internetIp = ref('')
const dirty = ref(false)
const busy = ref(false)
const error = ref('')
const saved = ref(false)
let savedTimer = null

function syncFromHost() {
  const h = props.snapshot?.host || {}
  hostname.value = h.hostname_override || ''
  // Newer nodes report the override separately from the auto-detected LAN IP.
  // Older nodes only send lan_ip, which was always the override.
  if ('lan_ip_override' in h) {
    lanIp.value = h.lan_ip_override || ''
  } else if (h.detected_lan_ip) {
    lanIp.value = ''
  } else {
    lanIp.value = h.lan_ip || ''
  }
  internetIp.value = h.internet_ip || ''
}

watch(
  () => props.snapshot?.host,
  () => {
    if (!dirty.value && !busy.value) syncFromHost()
  },
  { immediate: true },
)

function markDirty() {
  dirty.value = true
  saved.value = false
}

const validation = computed(() =>
  validateNetworkIdentity({
    hostname: hostname.value,
    lanIp: lanIp.value,
    internetIp: internetIp.value,
  }),
)
const hasValidationErrors = computed(() => Object.keys(validation.value).length > 0)
const detectedLan = computed(() => String(props.snapshot?.host?.detected_lan_ip || '').trim())
const isIncomplete = computed(
  () =>
    !hostname.value.trim() &&
    !lanIp.value.trim() &&
    !internetIp.value.trim() &&
    !detectedLan.value,
)
const resolved = computed(() => nodeNetworkHosts(props.snapshot))
const detected = computed(
  () =>
    props.snapshot?.host?.detected_hostname ||
    props.snapshot?.host?.hostname ||
    '—',
)
const sourceLabel = computed(() => {
  switch (resolved.value.source) {
    case 'lan':
      return t('nodePage.networkViaLan')
    case 'internet':
      return t('nodePage.networkViaInternet')
    case 'hostname':
      return t('nodePage.networkViaHostname')
    case 'window':
      return t('nodePage.networkViaWindow')
    default:
      return t('nodePage.networkViaLocalhost')
  }
})

async function save() {
  if (!props.machine || busy.value || hasValidationErrors.value) return
  busy.value = true
  error.value = ''
  saved.value = false
  try {
    await runCommand(props.machine, 'network.set', {
      hostname: hostname.value.trim(),
      lan_ip: lanIp.value.trim(),
      internet_ip: internetIp.value.trim(),
    })
    dirty.value = false
    syncFromHost()
    try {
      await refreshSnapshot(props.machine)
    } catch {
      // The state refresh is best effort; the node already saved the values.
    }
    syncFromHost()
    saved.value = true
    clearTimeout(savedTimer)
    savedTimer = setTimeout(() => (saved.value = false), 2500)
  } catch (err) {
    error.value = err?.message || String(err)
  } finally {
    busy.value = false
  }
}

onBeforeUnmount(() => clearTimeout(savedTimer))
</script>

<template>
  <section
    :class="['mv-card', 'mv-network', 'mv-reveal', { 'is-incomplete': isIncomplete }]"
    style="--i: 6"
    :aria-label="t('nodePage.networkCard')"
  >
    <header class="mv-card-head">
      <div>
        <h3 class="mv-eyebrow mv-network-title">
          <span v-if="isIncomplete" class="mv-network-dot" aria-hidden="true" />
          {{ t('nodePage.networkCard') }}
        </h3>
        <p class="mv-card-sub">{{ t('nodePage.networkCardSub') }}</p>
      </div>
      <div class="mv-network-head-end">
        <span v-if="isIncomplete" class="mv-network-urgent-pill" role="status">
          <TriangleAlert :size="11" aria-hidden="true" />
          {{ t('env.requiredMissing') }}
        </span>
        <span class="mv-network-detected" :title="t('nodePage.networkDetectedHint')">
          {{ t('nodePage.networkDetected') }}: <strong class="mono">{{ detected }}</strong>
          <template v-if="detectedLan">
            <span class="mv-network-detected-sep" aria-hidden="true">·</span>
            <strong class="mono">{{ detectedLan }}</strong>
          </template>
        </span>
      </div>
    </header>

    <div class="mv-network-resolved">
      <span class="mv-network-label">{{ t('nodePage.networkPreferred') }}</span>
      <strong class="mv-network-host mono">{{ resolved.host }}</strong>
      <span class="mv-network-source">
        <Globe :size="11" />
        {{ sourceLabel }}
      </span>
    </div>

    <div class="mv-network-form">
      <label :class="['field', { 'is-missing': isIncomplete }]">
        <span class="mv-network-field-label">
          <span v-if="isIncomplete" class="mv-network-dot" aria-hidden="true" />
          {{ t('nodePage.networkHostname') }}
          <em v-if="isIncomplete" class="mv-network-missing-tag">{{ t('env.notSet') }}</em>
        </span>
        <input
          v-model="hostname"
          type="text"
          autocomplete="off"
          spellcheck="false"
          :placeholder="t('nodePage.networkHostnamePlaceholder')"
          :aria-invalid="!!validation.hostname"
          @input="markDirty"
        />
        <span v-if="validation.hostname" class="mv-network-error">{{ t('nodePage.networkErrHostname') }}</span>
      </label>
      <label :class="['field', { 'is-missing': isIncomplete }]">
        <span class="mv-network-field-label">
          <span v-if="isIncomplete" class="mv-network-dot" aria-hidden="true" />
          {{ t('nodePage.networkLanIp') }}
          <em v-if="isIncomplete" class="mv-network-missing-tag">{{ t('env.notSet') }}</em>
        </span>
        <input
          v-model="lanIp"
          type="text"
          autocomplete="off"
          spellcheck="false"
          :placeholder="detectedLan || t('nodePage.networkLanIpPlaceholder')"
          :aria-invalid="!!validation.lanIp"
          @input="markDirty"
        />
        <span v-if="validation.lanIp" class="mv-network-error">{{ t('nodePage.networkErrLan') }}</span>
      </label>
      <label :class="['field', { 'is-missing': isIncomplete }]">
        <span class="mv-network-field-label">
          <span v-if="isIncomplete" class="mv-network-dot" aria-hidden="true" />
          {{ t('nodePage.networkInternetIp') }}
          <em v-if="isIncomplete" class="mv-network-missing-tag">{{ t('env.notSet') }}</em>
        </span>
        <input
          v-model="internetIp"
          type="text"
          autocomplete="off"
          spellcheck="false"
          :placeholder="t('nodePage.networkInternetIpPlaceholder')"
          :aria-invalid="!!validation.internetIp"
          @input="markDirty"
        />
        <span v-if="validation.internetIp" class="mv-network-error">{{ t('nodePage.networkErrInternet') }}</span>
      </label>
    </div>

    <p v-if="error" class="banner error-banner mv-network-feedback">
      <TriangleAlert :size="12" />
      {{ error }}
    </p>

    <div class="mv-network-actions">
      <span class="mv-network-hint">{{ t('nodePage.networkHint') }}</span>
      <button
        type="button"
        class="primary small"
        :disabled="busy || !machine || hasValidationErrors"
        @click="save"
      >
        <Check v-if="saved" :size="12" />
        <Save v-else :size="12" />
        {{
          busy
            ? t('nodePage.networkSaving')
            : saved
              ? t('nodePage.networkSaved')
              : t('nodePage.networkSave')
        }}
      </button>
    </div>
  </section>
</template>

<style scoped>
.mv-network.is-incomplete {
  border: 2px solid var(--danger);
  background: var(--danger-bg);
  animation: mv-network-pulse 1.6s ease-in-out infinite;
}
.mv-network-head-end {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  justify-content: flex-end;
  max-width: 55%;
}
.mv-network-urgent-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 9px;
  border-radius: 999px;
  background: var(--danger);
  color: #fff;
  font-size: max(9.5px, 0.5625rem);
  font-weight: 700;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  white-space: nowrap;
  animation: mv-network-blink 1.2s ease-in-out infinite;
}
.mv-network-dot {
  display: inline-block;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--danger);
  flex: none;
  animation: mv-network-blink 1s ease-in-out infinite;
}
.mv-network-field-label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
.mv-network-missing-tag {
  margin-inline-start: auto;
  font-style: normal;
  font-size: max(9px, 0.53125rem);
  font-weight: 700;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  color: var(--danger);
}
.mv-network-form .field.is-missing > span:first-child {
  color: var(--danger);
  font-weight: 700;
}
.mv-network-form .field.is-missing input {
  border: 2px solid var(--danger);
  background: var(--danger-bg);
}
.mv-network-form .field.is-missing input:focus {
  outline: 2px solid var(--danger);
  outline-offset: 1px;
}
@keyframes mv-network-pulse {
  0%, 100% {
    box-shadow: 0 0 0 0 color-mix(in srgb, var(--danger) 38%, transparent);
  }
  50% {
    box-shadow: 0 0 0 6px color-mix(in srgb, var(--danger) 0%, transparent);
  }
}
@keyframes mv-network-blink {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.35; }
}
@media (prefers-reduced-motion: reduce) {
  .mv-network.is-incomplete,
  .mv-network-urgent-pill,
  .mv-network-dot {
    animation: none;
  }
}
.mv-network-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.mv-network-title svg {
  color: var(--accent-strong);
}
.mv-network-detected {
  overflow: hidden;
  max-width: 100%;
  padding: 3px 8px;
  border: 1px solid var(--border);
  border-radius: 999px;
  font-size: 0.65625rem;
  color: var(--muted);
  background: var(--bg);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.mv-network-detected strong {
  color: var(--text);
  font-weight: 550;
}
.mv-network-detected-sep {
  margin: 0 4px;
  color: var(--muted);
}
.mv-network-resolved {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--bg);
  transition: border-color 0.18s ease;
}
.mv-network-resolved:hover {
  border-color: var(--accent-border);
}
.mv-network-label,
.mv-network-source {
  font-size: max(9.5px, 0.5625rem);
  font-weight: 650;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  color: var(--muted);
}
.mv-network-source {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-inline-start: auto;
  color: var(--accent-strong);
}
.mv-network-host {
  overflow: hidden;
  font-size: 0.78125rem;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.mv-network-form {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}
.mv-network-form .field {
  min-width: 0;
}
.mv-network-form .field input {
  width: 100%;
  font-size: 0.71875rem;
}
.mv-network-form .field input[aria-invalid='true'] {
  border-color: var(--danger, #e5484d);
}
.mv-network-error {
  font-size: 0.625rem;
  line-height: 1.35;
  color: var(--danger, #e5484d);
}
.mv-network-feedback {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0;
}
.mv-network-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.mv-network-hint {
  font-size: 0.65625rem;
  color: var(--muted);
}
.mv-network-actions button {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 5px;
}
@media (max-width: 780px) {
  .mv-network-form {
    grid-template-columns: 1fr;
  }
  .mv-network-actions {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
