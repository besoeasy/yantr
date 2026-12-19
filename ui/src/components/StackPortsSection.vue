<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Copy, ExternalLink, Globe, Lock, Network } from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { openablePortCount, publishedPortCount } from '../lib/stackPorts.js'

const { t } = useI18n()

const props = defineProps({
  ports: { type: Array, default: () => [] },
})

const openCount = computed(() => openablePortCount(props.ports))
const publishedCount = computed(() => publishedPortCount(props.ports))

const copiedKey = ref('')
let copyTimer = null

function isHidden(port) {
  return port.source === 'metadata' && !port.show
}

function copyTarget(port) {
  return port.url || port.address || String(port.hostPort || port.containerPort || '')
}

async function copyPort(port) {
  const value = copyTarget(port)
  if (!value) return
  if (await copyText(value)) {
    copiedKey.value = port.key
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      if (copiedKey.value === port.key) copiedKey.value = ''
    }, 1500)
  }
}

function portIcon(port) {
  if (port.proxied) return Globe
  if (port.openable) return ExternalLink
  if (isHidden(port)) return Lock
  return Network
}

onBeforeUnmount(() => {
  clearTimeout(copyTimer)
})
</script>

<template>
  <section v-if="ports.length" class="stack-ports-section" :aria-label="t('ports.auto.c3d3f941')">
    <div class="sec-head">
      <div class="sec-title">
        {{ t('ports.auto.c3d3f941') }}
        <span class="count">{{ ports.length }}</span>
      </div>
      <span class="muted tiny stack-live-total">
        <b>{{ openCount }}</b> {{ t('stack.auto.5fc7e38b') }} · <b>{{ publishedCount }}</b> {{ t('stack.auto.c2807535') }}
      </span>
    </div>

    <div class="port-list">
      <article
        v-for="port in ports"
        :key="port.key"
        :class="['port-row', { openable: port.openable }]"
      >
        <span class="tile" aria-hidden="true">
          <component :is="portIcon(port)" :size="14" />
        </span>

        <div class="port-info">
          <div class="stack-title">
            <strong>{{ port.label }}</strong>
            <span class="pill">{{ port.protocol }}</span>
            <span v-if="port.service" class="chip">{{ port.service }}</span>
            <span v-if="port.proxied" class="pill ok">{{ t('access.statusShared') }}</span>
            <span v-if="isHidden(port)" class="pill">{{ t('machine.stack.hidden') }}</span>
          </div>

          <p class="port-map">
            <code v-if="port.hostPort > 0">:{{ port.hostPort }} → :{{ port.containerPort }}</code>
            <code v-else>:{{ port.containerPort }}</code>
            <span v-if="port.containerName" class="muted tiny mono">{{ port.containerName }}</span>
          </p>

          <a
            v-if="port.openable && port.url"
            class="port-url"
            :href="port.url"
            target="_blank"
            rel="noopener noreferrer"
            :title="t('machine.stack.openUrl', { url: port.url })"
          >
            {{ port.url }}
            <ExternalLink :size="10" aria-hidden="true" />
          </a>
          <span v-else-if="port.address" class="muted tiny mono">{{ port.address }}</span>
        </div>

        <div class="port-actions">
          <button
            v-if="copyTarget(port)"
            type="button"
            class="ghost small"
            :aria-label="t('nodePage.copy')"
            @click="copyPort(port)"
          >
            <Check v-if="copiedKey === port.key" :size="12" />
            <Copy v-else :size="12" />
            {{ copiedKey === port.key ? t('nodePage.copied') : t('nodePage.copy') }}
          </button>
          <a
            v-if="port.openable && port.url"
            class="primary small port-open"
            :href="port.url"
            target="_blank"
            rel="noopener noreferrer"
            :aria-label="t('machine.stack.openPortAria')"
          >
            <ExternalLink :size="12" />
            {{ t('stackPage.open') }}
          </a>
        </div>
      </article>
    </div>
  </section>
</template>
