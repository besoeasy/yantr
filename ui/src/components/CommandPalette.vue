<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  CornerDownLeft,
  HardDrive,
  Layers,
  Moon,
  Plus,
  Rocket,
  Search,
  Server,
  Share2,
  SlidersHorizontal,
  Sun,
  Terminal,
} from '@lucide/vue'
import { buildCommands, filterCommands } from '../lib/commands.js'
import { state } from '../composables/useDashboard.js'
import { theme, toggleTheme } from '../composables/useTheme.js'

const props = defineProps({ open: { type: Boolean, default: false } })
const emit = defineEmits(['close'])

const router = useRouter()
const { t } = useI18n()
const query = ref('')
const active = ref(0)
const input = ref(null)

const icons = {
  nodes: Server,
  plus: Plus,
  settings: SlidersHorizontal,
  stacks: Layers,
  containers: Terminal,
  storage: HardDrive,
  sharing: Share2,
  deploy: Rocket,
}

function iconFor(command) {
  if (command.icon === 'theme') return theme.value === 'dark' ? Sun : Moon
  return icons[command.icon] || Server
}

const commands = computed(() =>
  buildCommands({ machines: state.machines, theme: theme.value, t }),
)
const results = computed(() => filterCommands(commands.value, query.value))

watch(
  () => props.open,
  (open) => {
    if (!open) return
    query.value = ''
    active.value = 0
    nextTick(() => input.value?.focus())
  },
)

watch(results, () => {
  active.value = 0
})

function run(command) {
  if (!command) return
  emit('close')
  if (command.action === 'theme') {
    toggleTheme()
    return
  }
  if (command.to) router.push(command.to)
}

function onKeydown(event) {
  const count = results.value.length
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    if (count) active.value = (active.value + 1) % count
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    if (count) active.value = (active.value - 1 + count) % count
  } else if (event.key === 'Enter') {
    event.preventDefault()
    run(results.value[active.value])
  } else if (event.key === 'Escape') {
    emit('close')
  }
}

function groupStart(index) {
  if (index === 0) return true
  return results.value[index - 1].group !== results.value[index].group
}
</script>

<template>
  <div v-if="open" class="modal-backdrop palette-backdrop" @click.self="emit('close')">
    <div class="palette" role="dialog" aria-modal="true" :aria-label="t('palette.aria')">
      <div class="palette-search">
        <Search :size="14" />
        <input
          ref="input"
          v-model="query"
          type="text"
          :placeholder="t('palette.placeholder')"
          :aria-label="t('palette.searchAria')"
          spellcheck="false"
          autocomplete="off"
          @keydown="onKeydown"
        />
        <span class="palette-key">esc</span>
      </div>

      <div v-if="!results.length" class="palette-empty">
        {{ t('palette.empty', { query: query.trim() }) }}
      </div>
      <div v-else class="palette-list" role="listbox">
        <template v-for="(command, index) in results" :key="command.id">
          <div v-if="groupStart(index)" class="palette-group">{{ command.group }}</div>
          <button
            type="button"
            :class="['palette-row', { active: index === active }]"
            role="option"
            :aria-selected="index === active"
            @mousemove="active = index"
            @click="run(command)"
          >
            <span class="palette-icon"><component :is="iconFor(command)" :size="13" /></span>
            <span class="palette-label">{{ command.label }}</span>
            <span class="palette-hint">{{ command.hint }}</span>
            <CornerDownLeft v-if="index === active" :size="11" class="palette-enter" />
          </button>
        </template>
      </div>

      <div class="palette-foot">
        <span><kbd>↑</kbd><kbd>↓</kbd> {{ t('palette.navigate') }}</span>
        <span><kbd>↵</kbd> {{ t('palette.open') }}</span>
        <span><kbd>esc</kbd> {{ t('palette.close') }}</span>
      </div>
    </div>
  </div>
</template>
