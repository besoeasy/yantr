<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { Check } from '@lucide/vue'
import { useI18n } from 'vue-i18n'
import { SUPPORTED_LOCALES, localeMeta } from '../i18n/locales.js'
import { setLocale } from '../i18n/index.js'

const { t, locale } = useI18n()
const open = ref(false)
const root = ref(null)
const trigger = ref(null)
const menu = ref(null)

const current = computed(() => localeMeta(locale.value))

function choose(code) {
  setLocale(code)
  open.value = false
}

function closeMenu(refocus = false) {
  if (!open.value) return
  open.value = false
  if (refocus) nextTick(() => trigger.value?.focus())
}

function focusOption(index) {
  const options = menu.value?.querySelectorAll('.lang-option') || []
  if (!options.length) return
  const at = ((index % options.length) + options.length) % options.length
  options[at]?.focus()
}

function openAndFocus(index) {
  open.value = true
  nextTick(() => {
    const options = menu.value?.querySelectorAll('.lang-option') || []
    const active = [...options].findIndex((option) => option.dataset.code === locale.value)
    focusOption(active >= 0 ? active : index)
  })
}

function onTriggerKeydown(event) {
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    openAndFocus(0)
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    openAndFocus(-1)
  }
}

function onMenuKeydown(event) {
  const options = [...(menu.value?.querySelectorAll('.lang-option') || [])]
  if (!options.length) return
  const at = options.indexOf(document.activeElement)
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    focusOption(at + 1)
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    focusOption(at - 1)
  } else if (event.key === 'Home') {
    event.preventDefault()
    focusOption(0)
  } else if (event.key === 'End') {
    event.preventDefault()
    focusOption(options.length - 1)
  } else if (event.key === 'Escape') {
    event.preventDefault()
    closeMenu(true)
  }
}

function onDocumentClick(event) {
  if (!open.value) return
  if (root.value && !root.value.contains(event.target)) closeMenu()
}

function onDocumentKeydown(event) {
  if (event.key === 'Escape' && open.value) closeMenu(true)
}

function onFocusOut(event) {
  if (!open.value) return
  if (root.value && !root.value.contains(event.relatedTarget)) open.value = false
}

onMounted(() => {
  document.addEventListener('click', onDocumentClick)
  document.addEventListener('keydown', onDocumentKeydown)
})
onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentClick)
  document.removeEventListener('keydown', onDocumentKeydown)
})
</script>

<template>
  <div ref="root" class="lang-picker" @focusout="onFocusOut">
    <button
      ref="trigger"
      type="button"
      class="shell-icon lang-trigger"
      :class="{ active: open }"
      :title="t('language.change')"
      :aria-label="t('language.change')"
      aria-haspopup="listbox"
      :aria-expanded="open"
      :aria-controls="open ? 'lang-picker-menu' : undefined"
      @click="open = !open"
      @keydown="onTriggerKeydown"
    >
      <span class="lang-trigger-flag" aria-hidden="true">{{ current.flag }}</span>
      <span class="sidebar-tip">{{ current.native }}</span>
    </button>
    <Transition name="lang-pop">
      <div
        v-if="open"
        id="lang-picker-menu"
        ref="menu"
        class="lang-menu"
        role="listbox"
        :aria-label="t('language.menuLabel')"
        @keydown="onMenuKeydown"
      >
        <button
          v-for="item in SUPPORTED_LOCALES"
          :key="item.code"
          type="button"
          role="option"
          class="lang-option"
          :class="{ active: item.code === locale }"
          :aria-selected="item.code === locale"
          :data-code="item.code"
          :lang="item.code"
          @click="choose(item.code)"
        >
          <span v-if="item.code === locale" class="lang-option-bar" aria-hidden="true" />
          <span class="lang-option-flag" aria-hidden="true">{{ item.flag }}</span>
          <span class="lang-option-native">{{ item.native }}</span>
          <Check v-if="item.code === locale" :size="14" class="lang-option-check" />
        </button>
      </div>
    </Transition>
  </div>
</template>
