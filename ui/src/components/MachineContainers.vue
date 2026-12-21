<script setup>
import { useI18n } from 'vue-i18n'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import {
  Activity,
  Ellipsis,
  Info,
  LayoutGrid,
  List,
  Play,
  RotateCw,
  Search,
  Square,
  Terminal,
  Trash2,
  X,
} from '@lucide/vue'
import {
  containerCounts,
  filterContainers,
  formatBytes,
  formatPercent,
} from '../lib/machineMetrics.js'
import { kvGet, kvSet } from '../lib/idb.js'
import { containerPath, stackPath } from '../lib/routes.js'
import { containerPorts as resolveContainerPorts } from '../lib/stackPorts.js'
import ContainerPorts from './ContainerPorts.vue'
import ContainerCard from './ContainerCard.vue'
const { t } = useI18n()

const VIEW_MODE_KEY = 'yantr-containers-view'
const VIEW_MODES = ['cards', 'table']

const props = defineProps({
  snapshot: { type: Object, default: null },
  machineId: { type: String, required: true },
  busy: { type: String, default: '' },
})

const emit = defineEmits(['container-action'])
const router = useRouter()

const query = ref('')
const status = ref('all')
const rowMenu = ref('')
const viewMode = ref('cards')

const containers = computed(() => props.snapshot?.containers || [])
const counts = computed(() => containerCounts(containers.value))
const filtered = computed(() => filterContainers(containers.value, query.value, status.value))

const stackIdByProject = computed(() => {
  const out = {}
  for (const stack of props.snapshot?.stacks || []) {
    out[`yantr-${stack.id}`] = stack.id
    out[stack.id] = stack.id
  }
  return out
})

function stackIdFor(c) {
  return c.stack ? stackIdByProject.value[c.stack] || '' : ''
}

function isRunning(c) {
  return String(c.state || '').toLowerCase() === 'running'
}

function cpuValue(c) {
  return c.stats ? formatPercent(c.stats.cpu_percent, 1) : '—'
}

function memValue(c) {
  return c.stats ? formatBytes(c.stats.mem_usage_bytes) : '—'
}

function cpuBar(c) {
  if (!c.stats) return 0
  return Math.max(0, Math.min(100, Number(c.stats.cpu_percent) || 0))
}

function clearFilters() {
  query.value = ''
  status.value = 'all'
}

function setStatus(value) {
  status.value = value
}

function toggleRowMenu(id) {
  rowMenu.value = rowMenu.value === id ? '' : id
}

function closeMenu() {
  rowMenu.value = ''
}

function runMenuAction(c, action) {
  closeMenu()
  emit('container-action', c, action)
}

function onKeydown(event) {
  if (event.key === 'Escape') closeMenu()
}

function openContainer(event, c) {
  if (event.target.closest?.('a, button, .stack-menu')) return
  router.push(containerPath(props.machineId, c.id))
}

watch(viewMode, (mode) => {
  if (VIEW_MODES.includes(mode)) void kvSet(VIEW_MODE_KEY, mode)
})

onMounted(async () => {
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('click', closeMenu)
  const saved = await kvGet(VIEW_MODE_KEY)
  if (typeof saved === 'string' && VIEW_MODES.includes(saved)) {
    viewMode.value = saved
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  document.removeEventListener('click', closeMenu)
})

</script>

<template>
  <section class="mv-card mv-containers mv-reveal" style="--i: 7" :aria-label="t('machine.auto.e040a458')">
    <header class="mv-card-head mv-containers-head">
      <div class="mv-title-row">
        <h3 class="mv-eyebrow">{{ t('machine.auto.e040a458') }}</h3>
        <span class="count">{{ containers.length }}</span>
        <span class="mv-card-sub mv-inline-sub">{{ t('machine.auto.3092a03e') }}</span>
      </div>
      <div class="mv-container-tools">
        <label class="search mv-container-search">
          <Search :size="11" />
          <input
            v-model="query"
            type="search"
            :placeholder="t('machine.auto.f43d536e')"
            :aria-label="t('machine.auto.95308899')"
          />
          <button
            v-if="query"
            type="button"
            class="mv-search-clear"
            :aria-label="t('machine.auto.79485962')"
            @click="query = ''"
          >
            <X :size="10" />
          </button>
        </label>
        <div class="mv-seg mv-seg-filter" role="tablist" :aria-label="t('machine.auto.0b8fd0fd')">
          <button
            type="button"
            role="tab"
            :aria-selected="status === 'all'"
            :class="{ active: status === 'all' }"
            @click="setStatus('all')"
          > {{ t('machine.auto.6a720856') }} <span class="mv-seg-count">{{ counts.all }}</span>
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="status === 'running'"
            :class="{ active: status === 'running' }"
            @click="setStatus('running')"
          > {{ t('machine.auto.73989d9c') }} <span class="mv-seg-count">{{ counts.running }}</span>
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="status === 'stopped'"
            :class="{ active: status === 'stopped' }"
            @click="setStatus('stopped')"
          > {{ t('machine.auto.51e9111b') }} <span class="mv-seg-count">{{ counts.stopped }}</span>
          </button>
        </div>

        <div class="fleet-view-toggle" role="group" :aria-label="t('nodes.viewLabel')">
          <button
            type="button"
            :class="{ active: viewMode === 'cards' }"
            :aria-pressed="viewMode === 'cards'"
            :title="t('nodes.viewCards')"
            :aria-label="t('nodes.viewCards')"
            @click="viewMode = 'cards'"
          >
            <LayoutGrid :size="13" />
          </button>
          <button
            type="button"
            :class="{ active: viewMode === 'table' }"
            :aria-pressed="viewMode === 'table'"
            :title="t('nodes.viewTable')"
            :aria-label="t('nodes.viewTable')"
            @click="viewMode = 'table'"
          >
            <List :size="13" />
          </button>
        </div>
      </div>
    </header>

    <div v-if="!containers.length" class="mv-empty-mini">
      <Play :size="16" />
      <p>{{ t('machine.auto.ed7695c7') }}</p>
    </div>
    <div v-else-if="!filtered.length" class="mv-empty-mini">
      <Search :size="16" />
      <p>{{ t('machine.auto.54f6de51') }}</p>
      <button type="button" class="ghost small" @click="clearFilters">{{ t('machine.auto.41222671') }}</button>
    </div>
    <div v-else-if="viewMode === 'cards'" class="ct-grid">
      <ContainerCard
        v-for="c in filtered"
        :key="c.id"
        :container="c"
        :snapshot="snapshot"
        :machine-id="machineId"
        :stack-id="stackIdFor(c)"
        :busy="busy"
        :menu-open="rowMenu === c.id"
        @open="openContainer"
        @action="runMenuAction"
        @toggle-menu="toggleRowMenu"
        @close-menu="closeMenu"
      />
    </div>
    <div v-else class="mv-ct-wrap">
      <div class="mv-ct-head" aria-hidden="true">
        <span>{{ t('machine.auto.e6443af9') }}</span>
        <span>{{ t('machine.auto.a7250206') }}</span>
        <span>CPU</span>
        <span>{{ t('machine.auto.89c8a285') }}</span>
        <span>{{ t('ports.auto.c3d3f941') }}</span>
        <span>{{ t('machine.auto.50e19fda') }}</span>
        <span class="mv-ct-head-actions">{{ t('machine.auto.c3cd636a') }}</span>
      </div>
      <div class="mv-ct-body">
        <div
          v-for="(c, index) in filtered"
          :key="c.id"
          :class="['mv-ct-row', 'mv-ct-row-link', { 'menu-open': rowMenu === c.id }]"
          @click="openContainer($event, c)"
        >
          <div class="mv-ct-name">
            <RouterLink
              :to="containerPath(machineId, c.id)"
              class="mv-ct-name-link"
              :title="c.name"
            >
              <strong>{{ c.name }}</strong>
            </RouterLink>
            <div class="mv-ct-meta">
              <RouterLink
                v-if="stackIdFor(c)"
                :to="stackPath(machineId, stackIdFor(c))"
                class="c-stack c-stack-link"
                :title="t('machine.containers.openStack', { stack: c.stack })"
              >
                {{ c.stack }}
              </RouterLink>
              <span v-else-if="c.stack" class="c-stack">{{ c.stack }}</span>
              <span v-if="c.service" class="muted tiny">{{ c.service }}</span>
            </div>
          </div>
          <div class="mv-ct-state">
            <span :class="['mv-state', isRunning(c) ? 'is-up' : 'is-down']">
              <span :class="['c-dot', { off: !isRunning(c) }]" />
              {{ c.state }}
            </span>
          </div>
          <div class="mv-ct-cpu">
            <span class="mv-num">{{ cpuValue(c) }}</span>
            <span v-if="c.stats" class="mv-mini-bar" aria-hidden="true">
              <i :style="{ '--w': `${cpuBar(c)}%` }" />
            </span>
          </div>
          <div class="mv-ct-mem">
            <span class="mv-num">{{ memValue(c) }}</span>
            <small v-if="c.stats" class="mv-num">{{ formatPercent(c.stats.mem_percent, 1) }}</small>
          </div>
          <div class="mv-ct-ports">
            <ContainerPorts :ports="resolveContainerPorts(snapshot, c)" />
          </div>
          <div class="mv-ct-image" :title="c.image">{{ c.image }}</div>
          <div class="mv-ct-actions">
            <button
              v-if="!isRunning(c)"
              type="button"
              class="icon-btn"
              :title="t('machine.auto.952f3754')"
              :aria-label="t('machine.auto.2b04e433')"
              :disabled="!!busy"
              @click="emit('container-action', c, 'container.start')"
            >
              <Play :size="12" />
            </button>
            <button
              v-if="isRunning(c)"
              type="button"
              class="icon-btn"
              :title="t('machine.auto.9e253470')"
              :aria-label="t('machine.auto.ab36800d')"
              :disabled="!!busy"
              @click="emit('container-action', c, 'container.stop')"
            >
              <Square :size="12" />
            </button>
            <RouterLink
              :to="containerPath(machineId, c.id, 'logs')"
              class="icon-btn"
              :title="t('machine.auto.126dd3b7')"
              :aria-label="t('machine.auto.573d337f')"
              @click.stop
            >
              <Terminal :size="12" />
            </RouterLink>
            <button
              type="button"
              class="icon-btn"
              :title="t('machine.auto.b134bd55')"
              :aria-label="t('machine.auto.ecb7d6ff')"
              :disabled="!!busy"
              @click="emit('container-action', c, 'container.restart')"
            >
              <RotateCw :size="12" />
            </button>
            <div class="stack-menu" @click.stop>
              <button
                type="button"
                class="icon-btn"
                aria-haspopup="menu"
                :aria-expanded="rowMenu === c.id"
                :title="t('stack.auto.8fd32282')"
                :aria-label="t('stack.auto.8fd32282')"
                @click="toggleRowMenu(c.id)"
              >
                <Ellipsis :size="13" />
              </button>
              <div
                v-if="rowMenu === c.id"
                role="menu"
                :class="['stack-menu-pop', 'row-menu-pop', 'mv-ct-menu-pop', { 'is-up': filtered.length > 1 && index >= filtered.length - 1 }]"
              >
                <RouterLink
                  v-if="isRunning(c)"
                  role="menuitem"
                  class="ct-menu-link"
                  :to="containerPath(machineId, c.id, 'stats')"
                  @click="closeMenu"
                >
                  <Activity :size="12" />
                  <span>{{ t('machine.auto.be763e9a') }}</span>
                </RouterLink>
                <RouterLink
                  role="menuitem"
                  class="ct-menu-link"
                  :to="containerPath(machineId, c.id, 'details')"
                  @click="closeMenu"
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
                  @click="runMenuAction(c, 'container.remove')"
                >
                  <Trash2 :size="12" />
                  <span>{{ t('machine.auto.e963907d') }}</span>
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
