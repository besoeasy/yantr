<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RotateCw, Terminal } from '@lucide/vue'
import { formatBytes } from '../lib/machineMetrics.js'
import { containerPorts as resolveContainerPorts } from '../lib/stackPorts.js'
import ContainerPorts from './ContainerPorts.vue'

const { t } = useI18n()

const props = defineProps({
  containers: { type: Array, default: () => [] },
  ports: { type: Array, default: () => [] },
  snapshot: { type: Object, default: null },
  busy: { type: String, default: '' },
})

const emit = defineEmits(['open-service', 'container-action'])

const rowMenu = ref('')

function serviceCpu(c) {
  return Number(c?.stats?.cpu_percent) || 0
}
function serviceMem(c) {
  return Number(c?.stats?.mem_usage_bytes) || 0
}
function serviceMemPct(c) {
  return Number(c?.stats?.mem_percent) || 0
}

const totalCpu = computed(() =>
  props.containers.reduce((sum, c) => sum + serviceCpu(c), 0).toFixed(1),
)
const totalMem = computed(() => props.containers.reduce((sum, c) => sum + serviceMem(c), 0))

function portsFor(c) {
  return resolveContainerPorts(props.snapshot, c)
}

// Resolved ports not attached to any listed container (e.g. declared in
// x-yantr but not published while the stack/container is stopped) still
// belong in this combined section instead of a separate Access list.
const orphanPorts = computed(() => {
  const attached = new Set()
  for (const c of props.containers) for (const p of portsFor(c)) attached.add(p.key)
  return props.ports.filter((p) => !attached.has(p.key))
})

function toggleRowMenu(id) {
  rowMenu.value = rowMenu.value === id ? '' : id
}

function closeMenu() {
  rowMenu.value = ''
}

function runRowMenu(c, action) {
  closeMenu()
  emit('container-action', c, action)
}

function onKeydown(event) {
  if (event.key === 'Escape') closeMenu()
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('click', closeMenu)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  document.removeEventListener('click', closeMenu)
})
</script>

<template>
  <div class="sec-head">
    <div class="sec-title">
      {{ t('machine.stack.portsServices') }}
      <span class="count">{{ containers.length }}</span>
    </div>
    <span v-if="containers.length" class="muted tiny stack-live-total">
      {{ t('stack.auto.ca49ca4b') }} {{ totalCpu }}{{ t('stack.auto.95096460') }} {{ formatBytes(totalMem) }}
    </span>
  </div>
  <p v-if="!containers.length" class="empty-inline">{{ t('stack.auto.4f4115a6') }}</p>
  <div v-else class="container-table">
    <div
      v-for="c in containers"
      :key="c.id"
      class="service-row"
      @click="emit('open-service', c)"
    >
      <span :class="['c-dot', { off: c.state !== 'running' }]" />
      <div class="service-id">
        <div class="service-title">
          <strong>{{ c.service || c.name }}</strong>
          <span :class="['pill', { ok: c.state === 'running' }]">{{ c.state }}</span>
        </div>
        <span class="service-container" :title="c.name">{{ c.name }} · {{ c.image }}</span>
      </div>
      <div class="service-metrics">
        <span class="service-metric">
          {{ t('stack.auto.ca49ca4b') }} <b>{{ serviceCpu(c).toFixed(1) }}%</b>
          <span class="mini-bar"><i :style="{ width: `${Math.min(100, serviceCpu(c))}%` }" /></span>
        </span>
        <span class="service-metric">
          {{ t('stack.auto.eccc4fdd') }} <b>{{ formatBytes(serviceMem(c)) }}</b>
          <span class="mini-bar"><i :style="{ width: `${Math.min(100, serviceMemPct(c))}%` }" /></span>
        </span>
      </div>
      <div class="service-ports">
        <ContainerPorts :ports="portsFor(c)" />
      </div>
      <div class="c-actions" @click.stop>
        <button
          class="icon-btn"
          :title="t('stack.auto.126dd3b7')"
          :aria-label="t('stack.auto.573d337f')"
          @click="emit('open-service', c, 'logs')"
        >
          <Terminal :size="12" />
        </button>
        <button
          class="icon-btn"
          :title="t('stack.auto.b134bd55')"
          :aria-label="t('stack.auto.ecb7d6ff')"
          :disabled="!!busy"
          @click="emit('container-action', c, 'container.restart')"
        >
          <RotateCw :size="12" />
        </button>
        <div class="stack-menu" @click.stop>
          <button
            type="button"
            class="icon-btn"
            :aria-expanded="rowMenu === c.id"
            :aria-label="t('stack.auto.8fd32282')"
            @click="toggleRowMenu(c.id)"
          >
            ⋯
          </button>
          <div v-if="rowMenu === c.id" class="stack-menu-pop row-menu-pop">
            <button
              v-if="c.state !== 'running'"
              type="button"
              :disabled="!!busy"
              @click="runRowMenu(c, 'container.start')"
            >
              {{ t('stack.auto.952f3754') }}
            </button>
            <button
              v-else
              type="button"
              :disabled="!!busy"
              @click="runRowMenu(c, 'container.stop')"
            >
              {{ t('stack.auto.9e253470') }}
            </button>
            <button
              v-if="c.state === 'running'"
              type="button"
              @click="closeMenu(); emit('open-service', c, 'stats')"
            >
              {{ t('stack.auto.be763e9a') }}
            </button>
            <button type="button" @click="closeMenu(); emit('open-service', c, 'details')">
              {{ t('stack.auto.dc3decbb') }}
            </button>
            <div class="stack-menu-sep" />
            <button
              type="button"
              class="danger"
              :disabled="!!busy"
              @click="runRowMenu(c, 'container.remove')"
            >
              {{ t('stack.auto.e963907d') }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
  <div v-if="orphanPorts.length" class="service-orphan-ports">
    <span class="muted tiny">{{ t('ports.auto.c3d3f941') }}</span>
    <ContainerPorts :ports="orphanPorts" />
  </div>
</template>
