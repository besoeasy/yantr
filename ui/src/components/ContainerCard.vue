<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Activity,
  ArrowUpRight,
  Ellipsis,
  Info,
  Play,
  RotateCw,
  Square,
  Terminal,
  Trash2,
} from '@lucide/vue'
import { formatBytes, formatPercent } from '../lib/machineMetrics.js'
import { containerPath, stackPath } from '../lib/routes.js'
import { containerPorts as resolveContainerPorts } from '../lib/stackPorts.js'
import ContainerPorts from './ContainerPorts.vue'

const props = defineProps({
  container: { type: Object, required: true },
  snapshot: { type: Object, default: null },
  machineId: { type: String, required: true },
  stackId: { type: String, default: '' },
  busy: { type: String, default: '' },
  menuOpen: { type: Boolean, default: false },
})

const emit = defineEmits(['open', 'action', 'toggle-menu', 'close-menu'])
const { t } = useI18n()

const running = computed(() => String(props.container.state || '').toLowerCase() === 'running')
const ports = computed(() => resolveContainerPorts(props.snapshot, props.container))
const cpuPct = computed(() =>
  props.container.stats ? Math.max(0, Math.min(100, Number(props.container.stats.cpu_percent) || 0)) : 0,
)
const memPct = computed(() =>
  props.container.stats ? Math.max(0, Math.min(100, Number(props.container.stats.mem_percent) || 0)) : 0,
)
const cpuLabel = computed(() =>
  props.container.stats ? formatPercent(props.container.stats.cpu_percent, 1) : '—',
)
const memLabel = computed(() =>
  props.container.stats ? formatBytes(props.container.stats.mem_usage_bytes) : '—',
)
</script>

<template>
  <article
    :class="['ct-card', { 'is-stopped': !running, 'menu-open': menuOpen }]"
    @click="emit('open', $event, container)"
  >
    <div class="ct-card-head">
      <div class="ct-card-id">
        <div class="ct-card-title-row">
          <span :class="['ct-card-dot', { 'is-up': running }]" aria-hidden="true" />
          <RouterLink
            :to="containerPath(machineId, container.id)"
            class="ct-card-name"
            :title="container.name"
          >
            {{ container.name }}
          </RouterLink>
        </div>

        <div v-if="container.stack || container.service" class="ct-card-meta">
          <RouterLink
            v-if="stackId"
            :to="stackPath(machineId, stackId)"
            class="c-stack c-stack-link"
            :title="t('machine.containers.openStack', { stack: container.stack })"
            @click.stop
          >
            {{ container.stack }}
          </RouterLink>
          <span v-else-if="container.stack" class="c-stack">{{ container.stack }}</span>
          <span v-if="container.service" class="muted tiny">{{ container.service }}</span>
        </div>
      </div>

      <span :class="['fcard-status-pill', running ? 'healthy' : 'offline']">
        {{ container.state }}
      </span>
    </div>

    <div class="ct-card-image" :title="container.image">{{ container.image }}</div>

    <div class="ct-card-inset">
      <div class="ct-card-metrics">
        <div class="ct-card-metric">
          <div class="ct-card-metric-head">
            <span>CPU</span>
            <strong>{{ cpuLabel }}</strong>
          </div>
          <div class="ct-card-bar" aria-hidden="true">
            <i :style="{ width: `${cpuPct}%` }" />
          </div>
        </div>

        <div class="ct-card-metric">
          <div class="ct-card-metric-head">
            <span>{{ t('machine.auto.89c8a285') }}</span>
            <strong>{{ memLabel }}</strong>
          </div>
          <div class="ct-card-bar" aria-hidden="true">
            <i :style="{ width: `${memPct}%` }" />
          </div>
        </div>
      </div>

      <div v-if="ports.length" class="ct-card-ports">
        <ContainerPorts :ports="ports" />
      </div>
    </div>

    <div class="ct-card-foot">
      <div class="ct-card-actions" @click.stop>
        <button
          v-if="!running"
          type="button"
          class="icon-btn"
          :title="t('machine.auto.952f3754')"
          :aria-label="t('machine.auto.2b04e433')"
          :disabled="!!busy"
          @click="emit('action', container, 'container.start')"
        >
          <Play :size="13" />
        </button>
        <button
          v-else
          type="button"
          class="icon-btn"
          :title="t('machine.auto.9e253470')"
          :aria-label="t('machine.auto.ab36800d')"
          :disabled="!!busy"
          @click="emit('action', container, 'container.stop')"
        >
          <Square :size="12" />
        </button>
        <RouterLink
          :to="containerPath(machineId, container.id, 'logs')"
          class="icon-btn"
          :title="t('machine.auto.126dd3b7')"
          :aria-label="t('machine.auto.573d337f')"
        >
          <Terminal :size="13" />
        </RouterLink>
        <button
          type="button"
          class="icon-btn"
          :title="t('machine.auto.b134bd55')"
          :aria-label="t('machine.auto.ecb7d6ff')"
          :disabled="!!busy"
          @click="emit('action', container, 'container.restart')"
        >
          <RotateCw :size="12" />
        </button>

        <div class="stack-menu">
          <button
            type="button"
            class="icon-btn"
            aria-haspopup="menu"
            :aria-expanded="menuOpen"
            :title="t('stack.auto.8fd32282')"
            :aria-label="t('stack.auto.8fd32282')"
            @click="emit('toggle-menu', container.id)"
          >
            <Ellipsis :size="13" />
          </button>
          <div v-if="menuOpen" role="menu" class="stack-menu-pop row-menu-pop mv-ct-menu-pop is-up">
            <RouterLink
              v-if="running"
              role="menuitem"
              class="ct-menu-link"
              :to="containerPath(machineId, container.id, 'stats')"
              @click="emit('close-menu')"
            >
              <Activity :size="12" />
              <span>{{ t('machine.auto.be763e9a') }}</span>
            </RouterLink>
            <RouterLink
              role="menuitem"
              class="ct-menu-link"
              :to="containerPath(machineId, container.id, 'details')"
              @click="emit('close-menu')"
            >
              <Info :size="12" />
              <span>{{ t('machine.auto.dc3decbb') }}</span>
            </RouterLink>
            <div class="stack-menu-sep" role="separator" />
            <button
              type="button"
              role="menuitem"
              class="danger"
              :disabled="!!busy"
              @click="emit('action', container, 'container.remove')"
            >
              <Trash2 :size="12" />
              <span>{{ t('machine.auto.e963907d') }}</span>
            </button>
          </div>
        </div>
      </div>

      <RouterLink
        :to="containerPath(machineId, container.id)"
        class="ct-card-open"
        @click.stop
      >
        <ArrowUpRight :size="13" aria-hidden="true" />
      </RouterLink>
    </div>
  </article>
</template>
