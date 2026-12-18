<script setup>
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ChevronRight,
  ExternalLink,
  Layers,
  Play,
  RotateCw,
  Square,
  Timer,
  Trash2,
} from '@lucide/vue'
import { computed } from 'vue'
import { expiryProgress } from '../lib/expiry.js'
import { stackAppearance } from '../lib/stackAppearance.js'
import { stackPath } from '../lib/stacks.js'
import { templates } from '../lib/templates.js'
import { templateIcon } from '../lib/templateIcons.js'

const { t } = useI18n()

const props = defineProps({
  machineId: { type: String, required: true },
  stack: { type: Object, required: true },
  ports: { type: Array, default: () => [] },
  busy: { type: String, default: '' },
  index: { type: Number, default: 0 },
  now: { type: Number, default: () => Date.now() },
})

const emit = defineEmits(['stack-action'])
const router = useRouter()

const appearance = computed(() => stackAppearance(props.stack, templates.value))
const stackIcon = computed(() =>
  appearance.value.icon ? templateIcon(appearance.value.icon) : Layers,
)

function openStack(event) {
  if (event.target.closest?.('a, button')) return
  router.push(stackPath(props.machineId, props.stack.id))
}

function isOpenable(port) {
  return !!port.openable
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

function portLabelText(port) {
  const label = port.label || port.service || port.protocol
  const hidden = port.source === 'metadata' && !port.show ? ` · ${t('machine.stack.hidden')}` : ''
  if (port.hostPort > 0) {
    return t('machine.stack.portChip', {
      label,
      protocol: port.protocol,
      hostPort: port.hostPort,
      containerPort: port.containerPort,
      hidden,
    })
  }
  return t('machine.stack.portChipUnpublished', {
    label,
    protocol: port.protocol,
    containerPort: port.containerPort,
    hidden,
  })
}

function portTitle(port) {
  return port.openable && port.url
    ? t('machine.stack.openUrl', { url: port.url })
    : portLabelText(port)
}

function expiryText(info) {
  return info.expired
    ? t('machine.expiring.expired')
    : t('machine.expiring.left', { duration: info.duration })
}

function expiry() {
  return expiryProgress(props.stack, props.now)
}
</script>

<template>
  <article
    class="mv-stack mv-reveal mv-stack-clickable"
    :style="{ '--i': Math.min(index + 6, 12) }"
    @click="openStack"
  >
    <header class="mv-stack-head">
      <div class="tile" :style="{ '--app-hue': appearance.hue }">
        <component :is="stackIcon" :size="16" />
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
          <span :class="['pill', stack.status === 'running' ? 'ok' : '']">{{ statusLabel(stack.status) }}</span>
          <span
            v-if="expiry()"
            class="pill mv-stack-expiry"
            :data-tone="expiry().tone"
            :title="t('machine.stack.temporaryExpires', { date: expiry().date })"
          >
            <Timer :size="9" aria-hidden="true" />
            {{ expiryText(expiry()) }}
          </span>
        </div>
        <span class="muted tiny mv-stack-id" :title="t('machine.stack.stackId', { id: stack.id })">{{ stack.id }}</span>
      </div>
      <RouterLink
        class="icon-btn mv-stack-open"
        :to="stackPath(machineId, stack.id)"
        :title="t('machine.stack.openStackTitle', { name: stack.metadata.name })"
        :aria-label="t('machine.stack.openStackAria')"
      >
        <ChevronRight :size="14" />
      </RouterLink>
    </header>

    <p v-if="stack.metadata.description" class="mv-stack-desc" :title="stack.metadata.description">
      {{ stack.metadata.description }}
    </p>

    <footer class="mv-stack-foot">
      <div v-if="ports.length" class="mv-stack-ports">
        <template v-for="p in ports" :key="p.key">
          <a
            v-if="isOpenable(p)"
            class="chip chip-open mv-port-chip"
            :href="p.url"
            target="_blank"
            rel="noopener noreferrer"
            :title="portTitle(p)"
          >
            <span>{{ p.label || p.service || p.protocol }}</span>
            <span class="mv-port-port mv-num">:{{ p.hostPort }}</span>
            <ExternalLink :size="9" />
          </a>
          <span
            v-else
            :class="[
              'chip',
              'mv-port-chip',
              { 'chip-hidden': p.source === 'metadata' && !p.show },
            ]"
            :title="portTitle(p)"
          >
            {{ portLabelText(p) }}
          </span>
        </template>
      </div>
      <span class="muted tiny mv-num mv-stack-meta">
        {{ t('machine.stack.containers', { running: stack.running, total: stack.containers }) }}
      </span>
      <div class="mv-stack-actions">
        <button
          v-if="stack.status === 'stopped'"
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
