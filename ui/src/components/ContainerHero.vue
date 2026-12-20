<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Box,
  Check,
  Copy,
  Ellipsis,
  Layers,
  Play,
  RefreshCw,
  RotateCw,
  Square,
  Terminal,
  Trash2,
} from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { stackPath } from '../lib/stacks.js'

const { t } = useI18n()

const props = defineProps({
  machineId: { type: String, required: true },
  container: { type: Object, required: true },
  stackId: { type: String, default: '' },
  running: { type: Boolean, default: false },
  health: { type: String, default: '' },
  busy: { type: String, default: '' },
})

const emit = defineEmits(['action', 'refresh', 'jump-logs'])

const menuOpen = ref(false)
const copiedId = ref(false)
let copyTimer = null

const shortId = () => String(props.container?.id || '').slice(0, 12)

function closeMenu() {
  menuOpen.value = false
}

function toggleMenu() {
  menuOpen.value = !menuOpen.value
}

function runAction(action) {
  closeMenu()
  emit('action', action)
}

function jumpLogs() {
  closeMenu()
  emit('jump-logs')
}

async function copyContainerId() {
  if (!props.container?.id) return
  if (await copyText(props.container.id)) {
    copiedId.value = true
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      copiedId.value = false
    }, 1500)
  }
}

function onKeydown(event) {
  if (event.key === 'Escape') closeMenu()
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('click', closeMenu)
})

onBeforeUnmount(() => {
  clearTimeout(copyTimer)
  window.removeEventListener('keydown', onKeydown)
  document.removeEventListener('click', closeMenu)
})
</script>

<template>
  <header class="card stack-hero ct-hero">
    <div class="stack-hero-main">
      <div class="tile stack-app-tile" style="--app-hue: 215">
        <Box :size="18" />
      </div>
      <div class="stack-hero-text">
        <div class="stack-hero-title">
          <h2>{{ container.name }}</h2>
          <span :class="['pill', { ok: running }]">{{ container.state }}</span>
          <span v-if="health" :class="['pill', { ok: health === 'healthy' }]">{{ health }}</span>
          <button
            v-if="shortId()"
            type="button"
            class="chip ct-id-chip"
            :title="t('containerPage.copyId')"
            @click="copyContainerId"
          >
            <Check v-if="copiedId" :size="10" />
            <Copy v-else :size="10" />
            <span>{{ copiedId ? t('nodePage.copied') : shortId() }}</span>
          </button>
        </div>
        <div class="ct-hero-meta">
          <span v-if="container.image" class="chip mono ct-image-chip" :title="container.image">
            {{ container.image }}
          </span>
          <RouterLink
            v-if="stackId"
            :to="stackPath(machineId, stackId)"
            class="c-stack c-stack-link"
            :title="t('machine.containers.openStack', { stack: container.stack })"
          >
            <Layers :size="10" aria-hidden="true" />
            {{ container.stack }}
          </RouterLink>
          <span v-if="container.service" class="muted tiny">{{ container.service }}</span>
        </div>
      </div>
    </div>

    <div class="head-actions stack-hero-actions">
      <button
        v-if="!running"
        type="button"
        class="primary small"
        :disabled="!!busy"
        @click="runAction('container.start')"
      >
        <Play :size="12" />
        {{ t('stackPage.start') }}
      </button>
      <template v-else>
        <button
          type="button"
          class="primary small"
          :disabled="!!busy"
          @click="runAction('container.restart')"
        >
          <RotateCw :size="12" />
          {{ t('stackPage.restart') }}
        </button>
        <button
          type="button"
          class="ghost small"
          :disabled="!!busy"
          @click="runAction('container.stop')"
        >
          <Square :size="12" />
          {{ t('machine.auto.9e253470') }}
        </button>
      </template>
      <button
        type="button"
        class="ghost small icon-only"
        :disabled="!!busy"
        :title="t('stack.auto.0a7bf430')"
        :aria-label="t('stack.auto.0a7bf430')"
        @click="emit('refresh')"
      >
        <RefreshCw :size="12" :class="{ spin: busy === 'refresh' }" />
      </button>

      <div class="stack-menu" @click.stop>
        <button
          type="button"
          class="ghost small icon-only"
          aria-haspopup="menu"
          :aria-expanded="menuOpen"
          :title="t('stack.auto.8fd32282')"
          :aria-label="t('stack.auto.8fd32282')"
          @click="toggleMenu"
        >
          <Ellipsis :size="14" />
        </button>
        <div v-if="menuOpen" role="menu" class="stack-menu-pop mv-ct-menu-pop">
          <button type="button" role="menuitem" @click="jumpLogs">
            <Terminal :size="12" />
            <span>{{ t('drawer.logs') }}</span>
          </button>
          <RouterLink
            v-if="stackId"
            role="menuitem"
            class="ct-menu-link"
            :to="stackPath(machineId, stackId)"
            @click="closeMenu"
          >
            <Layers :size="12" />
            <span>{{ t('containerPage.openStack') }}</span>
          </RouterLink>
          <div class="stack-menu-sep" role="separator" />
          <button
            type="button"
            role="menuitem"
            class="danger"
            :disabled="!!busy"
            @click="runAction('container.remove')"
          >
            <Trash2 :size="12" />
            <span>{{ t('machine.auto.e963907d') }}</span>
          </button>
        </div>
      </div>
    </div>
  </header>
</template>
