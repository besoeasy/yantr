<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Check, Copy, ExternalLink, Globe } from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { containerPath } from '../lib/routes.js'
import { openablePortCount, publishedPortCount } from '../lib/stackPorts.js'

const { t } = useI18n()

const props = defineProps({
  ports: { type: Array, default: () => [] },
  containers: { type: Array, default: () => [] },
  machineId: { type: String, default: '' },
})

function portContainerTo(port) {
  if (!props.machineId || !props.containers.length) return ''
  const match = props.containers.find(
    (c) =>
      (port.containerName && c.name === port.containerName) ||
      (port.service && c.service === port.service),
  )
  return match?.id ? containerPath(props.machineId, match.id) : ''
}

const openCount = computed(() => openablePortCount(props.ports))
const publishedCount = computed(() => publishedPortCount(props.ports))

const copiedKey = ref('')
let copyTimer = null

function isHidden(port) {
  return port.source === 'metadata' && !port.show
}

function portTone(port) {
  if (port.proxied || port.openable) return 'ok'
  return 'muted'
}

function portHue(port) {
  if (port.proxied) return 158
  if (port.openable) return 215
  return 262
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

    <div class="mv-stack-grid">
      <article
        v-for="port in ports"
        :key="port.key"
        class="mv-stack stack-port-card"
        :data-tone="portTone(port)"
        :style="{ '--app-hue': portHue(port) }"
      >
        <header class="mv-stack-head">
          <div class="mv-stack-title">
            <div class="mv-stack-name-row">
              <strong class="stack-port-title" :title="port.label">{{ port.label }}</strong>
            </div>
            <div class="mv-stack-sub-row">
              <span class="muted tiny mv-stack-id">
                {{ port.hostPort > 0 ? `:${port.hostPort} → :${port.containerPort}` : `:${port.containerPort}` }}
              </span>
              <span v-if="port.proxied" class="mv-stack-badge" data-tone="ok">
                <Globe :size="9" aria-hidden="true" />
                {{ t('access.statusShared') }}
              </span>
              <span v-if="isHidden(port)" class="mv-stack-badge">
                {{ t('machine.stack.hidden') }}
              </span>
            </div>
          </div>

          <div class="mv-stack-head-end">
            <span :class="['pill', 'mv-stack-status', { ok: port.openable }]">
              {{ port.protocol }}
            </span>
          </div>
        </header>

        <a
          v-if="port.openable && port.url"
          class="port-url stack-port-url"
          :href="port.url"
          target="_blank"
          rel="noopener noreferrer"
          :title="t('machine.stack.openUrl', { url: port.url })"
        >
          {{ port.url }}
          <ExternalLink :size="10" aria-hidden="true" />
        </a>
        <span v-else-if="port.address" class="muted tiny mono stack-port-addr">
          {{ port.address }}
        </span>

        <footer class="mv-stack-foot stack-port-foot">
          <RouterLink
            v-if="port.service && portContainerTo(port)"
            :to="portContainerTo(port)"
            class="chip stack-port-service stack-port-service-link"
            :title="port.containerName || port.service"
          >
            {{ port.service }}
          </RouterLink>
          <span v-else-if="port.service" class="chip stack-port-service" :title="port.containerName || port.service">
            {{ port.service }}
          </span>
          <div class="stack-port-actions">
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
        </footer>
      </article>
    </div>
  </section>
</template>

<style scoped>
.stack-port-title {
  display: block;
  font-size: 0.9375rem;
  font-weight: 620;
  letter-spacing: -0.025em;
  line-height: 1.25;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.stack-port-url {
  max-width: 100%;
  word-break: break-all;
}
.stack-port-addr {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.stack-port-foot {
  margin-top: auto;
  padding-top: 4px;
}
.stack-port-service {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.stack-port-actions {
  display: flex;
  align-items: center;
  gap: 5px;
  margin-left: auto;
  flex: none;
}
</style>
