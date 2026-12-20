<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Copy, Eraser, LoaderCircle, Play, Terminal } from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { runCommand } from '../composables/useDashboard.js'
import CommandText from './CommandText.vue'

const { t } = useI18n()

const props = defineProps({
  machine: { type: Object, default: null },
  container: { type: Object, required: true },
  running: { type: Boolean, default: false },
})

const copied = ref(false)
const copiedEntryId = ref(0)
let copyTimer = null
let entryCopyTimer = null
let nextEntryId = 1

const cmdInput = ref('')
const execRunning = ref(false)
const execError = ref('')
const entries = ref([])
const cmdHistory = ref([])
const historyIndex = ref(-1)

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

async function copyOutput(entry) {
  if (!entry?.output) return
  if (await copyText(entry.output)) {
    copiedEntryId.value = entry.id
    clearTimeout(entryCopyTimer)
    entryCopyTimer = setTimeout(() => {
      if (copiedEntryId.value === entry.id) copiedEntryId.value = 0
    }, 1500)
  }
}

async function execute() {
  const command = cmdInput.value.trim()
  if (!command || !props.machine || !props.running || execRunning.value) return
  execRunning.value = true
  execError.value = ''
  if (cmdHistory.value[0] !== command) {
    cmdHistory.value.unshift(command)
    if (cmdHistory.value.length > 50) cmdHistory.value.pop()
  }
  historyIndex.value = -1
  try {
    const res = await runCommand(
      props.machine,
      'container.exec',
      {
        id: props.container.id,
        command,
      },
      { timeoutMs: 3 * 60 * 1000 },
    )
    entries.value.unshift({
      id: nextEntryId++,
      command: res?.command || command,
      output: String(res?.output ?? ''),
      exitCode: Number(res?.exit_code ?? 0),
      truncated: Boolean(res?.truncated),
      timedOut: Boolean(res?.timed_out),
      durationMs: Number(res?.duration_ms ?? 0),
    })
    cmdInput.value = ''
  } catch (err) {
    execError.value = err?.message || String(err)
  } finally {
    execRunning.value = false
  }
}

function onInputKeydown(event) {
  if (event.key === 'ArrowUp') {
    if (!cmdHistory.value.length) return
    event.preventDefault()
    const next = Math.min(cmdHistory.value.length - 1, historyIndex.value + 1)
    historyIndex.value = next
    cmdInput.value = cmdHistory.value[next]
  } else if (event.key === 'ArrowDown') {
    if (historyIndex.value < 0) return
    event.preventDefault()
    const next = historyIndex.value - 1
    historyIndex.value = next
    cmdInput.value = next >= 0 ? cmdHistory.value[next] : ''
  }
}

function clearEntries() {
  entries.value = []
  execError.value = ''
}

watch(
  () => props.container?.id,
  () => {
    entries.value = []
    execError.value = ''
    cmdInput.value = ''
    historyIndex.value = -1
  },
)

onBeforeUnmount(() => {
  clearTimeout(copyTimer)
  clearTimeout(entryCopyTimer)
})
</script>

<template>
  <section v-if="shellCommand" class="ct-section" :aria-label="t('containerPage.shellAccess')">
    <div class="sec-head">
      <div class="sec-title">
        <Terminal :size="12" aria-hidden="true" />
        {{ t('containerPage.shellAccess') }}
      </div>
      <button
        v-if="entries.length"
        type="button"
        class="ghost small"
        @click="clearEntries"
      >
        <Eraser :size="11" />
        <span>{{ t('containerPage.execClear') }}</span>
      </button>
    </div>

    <div class="mv-card ct-shell-card">
      <template v-if="running">
        <form class="ct-exec-form" @submit.prevent="execute">
          <span class="ct-exec-prompt" aria-hidden="true">$</span>
          <input
            v-model="cmdInput"
            type="text"
            class="ct-exec-input"
            :placeholder="t('containerPage.execPlaceholder')"
            :aria-label="t('containerPage.execPlaceholder')"
            :disabled="execRunning || !machine"
            autocomplete="off"
            spellcheck="false"
            @keydown="onInputKeydown"
          />
          <button
            type="submit"
            class="primary small ct-exec-run"
            :disabled="execRunning || !cmdInput.trim() || !machine"
          >
            <LoaderCircle v-if="execRunning" :size="12" class="spin" />
            <Play v-else :size="12" />
            <span>{{ execRunning ? t('containerPage.execRunning') : t('containerPage.execRun') }}</span>
          </button>
        </form>
        <p class="muted tiny ct-shell-hint">{{ t('containerPage.execHint') }}</p>

        <p v-if="execError" class="banner error-banner ct-exec-error">{{ execError }}</p>

        <div v-if="entries.length" class="ct-exec-log">
          <article v-for="entry in entries" :key="entry.id" class="ct-exec-entry">
            <header class="ct-exec-head">
              <code class="ct-exec-cmd">$ {{ entry.command }}</code>
              <div class="ct-exec-meta">
                <span v-if="entry.timedOut" class="pill ct-exec-warn">
                  {{ t('containerPage.execTimedOut') }}
                </span>
                <span v-else :class="['pill', { ok: entry.exitCode === 0, 'ct-exec-fail': entry.exitCode !== 0 }]">
                  {{ entry.exitCode }}
                </span>
                <span v-if="entry.truncated" class="pill">
                  {{ t('containerPage.execTruncated') }}
                </span>
                <span class="muted tiny mv-num">{{ entry.durationMs }} ms</span>
                <button
                  v-if="entry.output"
                  type="button"
                  class="icon-btn"
                  :title="copiedEntryId === entry.id ? t('nodePage.copied') : t('nodePage.copy')"
                  :aria-label="copiedEntryId === entry.id ? t('nodePage.copied') : t('nodePage.copy')"
                  @click="copyOutput(entry)"
                >
                  <Check v-if="copiedEntryId === entry.id" :size="11" />
                  <Copy v-else :size="11" />
                </button>
              </div>
            </header>
            <pre v-if="entry.output" class="ct-exec-out">{{ entry.output }}</pre>
            <p v-else class="muted tiny ct-exec-empty">{{ t('containerPage.execNoOutput') }}</p>
          </article>
        </div>

        <div class="ct-shell-divider" />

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
