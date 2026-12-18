<script setup>
import { useI18n } from 'vue-i18n'
import { computed, ref, watch } from 'vue'
import {
  ArrowRight,
  CheckCircle2,
  CircleAlert,
  Wand2,
  TriangleAlert,
} from '@lucide/vue'
import {
  SUGGESTED_PORT_START,
  buildPortOverrides,
  nextFreePort,
  parseComposePorts,
  parseHostPort,
} from '../lib/portMappings.js'
import { usePortConflict } from '../composables/usePortConflict.js'
import { runCommand, state } from '../composables/useDashboard.js'
const { t } = useI18n()

const props = defineProps({
  machine: { type: Object, required: true },
  composeText: { type: String, default: '' },
})

const ports = computed(() => parseComposePorts(props.composeText))
const containers = computed(() => state.snapshots[props.machine?.publicKey]?.containers || [])
const { getPortStatus } = usePortConflict(containers)

// User-edited host ports keyed by "<service>:<containerPort>/<protocol>".
// Keys not present here stay on the compose file's original binding.
const draft = ref({})
const suggesting = ref('')
const suggestError = ref('')

watch(
  () => ports.value.map((port) => port.key),
  (keys) => {
    // Avoid clearing drafts while the editor is mid-edit and parsing failed.
    if (!keys.length) return
    const next = {}
    for (const key of keys) {
      if (key in draft.value) next[key] = draft.value[key]
    }
    draft.value = next
  },
)

const effective = computed(() => {
  const out = {}
  for (const port of ports.value) {
    const edited = draft.value[port.key]
    out[port.key] = edited !== undefined ? edited : String(port.originalHostPort || '')
  }
  return out
})

function hostValue(port) {
  return effective.value[port.key] ?? ''
}

function statusOf(port) {
  return getPortStatus(port, effective.value)
}

function setHostPort(port, value) {
  const cleaned = String(value ?? '').replace(/[^\d]/g, '').slice(0, 5)
  draft.value = { ...draft.value, [port.key]: cleaned }
}

function statusIcon(status) {
  if (status === 'available') return CheckCircle2
  if (status === 'warning') return TriangleAlert
  if (status === 'auto') return ArrowRight
  return CircleAlert
}

function formUsedPorts(exceptKey = '') {
  const used = new Set()
  for (const port of ports.value) {
    if (port.key === exceptKey) continue
    const value = parseHostPort(effective.value[port.key])
    if (value) used.add(value)
  }
  return used
}

async function suggestOne(port) {
  if (suggesting.value) return
  suggesting.value = port.key
  suggestError.value = ''
  try {
    const res = await runCommand(props.machine, 'ports.suggest', {
      ports: [{ is_named: true }],
    })
    const used = new Set([
      ...(res?.used_ports || []).map((p) => Number(p)),
      ...formUsedPorts(port.key),
    ])
    // Asking for a suggestion always moves the row off its current port, so
    // clicking the wand on a free port does not suggest the same number back.
    const current = parseHostPort(effective.value[port.key])
    if (current) used.add(current)
    let pick = Number(res?.suggestions?.[0]?.suggested_port) || 0
    if (!pick || used.has(pick)) {
      pick = nextFreePort(used, pick ? pick + 1 : SUGGESTED_PORT_START)
    }
    if (!pick) {
      suggestError.value = t('ports.suggestNone')
      return
    }
    setHostPort(port, pick)
  } catch (err) {
    suggestError.value = err?.message || String(err)
  } finally {
    suggesting.value = ''
  }
}

async function suggestAll() {
  if (suggesting.value || !ports.value.length) return
  suggesting.value = 'all'
  suggestError.value = ''
  try {
    const res = await runCommand(props.machine, 'ports.suggest', {
      ports: ports.value.map(() => ({ is_named: true })),
    })
    const suggestions = res?.suggestions || []
    const next = { ...draft.value }
    ports.value.forEach((port, index) => {
      const pick = Number(suggestions[index]?.suggested_port) || 0
      if (pick) next[port.key] = String(pick)
    })
    draft.value = next
  } catch (err) {
    suggestError.value = err?.message || String(err)
  } finally {
    suggesting.value = ''
  }
}

function statusMessage(status) {
  if (!status?.reason) return status?.message || ''
  return t(`ports.status.${status.reason}`, status.params || {})
}

function validate() {
  for (const port of ports.value) {
    const status = statusOf(port)
    if (status.status === 'conflict' || status.status === 'invalid') {
      const label = `${port.service} :${port.containerPort}/${port.protocol}`
      return t('ports.hostPortForLabel', { label, message: statusMessage(status) })
    }
  }
  return ''
}

function overrides() {
  return buildPortOverrides(ports.value, draft.value)
}

function reset() {
  draft.value = {}
  suggestError.value = ''
}

defineExpose({ validate, overrides, reset })

</script>

<template>
  <section v-if="ports.length" class="deploy-hostports" :aria-label="t('ports.auto.06cdce81')">
    <div class="deploy-port-head">
      <div>
        <span class="deploy-section-title">{{ t('ports.auto.c3d3f941') }}</span>
        <p class="muted tiny"> {{ t('ports.auto.5d1dea55') }} </p>
      </div>
      <button
        type="button"
        class="ghost small"
        :disabled="!!suggesting"
        @click="suggestAll"
      >
        <Wand2 :size="12" :class="{ spin: suggesting === 'all' }" />
        {{ suggesting === 'all' ? t('ports.finding') : t('ports.suggestAll') }}
      </button>
    </div>
    <p v-if="suggestError" class="banner error-banner tiny">{{ suggestError }}</p>
    <ul class="deploy-port-list">
      <li
        v-for="port in ports"
        :key="port.key"
        class="deploy-port-row"
        :data-status="statusOf(port).status"
      >
        <div class="deploy-port-id">
          <span class="chip">{{ port.service }}</span>
          <span class="deploy-port-target mv-num">
            :{{ port.containerPort }}<small>/{{ port.protocol }}</small>
          </span>
          <ArrowRight :size="11" class="deploy-port-arrow" aria-hidden="true" />
        </div>
        <div class="deploy-port-input-wrap">
          <span class="muted tiny">{{ t('ports.auto.86dd1cf4') }}</span>
          <input
            class="deploy-port-input mono"
            type="text"
            inputmode="numeric"
            autocomplete="off"
            :placeholder="t('ports.placeholderAuto')"
            :value="hostValue(port)"
            :aria-label="t('ports.hostPortForAria', { service: port.service, containerPort: port.containerPort })"
            :aria-invalid="['conflict', 'invalid'].includes(statusOf(port).status)"
            @input="setHostPort(port, $event.target.value)"
          />
        </div>
        <div
          class="deploy-port-status"
          :data-status="statusOf(port).status"
          :title="statusMessage(statusOf(port))"
        >
          <component :is="statusIcon(statusOf(port).status)" :size="12" />
          <span>{{ statusMessage(statusOf(port)) }}</span>
        </div>
        <button
          type="button"
          class="icon-btn deploy-port-suggest"
          :title="t('ports.suggestTitle', { service: port.service, containerPort: port.containerPort })"
          :aria-label="t('ports.suggestAria', { service: port.service, containerPort: port.containerPort })"
          :disabled="!!suggesting"
          @click="suggestOne(port)"
        >
          <Wand2 :size="12" :class="{ spin: suggesting === port.key }" />
        </button>
      </li>
    </ul>
  </section>
</template>
