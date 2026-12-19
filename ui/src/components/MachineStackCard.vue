<script setup>
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Box,
  ChevronRight,
  Globe,
  Layers,
  Play,
  RotateCw,
  Square,
  Timer,
  Trash2,
} from '@lucide/vue'
import { computed } from 'vue'
import { effectiveTunnelStatus } from '../lib/access.js'
import { expiryProgress } from '../lib/expiry.js'
import { stackAppearance } from '../lib/stackAppearance.js'
import { stackPath } from '../lib/stacks.js'
import { templates } from '../lib/templates.js'

const { t } = useI18n()

const props = defineProps({
  machineId: { type: String, required: true },
  stack: { type: Object, required: true },
  busy: { type: String, default: '' },
  index: { type: Number, default: 0 },
  now: { type: Number, default: () => Date.now() },
})

const emit = defineEmits(['stack-action'])
const router = useRouter()

const appearance = computed(() => stackAppearance(props.stack, templates.value))
const statusRaw = computed(() => String(props.stack.status || '').toLowerCase())

const statusTone = computed(() => {
  switch (statusRaw.value) {
    case 'running':
      return 'ok'
    case 'partial':
    case 'restarting':
    case 'paused':
      return 'warn'
    case 'dead':
      return 'danger'
    default:
      return 'muted'
  }
})

const containerRatio = computed(() => {
  const total = Number(props.stack.containers) || 0
  const running = Number(props.stack.running) || 0
  if (!total) return 0
  return Math.max(0, Math.min(100, Math.round((running / total) * 100)))
})

const canStart = computed(() => statusRaw.value !== 'running')
const canStop = computed(() =>
  ['running', 'partial', 'restarting', 'paused'].includes(statusRaw.value),
)

const expiry = computed(() => expiryProgress(props.stack, props.now))

const proxyStatus = computed(() => effectiveTunnelStatus(props.stack.proxy, props.now))
const proxyBadge = computed(() => {
  if (!props.stack.proxy || !proxyStatus.value || proxyStatus.value === 'expired') return null
  if (proxyStatus.value === 'active') {
    return {
      tone: 'ok',
      label: t('access.statusShared'),
      url: props.stack.proxy.public_url || '',
    }
  }
  if (proxyStatus.value === 'starting') {
    return { tone: 'warn', label: t('access.statusStarting'), url: '' }
  }
  if (proxyStatus.value === 'error') {
    return { tone: 'danger', label: t('access.statusError'), url: '' }
  }
  return null
})

function openStack(event) {
  if (event.target.closest?.('a, button')) return
  router.push(stackPath(props.machineId, props.stack.id))
}

const statusKeys = {
  running: 'machine.status.running',
  stopped: 'machine.status.stopped',
  partial: 'machine.status.partial',
  exited: 'machine.status.exited',
  created: 'machine.status.created',
  paused: 'machine.status.paused',
  restarting: 'machine.status.restarting',
  removing: 'machine.status.removing',
  dead: 'machine.status.dead',
}

function statusLabel(raw) {
  const key = statusKeys[String(raw || '').toLowerCase()]
  return key ? t(key) : raw
}

function expiryText(info) {
  return info.expired
    ? t('machine.expiring.expired')
    : t('machine.expiring.left', { duration: info.duration })
}
</script>

<template>
  <article
    class="mv-stack mv-reveal mv-stack-clickable"
    :data-tone="statusTone"
    :style="{ '--i': Math.min(index + 6, 12), '--app-hue': appearance.hue }"
    @click="openStack"
  >
    <header class="mv-stack-head">
      <div class="tile mv-stack-tile">
        <Layers :size="16" />
        <span class="mv-stack-dot" :data-tone="statusTone" aria-hidden="true" />
      </div>

      <div class="mv-stack-title">
        <div class="mv-stack-name-row">
          <RouterLink
            class="mv-stack-link"
            :to="stackPath(machineId, stack.id)"
            :title="t('machine.stack.openStackTitle', { name: stack.metadata.name })"
          >
            <strong>{{ stack.metadata.name }}</strong>
          </RouterLink>
        </div>
        <div class="mv-stack-sub-row">
          <span class="muted tiny mv-stack-id" :title="t('machine.stack.stackId', { id: stack.id })">
            {{ stack.id }}
          </span>
          <a
            v-if="proxyBadge && proxyBadge.url"
            class="mv-stack-badge"
            :data-tone="proxyBadge.tone"
            :href="proxyBadge.url"
            target="_blank"
            rel="noopener noreferrer"
            :title="t('machine.stack.openUrl', { url: proxyBadge.url })"
          >
            <Globe :size="9" aria-hidden="true" />
            {{ proxyBadge.label }}
          </a>
          <span
            v-else-if="proxyBadge"
            class="mv-stack-badge"
            :data-tone="proxyBadge.tone"
          >
            <Globe :size="9" aria-hidden="true" />
            {{ proxyBadge.label }}
          </span>
          <span
            v-if="expiry"
            class="mv-stack-badge mv-stack-expiry"
            :data-tone="expiry.tone"
            :title="t('machine.stack.temporaryExpires', { date: expiry.date })"
          >
            <Timer :size="9" aria-hidden="true" />
            {{ expiryText(expiry) }}
          </span>
        </div>
      </div>

      <div class="mv-stack-head-end">
        <span :class="['pill', 'mv-stack-status', { ok: statusTone === 'ok' }]" :data-tone="statusTone">
          {{ statusLabel(stack.status) }}
        </span>
        <span class="mv-stack-open" aria-hidden="true">
          <ChevronRight :size="15" />
        </span>
      </div>
    </header>

    <p v-if="stack.metadata.description" class="mv-stack-desc" :title="stack.metadata.description">
      {{ stack.metadata.description }}
    </p>
    <p v-else class="mv-stack-desc mv-stack-desc-empty" aria-hidden="true" />

    <div class="mv-stack-meter" role="presentation" :title="t('machine.stack.containers', { running: stack.running, total: stack.containers })">
      <i :data-tone="statusTone" :style="{ width: `${containerRatio}%` }" />
    </div>

    <footer class="mv-stack-foot">
      <span class="muted tiny mv-num mv-stack-meta">
        <Box :size="11" aria-hidden="true" />
        {{ t('machine.stack.containers', { running: stack.running, total: stack.containers }) }}
      </span>
      <div class="mv-stack-actions">
        <button
          v-if="canStart"
          type="button"
          class="icon-btn"
          :title="t('machine.stack.up')"
          :aria-label="t('machine.stack.up')"
          :disabled="!!busy"
          @click="emit('stack-action', stack, 'stack.up')"
        >
          <Play :size="12" />
        </button>
        <button
          type="button"
          class="icon-btn"
          :title="t('machine.stack.restart')"
          :aria-label="t('machine.stack.restart')"
          :disabled="!!busy"
          @click="emit('stack-action', stack, 'stack.restart')"
        >
          <RotateCw :size="12" />
        </button>
        <button
          v-if="canStop"
          type="button"
          class="icon-btn"
          :title="t('machine.stack.down')"
          :aria-label="t('machine.stack.down')"
          :disabled="!!busy"
          @click="emit('stack-action', stack, 'stack.down')"
        >
          <Square :size="12" />
        </button>
        <button
          type="button"
          class="icon-btn danger"
          :title="t('machine.stack.deleteStack')"
          :aria-label="t('machine.stack.deleteStack')"
          :disabled="!!busy"
          @click="emit('stack-action', stack, 'stack.delete')"
        >
          <Trash2 :size="12" />
        </button>
      </div>
    </footer>
  </article>
</template>
