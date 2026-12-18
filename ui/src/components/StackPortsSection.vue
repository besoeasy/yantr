<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Copy, ExternalLink, Globe, Network } from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'

const { t } = useI18n()

const props = defineProps({
  stack: { type: Object, required: true },
  ports: { type: Array, default: () => [] },
})

const showAllPorts = ref(false)
const copiedPort = ref('')
let copyTimer = null

const openPorts = computed(() => props.ports.filter((p) => p.openable))
const otherPorts = computed(() => props.ports.filter((p) => !p.openable))
const visiblePorts = computed(() =>
  showAllPorts.value || !openPorts.value.length ? props.ports : openPorts.value,
)

function isWeb(port) {
  const protocol = String(port.protocol || '').toUpperCase()
  return protocol === 'HTTP' || protocol === 'HTTPS'
}

function portPill(port) {
  if (port.openable) return { label: t('stackPage.open'), ok: true }
  if (port.source === 'container') return { label: t('stackPage.extra'), ok: false }
  if (!port.mapped) return { label: t('stackPage.notPublished'), ok: false }
  if (!port.running) return { label: t('stackPage.stopped'), ok: false }
  if (!port.show) return { label: t('stackPage.hidden'), ok: false }
  if (!isWeb(port)) return { label: t('stackPage.exposed'), ok: false }
  return { label: t('stackPage.mapped'), ok: false }
}

function portNote(port) {
  if (port.source === 'container') return t('stackPage.noteExtra')
  if (!port.mapped) {
    if (props.stack?.status === 'stopped') return t('stackPage.noteStoppedStack')
    return t('stackPage.noteNotPublishing')
  }
  if (!port.running) return t('stackPage.noteContainerStopped')
  if (!port.show) return t('stackPage.noteHidden')
  if (!isWeb(port)) return t('stackPage.notePublishedAt', { address: port.address })
  if (!port.openable) return t('stackPage.noteNotOpenable')
  return t('stackPage.noteRunning', { name: port.containerName || port.service })
}

async function copyPort(port) {
  const value = port.url || port.address
  if (!value) return
  if (await copyText(value)) {
    copiedPort.value = port.key
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      if (copiedPort.value === port.key) copiedPort.value = ''
    }, 1500)
  }
}

onBeforeUnmount(() => clearTimeout(copyTimer))
</script>

<template>
  <div class="sec-head">
    <div class="sec-title">
      {{ t('stack.auto.2f81a22d') }}
      <span class="count">{{ ports.length }}</span>
    </div>
    <span class="muted tiny">{{ t('stack.auto.e77dc2e8') }}</span>
  </div>
  <p v-if="!ports.length" class="empty-inline">{{ t('stack.auto.39617179') }}</p>
  <template v-else>
    <div class="port-list">
      <article
        v-for="port in visiblePorts"
        :key="port.key"
        :class="['port-row', { openable: port.openable }]"
      >
        <div class="tile">
          <Globe v-if="isWeb(port)" :size="15" />
          <Network v-else :size="15" />
        </div>
        <div class="port-info">
          <div class="stack-title">
            <strong>{{ port.label }}</strong>
            <span class="pill">{{ port.protocol }}</span>
            <span :class="['pill', { ok: portPill(port).ok }]">{{ portPill(port).label }}</span>
          </div>
          <div class="port-map">
            <template v-if="port.mapped">
              <code>:{{ port.hostPort }} → {{ port.containerPort }}</code>
              <span class="muted tiny">{{ t('stack.auto.50d93b5f') }}</span>
            </template>
            <template v-else>
              <code>:{{ port.containerPort }}</code>
              <span class="muted tiny">{{ t('stack.auto.d3a34380') }}</span>
            </template>
            <span v-if="port.service" class="chip">{{ port.service }}</span>
          </div>
          <a
            v-if="port.openable && port.url"
            class="port-url"
            :href="port.url"
            target="_blank"
            rel="noopener noreferrer"
          >
            {{ port.url }}
            <ExternalLink :size="10" />
          </a>
          <p class="muted tiny">{{ portNote(port) }}</p>
        </div>
        <div class="port-actions">
          <a
            v-if="port.openable && port.url"
            class="primary small port-open"
            :href="port.url"
            target="_blank"
            rel="noopener noreferrer"
          >
            <ExternalLink :size="12" />
            {{ t('stack.auto.cf9b7706') }}
          </a>
          <button
            v-if="port.url || port.address"
            type="button"
            class="icon-btn"
            :title="t('stackPage.copyTitle', { value: port.url || port.address })"
            :aria-label="t('stack.auto.4eaae53e')"
            @click="copyPort(port)"
          >
            <Check v-if="copiedPort === port.key" :size="12" />
            <Copy v-else :size="12" />
          </button>
        </div>
      </article>
    </div>
    <button
      v-if="openPorts.length && otherPorts.length"
      type="button"
      class="more-toggle"
      @click="showAllPorts = !showAllPorts"
    >
      {{
        showAllPorts
          ? t('stackPage.onlyOpenable')
          : t('stackPage.morePorts', { count: otherPorts.length }, otherPorts.length)
      }}
    </button>
  </template>
</template>
