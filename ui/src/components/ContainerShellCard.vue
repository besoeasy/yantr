<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Copy, Terminal } from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import CommandText from './CommandText.vue'

const { t } = useI18n()

const props = defineProps({
  container: { type: Object, required: true },
  running: { type: Boolean, default: false },
})

const copied = ref(false)
let copyTimer = null

function shellTarget(container) {
  const raw = String(container?.name || container?.id?.slice(0, 12) || '').trim()
  if (!raw) return ''
  if (/^[A-Za-z0-9_.-]+$/.test(raw)) return raw
  return `'${raw.replace(/'/g, `'\\''`)}'`
}

const shellCommand = computed(() => {
  const target = shellTarget(props.container)
  if (!target) return ''
  return `podman exec -it ${target} sh -c 'command -v bash >/dev/null 2>&1 && exec bash || exec sh'`
})

async function copyCommand() {
  if (!shellCommand.value) return
  if (await copyText(shellCommand.value)) {
    copied.value = true
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      copied.value = false
    }, 1500)
  }
}

onBeforeUnmount(() => {
  clearTimeout(copyTimer)
})
</script>

<template>
  <section v-if="shellCommand" class="ct-section" :aria-label="t('containerPage.shellAccess')">
    <div class="sec-head">
      <div class="sec-title">
        <Terminal :size="12" aria-hidden="true" />
        {{ t('containerPage.shellAccess') }}
      </div>
    </div>

    <div class="mv-card ct-shell-card">
      <template v-if="running">
        <div class="ct-shell-bar">
          <code class="ct-shell-code"><CommandText :command="shellCommand" /></code>
          <button
            type="button"
            class="ghost small ct-shell-copy"
            :aria-label="copied ? t('nodePage.copied') : t('nodePage.copy')"
            @click="copyCommand"
          >
            <Check v-if="copied" :size="12" />
            <Copy v-else :size="12" />
            <span>{{ copied ? t('nodePage.copied') : t('nodePage.copy') }}</span>
          </button>
        </div>
        <p class="muted tiny ct-shell-hint">{{ t('containerPage.shellHint') }}</p>
      </template>
      <p v-else class="muted tiny ct-shell-hint">{{ t('containerPage.shellStopped') }}</p>
    </div>
  </section>
</template>
