<script setup>
import { useI18n } from 'vue-i18n'
import { ExternalLink } from '@lucide/vue'

const { t } = useI18n()

const props = defineProps({
  ports: { type: Array, default: () => [] },
})

function chipText(port) {
  const proto = String(port.protocol || 'TCP').toLowerCase()
  if (port.hostPort > 0) return `:${port.hostPort} → ${port.containerPort}/${proto}`
  return `:${port.containerPort}/${proto}`
}

function chipTitle(port) {
  return port.openable && port.url
    ? t('machine.stack.openUrl', { url: port.url })
    : chipText(port)
}

function isHidden(port) {
  return port.source === 'metadata' && !port.show
}
</script>

<template>
  <div v-if="props.ports.length" class="mv-stack-ports container-ports" @click.stop>
    <template v-for="port in props.ports" :key="port.key">
      <a
        v-if="port.openable && port.url"
        class="chip chip-open mv-port-chip"
        :href="port.url"
        target="_blank"
        rel="noopener noreferrer"
        :title="chipTitle(port)"
        :aria-label="t('machine.stack.openPortAria')"
      >
        <span>{{ chipText(port) }}</span>
        <ExternalLink :size="9" />
      </a>
      <span
        v-else
        :class="['chip', 'mv-port-chip', { 'chip-hidden': isHidden(port) }]"
        :title="chipTitle(port)"
      >
        {{ chipText(port) }}
      </span>
    </template>
  </div>
  <span v-else class="muted tiny">—</span>
</template>
