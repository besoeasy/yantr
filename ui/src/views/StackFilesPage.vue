<script setup>
import { useI18n } from 'vue-i18n'
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  ChevronRight,
  CircleAlert,
  FileCode2,
  LoaderCircle,
  Plus,
  Save,
  Server,
  Trash2,
  TriangleAlert,
} from '@lucide/vue'
import { compactDiff, diffSummary, envRowsToMap, previewStackDiff } from '../lib/diff.js'
import { lintEnvEntries } from '../lib/deploy.js'
import { findMachineForStack } from '../lib/stacks.js'
import { runCommand, state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import ComposeEditor from '../components/ComposeEditor.vue'
const { t } = useI18n()

const route = useRoute()
const router = useRouter()

const stackId = computed(() => String(route.params.stackId || ''))
const machine = computed(() =>
  findMachineForStack(state.machines, state.snapshots, stackId.value, state.selectedId),
)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const stack = computed(
  () => snapshot.value?.stacks?.find((s) => s.id === stackId.value) || null,
)

const { busy, error, act } = useMachineOps(() => machine.value)

const envError = ref('')
const envCompose = ref('')
const envBaseCompose = ref('')
const envBaseEnv = ref({})
const envRows = ref([])
const envShowDiff = ref(false)
const envConfirming = ref(false)
const loadAttempted = ref(false)

const envLint = computed(() => lintEnvEntries(envRows.value))
const envIssueRows = computed(() => {
  const rows = new Set()
  for (const issue of envLint.value.issues) {
    if (issue.severity === 'error' && issue.line > 0) rows.add(issue.line - 1)
  }
  return rows
})

const envDiff = computed(() =>
  previewStackDiff({
    baseCompose: envBaseCompose.value,
    baseEnv: envBaseEnv.value,
    compose: envCompose.value,
    env: envRowsToMap(envRows.value),
  }),
)
const envComposeDiff = computed(() => compactDiff(envDiff.value.compose, 3))
const envDiffLabel = computed(() => diffSummary(envDiff.value))

async function loadFiles() {
  if (!stack.value || busy.value === 'stack.get') return
  loadAttempted.value = true
  envError.value = ''
  const res = await act('stack.get', { id: stack.value.id })
  if (!res) {
    envError.value = error.value || t('stackFiles.loadFailed')
    return
  }
  envCompose.value = res.compose || ''
  envBaseCompose.value = envCompose.value
  const env = res.env && typeof res.env === 'object' ? res.env : {}
  envBaseEnv.value = { ...env }
  envRows.value = Object.keys(env)
    .sort()
    .map((key) => ({ key, value: String(env[key] ?? '') }))
  if (!envRows.value.length) envRows.value = [{ key: '', value: '' }]
}

watch(
  stack,
  (s) => {
    if (s && !loadAttempted.value) loadFiles()
  },
  { immediate: true },
)

function onComposeInput() {
  envError.value = ''
  envConfirming.value = false
}

function onEnvInput() {
  envConfirming.value = false
}

function toggleDiff() {
  envShowDiff.value = !envShowDiff.value
  envConfirming.value = false
}

async function validateOnNode(compose) {
  if (!machine.value) throw new Error(t('stackFiles.noMachine'))
  const res = await runCommand(machine.value, 'stack.validate', { compose }, { timeoutMs: 20000 })
  envError.value = ''
  return res || {}
}

function addEnvRow() {
  envRows.value.push({ key: '', value: '' })
  envConfirming.value = false
}

function removeEnvRow(index) {
  envRows.value.splice(index, 1)
  if (!envRows.value.length) envRows.value.push({ key: '', value: '' })
  envConfirming.value = false
}

async function saveEnv() {
  if (!stack.value || !machine.value) return
  envError.value = ''
  if (!envCompose.value.trim()) {
    envError.value = t('stackFiles.emptyCompose')
    return
  }
  if (envLint.value.errors > 0) {
    const first = envLint.value.issues.find((issue) => issue.severity === 'error')
    envError.value = first
      ? t('stackFiles.envLineError', { line: first.line, message: first.message })
      : t('stackFiles.fixEnvFirst')
    return
  }
  const env = {}
  for (const row of envRows.value) {
    const key = String(row.key ?? '').trim()
    const value = String(row.value ?? '')
    if (!key) {
      if (value.trim()) {
        envError.value = t('stackFiles.valueNeedsName')
        return
      }
      continue
    }
    if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(key)) {
      envError.value = t('stackFiles.invalidVariable', { name: key })
      return
    }
    if (Object.prototype.hasOwnProperty.call(env, key)) {
      envError.value = t('stackFiles.duplicateVariable', { name: key })
      return
    }
    env[key] = value
  }
  try {
    await validateOnNode(envCompose.value)
  } catch (err) {
    envError.value = err?.message || t('stackFiles.validationFailed')
    return
  }
  const preview = previewStackDiff({
    baseCompose: envBaseCompose.value,
    baseEnv: envBaseEnv.value,
    compose: envCompose.value,
    env,
  })
  if (preview.hasChanges && !envConfirming.value) {
    envShowDiff.value = true
    envConfirming.value = true
    envError.value = ''
    return
  }
  const res = await act(
    'stack.deploy',
    { id: stack.value.id, compose: envCompose.value, env },
    { timeoutMs: 30 * 60 * 1000 },
  )
  if (!res) {
    envError.value = error.value || t('stackFiles.redeployFailed')
    return
  }
  router.push({ path: `/stacks/${stack.value.id}`, query: { files: '1' } })
}

</script>

<template>
  <div v-if="machine && stack" class="page machine-page stack-files-page">
    <div class="crumb">
      <RouterLink to="/nodes">{{ t('stackFiles.auto.9e325452') }}</RouterLink>
      <ChevronRight :size="11" />
      <RouterLink :to="`/nodes/${machine.id}`">{{ machine.name }}</RouterLink>
      <ChevronRight :size="11" />
      <RouterLink :to="`/stacks/${stack.id}`">{{ stack.metadata.name }}</RouterLink>
      <ChevronRight :size="11" />
      <b>{{ t('stackFiles.auto.6ce6c512') }}</b>
    </div>

    <div class="machine-view stack-view">
      <header class="card stack-hero">
        <div class="stack-hero-main">
          <div class="tile big"><FileCode2 :size="21" /></div>
          <div class="stack-hero-info">
            <div class="stack-title">
              <h2>{{ t('stackFiles.auto.372923e0') }}</h2>
              <span class="chip" :title="t('stackFiles.auto.0a18ae1a')">yantr-{{ stack.id }}</span>
            </div>
            <p class="stack-hero-desc"> {{ t('stackFiles.auto.5ae79f18') }} <code class="inline-code">.env</code> {{ t('stackFiles.auto.7ff439c5') }} </p>
          </div>
        </div>
        <div class="head-actions">
          <RouterLink :to="`/stacks/${stack.id}`" class="ghost small"> {{ t('stackFiles.auto.b3d9de24') }} </RouterLink>
        </div>
      </header>

      <p v-if="envError" class="banner error-banner">{{ envError }}</p>
      <p v-if="busy === 'stack.get' && !envCompose" class="muted tiny env-loading">
        <LoaderCircle :size="12" class="spin" /> {{ t('stackFiles.auto.1c6ebc3f') }} </p>
      <p v-else-if="!envCompose && !loadAttempted" class="muted tiny">{{ t('stackFiles.auto.4e14f2c0') }}</p>
      <p v-else-if="!envCompose" class="muted tiny"> {{ t('stackFiles.auto.467ba9e4') }} <button type="button" class="ghost small" @click="loadFiles">{{ t('stackFiles.auto.9f5cd8a2') }}</button>
      </p>

      <section v-if="envCompose" class="card env-page">
        <div class="env-section">
          <div class="env-section-head">
            <h3>{{ t('stackFiles.auto.a98ae906') }}</h3>
          </div>
          <ComposeEditor
            v-model="envCompose"
            :rows="16"
            :aria-label="t('stackFiles.auto.a98ae906')"
            :placeholder="t('stackFiles.auto.58c43dac')"
            :validate="validateOnNode"
            @update:model-value="onComposeInput"
          />
        </div>

        <div class="env-section">
          <div class="env-section-head">
            <h3>{{ t('stackFiles.auto.d443a118') }}</h3>
            <div class="env-section-actions">
              <span v-if="envLint.errors" class="ce-status error">
                <CircleAlert :size="11" />
                {{ envLint.errors }} {{ envLint.errors === 1 ? 'error' : 'errors' }}
              </span>
              <span v-else-if="envLint.warnings" class="ce-status warning">
                <TriangleAlert :size="11" />
                {{ envLint.warnings }} {{ envLint.warnings === 1 ? 'warning' : 'warnings' }}
              </span>
            </div>
          </div>
          <div class="env-rows">
            <div v-for="(row, index) in envRows" :key="index" class="env-row">
              <input
                v-model="row.key"
                :class="['mono', { invalid: envIssueRows.has(index) }]"
                placeholder="KEY"
                :aria-label="t('stackFiles.auto.39179cd3')"
                spellcheck="false"
                autocomplete="off"
                @input="onEnvInput"
              />
              <input
                v-model="row.value"
                class="mono"
                :placeholder="t('stackFiles.auto.f32b67c7')"
                :aria-label="t('stackFiles.auto.2e07a2e2')"
                spellcheck="false"
                autocomplete="off"
                @input="onEnvInput"
              />
              <button
                type="button"
                class="icon-btn danger"
                :title="t('stackFiles.auto.52495316')"
                :aria-label="t('stackFiles.auto.52495316')"
                :disabled="!!busy"
                @click="removeEnvRow(index)"
              >
                <Trash2 :size="12" />
              </button>
            </div>
          </div>
          <ul v-if="envLint.issues.length" class="ce-issues env-issues" :aria-label="t('stackFiles.auto.30b22701')">
            <li v-for="(issue, i) in envLint.issues" :key="i">
              <div :class="['ce-issue', issue.severity]">
                <span class="ce-issue-pos">{{ issue.line || '•' }}</span>
                <span class="ce-issue-msg">{{ issue.message }}</span>
              </div>
            </li>
          </ul>
        </div>

        <div class="env-modal-tools">
          <div class="env-tools-left">
            <button type="button" class="ghost small" :disabled="!!busy" @click="addEnvRow">
              <Plus :size="11" /> {{ t('stackFiles.auto.2969ff56') }} </button>
            <button
              type="button"
              class="ghost small"
              :disabled="!!busy || envValidating"
              :aria-expanded="envShowDiff"
              @click="toggleDiff"
            >
              <FileCode2 :size="11" />
              {{ envShowDiff ? t('stackFiles.hideChanges') : t('stackFiles.previewChanges') }}
            </button>
            <span :class="['env-diff-summary', { changed: envDiff.hasChanges }]">
              {{ envDiffLabel }}
            </span>
          </div>
          <span class="muted tiny">{{ t('stackFiles.auto.3b673558') }}</span>
        </div>

        <div v-if="envShowDiff" class="env-diff" :aria-label="t('stackFiles.auto.d2939b6b')">
          <p v-if="!envDiff.hasChanges" class="muted tiny"> {{ t('stackFiles.auto.a6065d07') }} </p>
          <template v-else>
            <p v-if="envConfirming" class="env-confirm-hint"> {{ t('stackFiles.auto.8039e10e') }} </p>
            <div v-if="envDiff.composeAdded || envDiff.composeRemoved" class="env-diff-block">
              <div class="env-diff-title">
                <span>{{ t('stackFiles.auto.a98ae906') }}</span>
                <span class="env-diff-counts">
                  <b class="diff-add-count">+{{ envDiff.composeAdded }}</b>
                  <b class="diff-remove-count">−{{ envDiff.composeRemoved }}</b>
                </span>
              </div>
              <div class="env-diff-code mono">
                <template v-for="(row, i) in envComposeDiff" :key="i">
                  <div v-if="row.type === 'gap'" class="diff-line diff-gap">⋯</div>
                  <div v-else :class="['diff-line', `diff-${row.type}`]">
                    <span class="diff-sign">
                      {{ row.type === 'add' ? '+' : row.type === 'remove' ? '−' : ' ' }}
                    </span>
                    <span class="diff-text">{{ row.text || ' ' }}</span>
                  </div>
                </template>
              </div>
            </div>
            <div v-if="envDiff.env.length" class="env-diff-block">
              <div class="env-diff-title">
                <span>{{ t('stackFiles.auto.d443a118') }}</span>
                <span class="env-diff-counts">{{ envDiff.env.length }} {{ t('stackFiles.auto.37c6c57b') }}</span>
              </div>
              <div class="env-diff-env">
                <div v-for="row in envDiff.env" :key="row.key" class="env-diff-env-row">
                  <span :class="['env-diff-badge', `env-diff-${row.status}`]">
                    {{ row.status === 'added' ? 'added' : row.status === 'removed' ? 'removed' : 'changed' }}
                  </span>
                  <code class="env-diff-key">{{ row.key }}</code>
                  <span v-if="row.status !== 'added'" class="env-diff-before">{{ row.before }}</span>
                  <span v-if="row.status === 'changed'" class="env-diff-arrow">→</span>
                  <span v-if="row.status !== 'removed'" class="env-diff-after">{{ row.after }}</span>
                </div>
              </div>
            </div>
          </template>
        </div>

        <div class="form-actions">
          <RouterLink :to="`/stacks/${stack.id}`" class="ghost small">{{ t('stackFiles.auto.77dfd213') }}</RouterLink>
          <button
            type="button"
            class="primary small"
            :disabled="!!busy || envValidating || !envCompose.trim()"
            @click="saveEnv"
          >
            <LoaderCircle v-if="busy === 'stack.deploy'" :size="11" class="spin" />
            <Save v-else :size="11" />
            {{
              busy === 'stack.deploy'
                ? t('stackFiles.redeploying')
                : envConfirming && envShowDiff && envDiff.hasChanges
                  ? t('stackFiles.confirmRedeploy')
                  : t('stackFiles.saveRedeploy')
            }}
          </button>
        </div>
      </section>
    </div>
  </div>

  <div v-else class="placeholder">
    <div class="tile big"><Server :size="22" /></div>
    <h2>
      {{
        machine
          ? snapshot
            ? t('stackFiles.notFound')
            : t('stackFiles.waitingState')
          : state.machines.length
            ? t('stackFiles.waitingState')
            : t('stackFiles.nodeNotFound')
      }}
    </h2>
    <p class="muted">
      {{
        machine
          ? snapshot
            ? t('stackFiles.removedFromNode')
            : t('stackFiles.openWhenState')
          : t('stackFiles.installFirst')
      }}
    </p>
    <RouterLink to="/nodes" class="ghost small link-button">{{ t('stackFiles.auto.18d7ef2a') }}</RouterLink>
  </div>
</template>
