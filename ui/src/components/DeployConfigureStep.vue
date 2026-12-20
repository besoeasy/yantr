<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { nodeDeployPath } from '../lib/routes.js'
import {
  AlertCircle,
  ArrowLeft,
  Check,
  CircleAlert,
  ExternalLink,
  FileCode2,
  LoaderCircle,
  Play,
  RefreshCw,
  SlidersHorizontal,
  TriangleAlert,
} from '@lucide/vue'
import {
  deployDestination,
  ensureEnvPlaceholders,
  envDraftKey,
  generateEnv,
  generateSecret,
  lintEnvText,
  loadEnvDraft,
  mergeEnvText,
  parseEnv,
  peekEnv,
  saveEnvDraft,
} from '../lib/deploy.js'
import { loadTemplateContent, loadTemplates, templateBySlug } from '../lib/templates.js'
import { lintCompose, requiredEnvVars } from '../lib/compose.js'
import { DEFAULT_EXPIRY_HOURS } from '../lib/expiry.js'
import { refreshSnapshot, runCommand } from '../composables/useDashboard.js'
import ComposeEditor from './ComposeEditor.vue'
import DeployPortMapping from './DeployPortMapping.vue'
import DeployExpiryPicker from './DeployExpiryPicker.vue'
import EnvSecretsPanel from './EnvSecretsPanel.vue'
import RequiredEnvPanel from './RequiredEnvPanel.vue'
import LiveStackOp from './LiveStackOp.vue'

const { t } = useI18n()
const router = useRouter()

const props = defineProps({
  machine: { type: Object, required: true },
  slug: { type: String, required: true },
})

const isBlank = computed(() => props.slug === 'blank')
const template = computed(() => (isBlank.value ? null : templateBySlug(props.slug)))
const loadingCatalog = ref(!isBlank.value && !template.value)
const missingTemplate = computed(() => !isBlank.value && !loadingCatalog.value && !template.value)

const activeTab = ref(isBlank.value ? 'yaml' : 'configure')
const baseCompose = ref('')
const composeText = ref('')
const loadingTemplate = ref(false)
const loadError = ref('')

async function initTemplateContent() {
  if (isBlank.value || !template.value) return
  loadingTemplate.value = true
  loadError.value = ''
  try {
    const content = template.value.content || (await loadTemplateContent(template.value))
    baseCompose.value = content
    composeText.value = content
  } catch (err) {
    loadError.value = err?.message || String(err)
  } finally {
    loadingTemplate.value = false
  }
}
const draftKey = envDraftKey(props.machine.id, props.slug)
const envText = ref('')
const envTextareaRef = ref(null)
let draftReady = false
let suppressDraftSave = false

const envGenerators = computed(() => template.value?.envGenerators || {})
const hasEnvGenerators = computed(() => Object.keys(envGenerators.value).length > 0)
const requiredManualEnv = computed(() =>
  requiredEnvVars(composeText.value, { generators: envGenerators.value }),
)
const hasRequiredEnv = computed(() => requiredManualEnv.value.length > 0)
const envLabelSuffix = computed(() => {
  if (hasEnvGenerators.value && hasRequiredEnv.value) return t('deploy.configure.envGeneratedAndRequired')
  if (hasEnvGenerators.value) return t('deploy.configure.envGenerated')
  if (hasRequiredEnv.value) return t('deploy.configure.envRequired')
  return t('deploy.configure.envOptional')
})

async function initDeploy() {
  if (loadingCatalog.value) {
    try {
      await loadTemplates()
    } finally {
      loadingCatalog.value = false
    }
  }
  const [, text] = await Promise.all([
    isBlank.value || !template.value ? Promise.resolve() : initTemplateContent(),
    loadEnvDraft(draftKey),
  ])
  suppressDraftSave = true
  if (text) {
    envText.value = text
  } else {
    let initial = ''
    if (hasEnvGenerators.value) initial = mergeEnvText(initial, generateEnv(envGenerators.value))
    if (hasRequiredEnv.value) initial = ensureEnvPlaceholders(initial, requiredManualEnv.value)
    if (initial) envText.value = initial
  }
  await nextTick()
  suppressDraftSave = false
  draftReady = true
  if (!text && envText.value && hasEnvGenerators.value) void saveEnvDraft(draftKey, envText.value)
}
void initDeploy()

const deploying = ref(false)
const error = ref('')
const showLog = ref(false)
const attemptAt = ref(0)
const temporary = ref(false)
const expiryHours = ref(DEFAULT_EXPIRY_HOURS)
const portMappingRef = ref(null)

const envValues = computed(() => peekEnv(envText.value))
const envLint = computed(() =>
  lintEnvText(envText.value, {
    generators: envGenerators.value,
    required: requiredManualEnv.value,
  }),
)
const composeLint = computed(() => (composeText.value.trim() ? lintCompose(composeText.value) : { errors: 0, warnings: 0, issues: [] }))
const dirty = computed(() => !!baseCompose.value && composeText.value !== baseCompose.value)
const templateTags = computed(() => (Array.isArray(template.value?.tags) ? template.value.tags : []))

watch(envText, (text) => {
  if (draftReady && !suppressDraftSave) void saveEnvDraft(draftKey, text)
})

async function validateOnNode(compose) {
  const res = await runCommand(props.machine, 'stack.validate', { compose }, { timeoutMs: 20000 })
  error.value = ''
  return res || {}
}

function regenerateEnv() {
  envText.value = mergeEnvText(envText.value, generateEnv(envGenerators.value))
}

function regenerateSecret(name) {
  const rule = envGenerators.value[name]
  if (!rule) return
  envText.value = mergeEnvText(envText.value, { [name]: generateSecret(rule) })
}

function focusEnvVar(name) {
  envText.value = ensureEnvPlaceholders(envText.value, [name])
  nextTick(() => {
    const el = envTextareaRef.value
    if (!el) return
    el.focus()
    const match = envText.value.match(new RegExp(`^${name}=`, 'm'))
    if (match && match.index != null) {
      const pos = match.index + match[0].length
      el.setSelectionRange(pos, pos)
    }
  })
}

function resetTemplate() {
  if (baseCompose.value) composeText.value = baseCompose.value
  portMappingRef.value?.reset?.()
}

async function deployStack() {
  if (!composeText.value.trim()) {
    error.value = t('deploy.configure.needCompose')
    activeTab.value = 'yaml'
    return
  }
  const lint = lintCompose(composeText.value)
  if (lint.errors > 0) {
    const first = lint.issues.find((issue) => issue.severity === 'error')
    error.value = t('deploy.configure.lineError', { line: first.line, message: first.message })
    activeTab.value = 'yaml'
    return
  }
  if (envLint.value.errors > 0) {
    const first = envLint.value.issues.find((issue) => issue.severity === 'error')
    error.value = t('deploy.configure.envLineError', { line: first.line, message: first.message })
    activeTab.value = 'configure'
    return
  }
  const portError = portMappingRef.value?.validate?.() || ''
  if (portError) {
    error.value = portError
    return
  }
  deploying.value = true
  error.value = ''
  showLog.value = true
  attemptAt.value = Math.floor(Date.now() / 1000)
  try {
    const env = parseEnv(envText.value)
    const args = { compose: composeText.value, env }
    if (temporary.value) args.expires_in = expiryHours.value
    const overrides = portMappingRef.value?.overrides?.() || []
    if (overrides.length) args.port_overrides = overrides
    const info = await runCommand(props.machine, 'stack.deploy', args, { timeoutMs: 15 * 60 * 1000 })
    try {
      await refreshSnapshot(props.machine)
    } catch {
      // Snapshot poll will catch up later.
    }
    void saveEnvDraft(draftKey, '')
    await router.push(deployDestination(props.machine.id, info))
  } catch (err) {
    error.value = err?.message || String(err)
  } finally {
    deploying.value = false
  }
}
</script>

<template>
  <div v-if="loadingCatalog" class="card deploy-loading">
    <LoaderCircle :size="16" class="spin" />
    <span class="muted">{{ t('deploy.configure.waiting') }}</span>
  </div>

  <div v-else-if="missingTemplate" class="card deploy-missing">
    <div class="tile big"><AlertCircle :size="22" /></div>
    <h2>{{ t('deploy.auto.a2d38583') }}</h2>
    <p class="muted">“{{ slug }}{{ t('deploy.auto.0ba7e613') }}</p>
    <RouterLink :to="nodeDeployPath(machine.id)" class="primary small">
      {{ t('deploy.auto.b65c748e') }}
    </RouterLink>
  </div>

  <div v-else class="deploy-studio-wrap">
    <div class="deploy-studio-top">
      <RouterLink :to="nodeDeployPath(machine.id)" class="ghost small">
        <ArrowLeft :size="12" />
        {{ t('deploy.auto.19b4d546') }}
      </RouterLink>
      <div class="mv-seg mv-seg-mini" role="tablist">
        <button
          type="button"
          role="tab"
          :aria-selected="activeTab === 'configure'"
          :class="{ active: activeTab === 'configure' }"
          @click="activeTab = 'configure'"
        >
          <SlidersHorizontal :size="11" />
          {{ t('deployPage.auto.8a7f0cee') }}
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="activeTab === 'yaml'"
          :class="{ active: activeTab === 'yaml' }"
          @click="activeTab = 'yaml'"
        >
          <FileCode2 :size="11" />
          YAML
          <span v-if="composeLint.errors" class="mv-seg-count err">{{ composeLint.errors }}</span>
        </button>
      </div>
    </div>

    <p v-if="loadError" class="banner error-banner">{{ loadError }}</p>
    <p v-if="error" class="banner error-banner">{{ error }}</p>

    <div v-if="loadingTemplate" class="card deploy-loading">
      <LoaderCircle :size="16" class="spin" />
      <span class="muted">{{ t('deploy.configure.waiting') }}</span>
    </div>

    <div v-else class="deploy-single">
      <div class="card deploy-sheet">
        <header v-if="template" class="deploy-sheet-head">
          <div class="stack-title">
            <h2>{{ template.name }}</h2>
            <span v-for="tag in templateTags" :key="tag" class="pill">{{ tag }}</span>
            <span class="chip">{{ template.file }}</span>
          </div>
          <p class="muted">{{ template.description || template.short_description }}</p>
          <a
            v-if="template.website"
            class="stack-link"
            :href="template.website"
            target="_blank"
            rel="noopener noreferrer"
          >
            {{ template.website }}
            <ExternalLink :size="10" />
          </a>
          <ul v-if="template.notes?.length" class="notes">
            <li v-for="(note, i) in template.notes" :key="i">{{ note }}</li>
          </ul>
        </header>

        <div v-show="activeTab === 'configure'" class="deploy-sheet-section">
          <DeployPortMapping
            ref="portMappingRef"
            :machine="machine"
            :compose-text="composeText"
          />

          <DeployExpiryPicker
            v-model:enabled="temporary"
            v-model:hours="expiryHours"
          />
        </div>

        <div v-show="activeTab === 'yaml'" class="deploy-sheet-section">
          <div class="deploy-head">
            <div>
              <strong>{{ template ? t('deploy.configure.composeAndEnv') : t('deploy.configure.customCompose') }}</strong>
              <p class="muted tiny">
                {{ t('deploy.auto.ffe55230') }}
                <code class="inline-code">x-yantr</code>
                {{ t('deploy.auto.651b276b') }}
                <code class="inline-code">x-yantr.name</code>
                {{ t('deploy.auto.a4839167') }}
              </p>
            </div>
          </div>
          <ComposeEditor
            v-model="composeText"
            :rows="18"
            :validate="validateOnNode"
            placeholder="x-yantr:&#10;  name: &quot;demo&quot;&#10;  ports:&#10;    - {port: 3000, protocol: HTTP, show: true, label: &quot;Web UI&quot;, service: web}&#10;services:&#10;  web:&#10;    image: nginx:alpine&#10;    ports:&#10;      - &quot;8080:3000&quot;"
          />
        </div>

        <div class="deploy-sheet-section deploy-sheet-divider">
          <div class="deploy-env-field">
            <div class="deploy-env-head">
              <span class="deploy-env-label">
                {{ t('deploy.auto.d443a118') }}
                {{ envLabelSuffix }}
                <span v-if="envLint.errors" class="ce-status error">
                  <CircleAlert :size="11" />
                  {{ t('compose.errorCount', { count: envLint.errors }, envLint.errors) }}
                </span>
                <span v-else-if="envLint.warnings" class="ce-status warning">
                  <TriangleAlert :size="11" />
                  {{ t('compose.warningCount', { count: envLint.warnings }, envLint.warnings) }}
                </span>
              </span>
            </div>
            <EnvSecretsPanel
              v-if="hasEnvGenerators"
              :generators="envGenerators"
              :values="envValues"
              @regenerate="regenerateSecret"
              @regenerate-all="regenerateEnv"
            />
            <RequiredEnvPanel
              v-if="hasRequiredEnv"
              :names="requiredManualEnv"
              :values="envValues"
              @select="focusEnvVar"
            />
            <div class="deploy-env-box">
              <textarea
                ref="envTextareaRef"
                v-model="envText"
                class="mono"
                rows="4"
                spellcheck="false"
                :placeholder="t('deploy.auto.382c68f2')"
              />
              <ul v-if="envLint.issues.length" class="ce-issues" :aria-label="t('deploy.auto.30b22701')">
                <li v-for="(issue, i) in envLint.issues" :key="i">
                  <div :class="['ce-issue', issue.severity]">
                    <span class="ce-issue-pos">{{ issue.line || '•' }}</span>
                    <span class="ce-issue-msg">{{ issue.message }}</span>
                  </div>
                </li>
              </ul>
            </div>
          </div>
        </div>

        <footer class="deploy-sheet-foot">
          <div class="deploy-rail-checks">
            <span :class="['deploy-check', composeLint.errors ? 'err' : 'ok']">
              <CircleAlert v-if="composeLint.errors" :size="12" />
              <Check v-else :size="12" />
              YAML
              <strong v-if="composeLint.errors">{{ composeLint.errors }}</strong>
            </span>
            <span :class="['deploy-check', envLint.errors ? 'err' : envLint.warnings ? 'warn' : 'ok']">
              <CircleAlert v-if="envLint.errors" :size="12" />
              <TriangleAlert v-else-if="envLint.warnings" :size="12" />
              <Check v-else :size="12" />
              ENV
              <strong v-if="envLint.errors || envLint.warnings">{{ envLint.errors || envLint.warnings }}</strong>
            </span>
          </div>

          <div class="deploy-sheet-actions">
            <button
              v-if="dirty"
              type="button"
              class="ghost small"
              :disabled="deploying"
              @click="resetTemplate"
            >
              {{ t('deploy.auto.3f259ade') }}
            </button>
            <button
              type="button"
              class="primary"
              :disabled="deploying || !composeText.trim()"
              @click="deployStack"
            >
              <RefreshCw v-if="deploying" :size="13" class="spin" />
              <Play v-else :size="13" />
              {{ deploying ? t('deploy.configure.deploying') : t('deploy.configure.deployStack') }}
            </button>
          </div>
        </footer>
      </div>

      <LiveStackOp
        v-if="showLog"
        :machine="machine"
        :since="attemptAt"
        :waiting="t('deploy.configure.waiting')"
        @hide="showLog = false"
      />
    </div>
  </div>
</template>
