<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, Check, Copy, MoreHorizontal, Trash2 } from '@lucide/vue'

const props = defineProps({
  machine: { type: Object, required: true },
  ip: { type: String, default: '' },
})

const emit = defineEmits(['open', 'remove'])
const { t } = useI18n()

const open = ref(false)
const copied = ref('')
const rootEl = ref(null)
let copyTimer = null

function toggle() {
  open.value = !open.value
}

function close() {
  open.value = false
}

function onDocClick(event) {
  if (!open.value) return
  if (rootEl.value && !rootEl.value.contains(event.target)) {
    open.value = false
  }
}

function onKeyDown(event) {
  if (event.key === 'Escape' && open.value) open.value = false
}

async function copyValue(kind, value) {
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    copied.value = kind
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      copied.value = ''
      open.value = false
    }, 650)
  } catch {
    open.value = false
  }
}

function handleOpen() {
  open.value = false
  emit('open', props.machine)
}

function handleRemove() {
  open.value = false
  emit('remove', props.machine)
}

onMounted(() => {
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onKeyDown)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onKeyDown)
  clearTimeout(copyTimer)
})
</script>

<template>
  <div ref="rootEl" class="fmenu" @click.stop.prevent>
    <button
      type="button"
      class="fmenu-trigger"
      :aria-expanded="open"
      :aria-label="t('nodes.actionsAria', { name: machine.name })"
      @click.stop.prevent="toggle"
    >
      <MoreHorizontal :size="14" />
    </button>

    <div v-if="open" class="fmenu-panel" role="menu">
      <button type="button" class="fmenu-item" role="menuitem" @click.stop.prevent="handleOpen">
        <ArrowUpRight :size="13" />
        <span>{{ t('nodes.openNode') }}</span>
      </button>
      <button
        type="button"
        class="fmenu-item"
        role="menuitem"
        @click.stop.prevent="copyValue('key', machine.publicKey)"
      >
        <Check v-if="copied === 'key'" :size="13" />
        <Copy v-else :size="13" />
        <span>{{ copied === 'key' ? t('nodes.copied') : t('nodes.copyKey') }}</span>
      </button>
      <button
        v-if="ip"
        type="button"
        class="fmenu-item"
        role="menuitem"
        @click.stop.prevent="copyValue('ip', ip)"
      >
        <Check v-if="copied === 'ip'" :size="13" />
        <Copy v-else :size="13" />
        <span>{{ copied === 'ip' ? t('nodes.copied') : t('nodes.copyIp') }}</span>
      </button>
      <div class="fmenu-sep" />
      <button
        type="button"
        class="fmenu-item danger"
        role="menuitem"
        @click.stop.prevent="handleRemove"
      >
        <Trash2 :size="13" />
        <span>{{ t('nodes.removeShort') }}</span>
      </button>
    </div>
  </div>
</template>
