<script setup>
import { useI18n } from 'vue-i18n'
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { Braces, CircleAlert, LoaderCircle, Plus, Server, TriangleAlert } from '@lucide/vue'
import { formatCompose, lintCompose } from '../lib/compose.js'
const { t } = useI18n()

const props = defineProps({
  modelValue: { type: String, default: '' },
  rows: { type: Number, default: 16 },
  placeholder: { type: String, default: '' },
  ariaLabel: { type: String, default: '' },
  // Optional async check run on the node; resolves to { name, services }.
  validate: { type: Function, default: null },
})
const emit = defineEmits(['update:modelValue'])

const textarea = ref(null)
const result = ref(lintCompose(props.modelValue))
const cursor = ref({ line: 1, column: 1 })
const remote = ref(null)
let timer = null

const snippets = [
  {
    id: 'x-yantr',
    label: 'x-yantr',
    text: 'x-yantr:\n  name: "My app"\n  description: ""\n  ports:\n    - {port: 80, protocol: HTTP, show: true, label: "Web", service: web}\n',
  },
  {
    id: 'service',
    label: 'service',
    text: '  web:\n    image: nginx:alpine\n    restart: unless-stopped\n    ports:\n      - "80:80"\n',
  },
  {
    id: 'healthcheck',
    label: 'healthcheck',
    text: '    healthcheck:\n      test: ["CMD-SHELL", "curl -fsS http://localhost/ || exit 1"]\n      interval: 30s\n      timeout: 5s\n      retries: 3\n',
  },
  {
    id: 'volume',
    label: 'volume',
    text: '    volumes:\n      - web_data:/data\n',
  },
]

function runLint(text) {
  result.value = lintCompose(text)
}

watch(
  () => props.modelValue,
  (text) => {
    if (timer) clearTimeout(timer)
    timer = setTimeout(() => runLint(text), 180)
    remote.value = null
  },
)

onMounted(() => runLint(props.modelValue))

const status = computed(() => {
  const { errors, warnings, issues } = result.value
  if (errors) {
    const label = t('compose.errorCount', { count: errors }, errors)
    return {
      tone: 'error',
      label: warnings
        ? `${label} · ${t('compose.warningCount', { count: warnings }, warnings)}`
        : label,
    }
  }
  if (warnings) {
    return { tone: 'warning', label: t('compose.warningCount', { count: warnings }, warnings) }
  }
  return {
    tone: 'ok',
    label: issues.length
      ? t('compose.valid')
      : props.modelValue.trim()
        ? t('compose.validYaml')
        : t('compose.empty'),
  }
})

const issues = computed(() => result.value.issues)

function onInput(event) {
  emit('update:modelValue', event.target.value)
  updateCursor(event.target)
}

function updateCursor(el) {
  const before = el.value.slice(0, el.selectionStart)
  const lines = before.split('\n')
  cursor.value = { line: lines.length, column: lines[lines.length - 1].length + 1 }
}

function format() {
  const formatted = formatCompose(props.modelValue)
  result.value = formatted.issues
  if (formatted.formatted) emit('update:modelValue', formatted.text)
}

function insertSnippet(snippet) {
  const el = textarea.value
  const text = props.modelValue
  const start = el ? el.selectionStart : text.length
  const end = el ? el.selectionEnd : text.length
  const needsNewline = start > 0 && text[start - 1] !== '\n'
  const insert = (needsNewline ? '\n' : '') + snippet.text
  const next = text.slice(0, start) + insert + text.slice(end)
  emit('update:modelValue', next)
  const caret = start + insert.length
  nextTick(() => {
    el?.focus()
    el?.setSelectionRange(caret, caret)
    if (el) updateCursor(el)
  })
}

async function validateOnNode() {
  if (!props.validate) return
  remote.value = { state: 'loading', message: t('compose.checkingNode') }
  try {
    const info = await props.validate(props.modelValue)
    const parts = []
    if (info?.name) parts.push(info.name)
    if (info?.services) {
      parts.push(t('compose.serviceCount', { count: info.services }, info.services))
    }
    remote.value = {
      state: 'ok',
      message: parts.length
        ? t('compose.nodeValid', { parts: parts.join(' · ') })
        : t('compose.nodeAccepted'),
    }
  } catch (err) {
    remote.value = { state: 'error', message: err?.message || t('compose.nodeFailed') }
  }
}

function jumpTo(issue) {
  const el = textarea.value
  if (!el) return
  const lines = el.value.split('\n')
  const target = Math.max(1, Math.min(issue.line, lines.length))
  let start = 0
  for (let i = 0; i < target - 1; i++) start += lines[i].length + 1
  const end = start + lines[target - 1].length
  nextTick(() => {
    el.focus()
    el.setSelectionRange(start, end)
    const lineHeight = parseFloat(getComputedStyle(el).lineHeight) || 17
    el.scrollTop = Math.max(0, (target - 3) * lineHeight)
    updateCursor(el)
  })
}

// Small editor conveniences: Tab indents with two spaces, Shift+Tab outdents,
// and Enter keeps the previous line's indentation.
function onKeydown(event) {
  const el = event.target
  if (!el || el.tagName !== 'TEXTAREA') return
  if (event.key === 'Tab') {
    event.preventDefault()
    const start = el.selectionStart
    const end = el.selectionEnd
    if (event.shiftKey) {
      const lineStart = el.value.lastIndexOf('\n', start - 1) + 1
      const remove = el.value.slice(lineStart, lineStart + 2) === '  ' ? 2 : 0
      if (!remove) return
      const next = el.value.slice(0, lineStart) + el.value.slice(lineStart + remove)
      emit('update:modelValue', next)
      nextTick(() => el.setSelectionRange(Math.max(lineStart, start - remove), Math.max(lineStart, end - remove)))
    } else {
      const next = `${el.value.slice(0, start)}  ${el.value.slice(end)}`
      emit('update:modelValue', next)
      nextTick(() => el.setSelectionRange(start + 2, start + 2))
    }
    return
  }
  if (event.key === 'Enter' && !event.metaKey && !event.ctrlKey && !event.shiftKey) {
    const start = el.selectionStart
    const lineStart = el.value.lastIndexOf('\n', start - 1) + 1
    const line = el.value.slice(lineStart, start)
    const indent = (line.match(/^[ ]*/) || [''])[0]
    const extra = /[:,]$/.test(line.trimEnd()) ? '  ' : ''
    const insert = `\n${indent}${extra}`
    event.preventDefault()
    const next = el.value.slice(0, start) + insert + el.value.slice(el.selectionEnd)
    emit('update:modelValue', next)
    const caret = start + insert.length
    nextTick(() => el.setSelectionRange(caret, caret))
  }
}

</script>

<template>
  <div class="compose-box">
    <div class="ce-bar">
      <span :class="['ce-status', status.tone]">
        <CircleAlert v-if="status.tone === 'error'" :size="11" />
        <TriangleAlert v-else-if="status.tone === 'warning'" :size="11" />
        <span class="ce-dot" v-else />
        {{ status.label }}
        <span class="ce-cursor">L{{ cursor.line }}:{{ cursor.column }}</span>
      </span>
      <span class="ce-actions">
        <button
          v-if="validate"
          type="button"
          class="ghost small ce-format"
          :disabled="!modelValue.trim() || remote?.state === 'loading'"
          :title="t('compose.auto.66a3961f')"
          @click="validateOnNode"
        >
          <LoaderCircle v-if="remote?.state === 'loading'" :size="11" class="spin" />
          <Server v-else :size="11" /> {{ t('compose.auto.32236e68') }} </button>
        <button
          type="button"
          class="ghost small ce-format"
          :disabled="!modelValue.trim()"
          :title="t('compose.auto.ddc6d878')"
          @click="format"
        >
          <Braces :size="11" /> {{ t('compose.auto.041a5dec') }} </button>
      </span>
    </div>
    <div class="ce-snippets" :aria-label="t('compose.auto.c746ff33')">
      <span class="ce-snippets-label">{{ t('compose.auto.95802daa') }}</span>
      <button
        v-for="snippet in snippets"
        :key="snippet.id"
        type="button"
        class="ce-snippet"
        :title="t('compose.insertSnippet', { label: snippet.label })"
        @click="insertSnippet(snippet)"
      >
        <Plus :size="10" />
        {{ snippet.label }}
      </button>
    </div>
    <textarea
      ref="textarea"
      :value="modelValue"
      class="compose-editor mono"
      :rows="rows"
      spellcheck="false"
      :aria-label="ariaLabel || t('compose.fileAria')"
      :placeholder="placeholder"
      :aria-invalid="result.errors > 0 ? 'true' : 'false'"
      @input="onInput"
      @keydown="onKeydown"
      @keyup="updateCursor($event.target)"
      @click="updateCursor($event.target)"
    />
    <p v-if="remote" :class="['ce-remote', remote.state]" role="status">
      <LoaderCircle v-if="remote.state === 'loading'" :size="11" class="spin" />
      <CircleAlert v-else-if="remote.state === 'error'" :size="11" />
      <span v-else class="ce-dot" />
      {{ remote.message }}
    </p>
    <ul v-if="issues.length" class="ce-issues" :aria-label="t('compose.auto.2da6f2ec')">
      <li v-for="(issue, index) in issues" :key="`${issue.line}:${issue.column}:${index}`">
        <button type="button" :class="['ce-issue', issue.severity]" @click="jumpTo(issue)">
          <span class="ce-issue-pos">{{ issue.line }}:{{ issue.column }}</span>
          <span class="ce-issue-msg">{{ issue.message }}</span>
        </button>
      </li>
    </ul>
  </div>
</template>
