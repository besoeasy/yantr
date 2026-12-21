<script setup>
import { computed } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ArrowUpRight,
  Globe,
  Layers,
  Play,
  RotateCw,
  Square,
  Timer,
  Trash2,
} from '@lucide/vue'
import { effectiveTunnelStatus } from '../lib/access.js'
import { expiryProgress } from '../lib/expiry.js'
import { stackPath } from '../lib/routes.js'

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

const statusRaw = computed(() => String(props.stack.status || '').toLowerCase())

const statusTone = computed(() => {
  switch (statusRaw.value) {
    case 'running':
      return 'healthy'
    case 'partial':
    case 'restarting':
    case 'paused':
      return 'warn'
    case 'dead':
      return 'critical'
    default:
      return 'offline'
  }
})

const barTone = computed(() => {
  if (statusTone.value === 'critical') return 'danger'
  if (statusTone.value === 'warn') return 'warn'
  return ''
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
      tone: 'synced',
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
    :class="['no-vital', 'nr-card', 'st-card', barTone]"
    @click="openStack"
  >
    <Layers class="nr-watermark" :size="88" :stroke-width="1.15" aria-hidden="true" />

    <div class="nr-top">
      <div class="nr-icon"><Layers :size="15" aria-hidden="true" /></div>
      <div class="st-head-right">
        <span :class="['fcard-status-pill', statusTone]">
          {{ statusLabel(stack.status) }}
        </span>
        <ArrowUpRight :size="14" class="no-vital-go nr-go" aria-hidden="true" />
      </div>
    </div>

    <div class="nr-copy">
      <RouterLink
        class="nr-title st-title-link"
        :to="stackPath(machineId, stack.id)"
        :title="t('machine.stack.openStackTitle', { name: stack.metadata.name })"
      >
        {{ stack.metadata.name }}
      </RouterLink>
      <div class="st-meta-row">
        <span class="st-id mono" :title="t('machine.stack.stackId', { id: stack.id })">
          {{ stack.id }}
        </span>
        <a
          v-if="proxyBadge && proxyBadge.url"
          :class="['fchip', proxyBadge.tone, 'st-chip-link']"
          :href="proxyBadge.url"
          target="_blank"
          rel="noopener noreferrer"
          :title="t('machine.stack.openUrl', { url: proxyBadge.url })"
        >
          <Globe :size="10" aria-hidden="true" />
          {{ proxyBadge.label }}
        </a>
        <span
          v-else-if="proxyBadge"
          :class="['fchip', proxyBadge.tone]"
        >
          <Globe :size="10" aria-hidden="true" />
          {{ proxyBadge.label }}
        </span>
        <span
          v-if="expiry"
          :class="['fchip', expiry.tone === 'danger' ? 'danger' : expiry.tone === 'warn' ? 'warn' : '']"
          :title="t('machine.stack.temporaryExpires', { date: expiry.date })"
        >
          <Timer :size="10" aria-hidden="true" />
          {{ expiryText(expiry) }}
        </span>
      </div>
      <p v-if="stack.metadata.description" class="st-desc" :title="stack.metadata.description">
        {{ stack.metadata.description }}
      </p>
    </div>

    <div
      :class="['no-vital-bar', barTone]"
      role="presentation"
      :title="t('machine.stack.containers', { running: stack.running, total: stack.containers })"
    >
      <i class="seg-used" :style="{ width: `${containerRatio}%` }" />
    </div>

    <div class="st-foot">
      <span class="st-count">
        {{ t('machine.stack.containers', { running: stack.running, total: stack.containers }) }}
      </span>
      <div class="st-actions" @click.stop>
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
    </div>
  </article>
</template>

<style scoped>
.st-card {
  cursor: pointer;
}

.st-head-right {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.st-title-link {
  text-decoration: none;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.st-title-link:hover {
  color: var(--accent-strong);
}

.st-meta-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.st-id {
  font-size: max(10px, 0.5625rem);
  color: var(--subtle);
}

.st-chip-link {
  text-decoration: none;
}

.st-chip-link:hover {
  opacity: 0.85;
}

.st-desc {
  margin: 2px 0 0;
  font-size: max(10.5px, 0.625rem);
  line-height: 1.45;
  color: var(--muted);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.st-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: auto;
  padding-top: 10px;
  border-top: 1px solid color-mix(in srgb, var(--border) 55%, transparent);
}

.st-count {
  font-size: max(10.5px, 0.59375rem);
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}

.st-actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
</style>
