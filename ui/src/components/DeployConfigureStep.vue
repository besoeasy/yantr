<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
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
  Server,
  SlidersHorizontal,
  TriangleAlert,
} from '@lucide/vue'
import {
  deployDestination,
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
import { loadTemplateContent, templateBySlug } from '../lib/templates.js'
import { lintCompose } from '../lib/compose.js'
import { DEFAULT_EXPIRY_HOURS } from '../lib/expiry.js'
import { templateIcon } from '../lib/templateIcons.js'
import { isOnline, refreshSnapshot, runCommand } from '../composables/useDashboard.js'
import ComposeEditor from './ComposeEditor.vue'
import DeployPortMapping from './DeployPortMapping.vue'
import DeployExpiryPicker from './DeployExpiryPicker.vue'
import EnvSecretsPanel from './EnvSecretsPanel.vue'
import LiveStackOp from './LiveStackOp.vue'

const { t } = useI18n()
const router = useRouter()

const props = defineProps({
  machine: { type: Object, required: true },
  slug: { type: String, required: true },
})

const isBlank = computed(() => props.slug === 'blank')
const template = computed(() => (isBlank.value ? null : templateBySlug(props.slug)))
const missingTemplate = computed(() => !isBlank.value && !template.value)
const online = computed(() => isOnline(props.machine))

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
void initTemplateContent()

const draftKey = envDraftKey(props.machine.id, props.slug)
const envText = ref('')
let draftReady = false
let suppressDraftSave = false

const envGenerators = computed(() => template.value?.envGenerators || {})
const hasEnvGenerators = computed(() => Object.keys(envGenerators.value).length > 0)

loadEnvDraft(draftKey).then(async (text) => {
  suppressDraftSave = true
  if (text) envText.value = text
  else if (hasEnvGenerators.value) regenerateEnv()
  await nextTick()
  suppressDraftSave = false
  draftReady = true
  if (!text && envText.value) void saveEnvDraft(draftKey, envText.value)
})

const deploying = ref(false)
const error = ref('')
const showLog = ref(false)
const attemptAt = ref(0)
const temporary = ref(false)
const expiryHours = ref(DEFAULT_EXPIRY_HOURS)
const portMappingRef = ref(null)

const envValues = computed(() => peekEnv(envText.value))
const envLint = computed(() => lintEnvText(envText.value, { generators: envGenerators.value }))
const composeLint = computed(() => (composeText.value.trim() ? lintCompose(composeText.value) : { errors: 0, warnings: 0, issues: [] }))
const dirty = computed(() => !!baseCompose.value && composeText.value !== baseCompose.value)
const templateTags = computed(() => {
  if (!template.value) return []
  return Array.isArray(template.value.tags) && template.value.tags.length
    ? template.value.tags
    : template.value.tag
      ? [template.value.tag]
      : []
})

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
  <div v-if="missingTemplate" class="card deploy-missing">
    <div class="tile big"><AlertCircle :size="22" /></div>
    <h2>{{ t('deploy.auto.a2d38583') }}</h2>
    <p class="muted">“{{ slug }}{{ t('deploy.auto.0ba7e613') }}</p>
    <RouterLink :to="`/nodes/${machine.id}/deploy`" class="primary small">
      {{ t('deploy.auto.b65c748e') }}
    </RouterLink>
  </div>

  <div v-else class="deploy-studio-wrap">
    <div class="deploy-studio-top">
      <RouterLink :to="`/nodes/${machine.id}/deploy`" class="ghost small">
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

    <div v-else class="deploy-studio">
      <div class="deploy-studio-main">
        <section v-if="template" class="card deploy-hero-card">
          <div class="deploy-template-main">
            <div class="tile big app-hero-tile">
              <component :is="templateIcon(template.icon)" :size="21" />
            </div>
            <div class="deploy-template-info">
              <div class="stack-title">
                <h2>{{ template.name }}</h2>
                <span v-for="tag in templateTags" :key="tag" class="pill">{{ tag }}</span>
                <span class="chip">{{ template.file }}</span>
              </div>
              <p>{{ template.description || template.short_description }}</p>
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
            </div>
          </div>

          <div v-if="template.usecases?.length" class="deploy-usecases">
            <span v-for="uc in template.usecases" :key="uc" class="tpl-usecase">
              <span class="tpl-usecase-dot" aria-hidden="true" />
              {{ uc }}
            </span>
          </div>

          <ul v-if="template.notes?.length" class="notes">
            <li v-for="(note, i) in template.notes" :key="i">{{ note }}</li>
          </ul>
        </section>

        <section v-show="activeTab === 'configure'" class="card deploy-editor">
          <div class="deploy-env-field">
            <div class="deploy-env-head">
              <span class="deploy-env-label">
                {{ t('deploy.auto.d443a118') }}
                {{ hasEnvGenerators ? t('deploy.configure.envGenerated') : t('deploy.configure.envOptional') }}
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
            <div class="deploy-env-box">
              <textarea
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
        </section>

        <section v-show="activeTab === 'yaml'" class="card deploy-editor">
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
            <button
              v-if="dirty"
              type="button"
              class="ghost small"
              :disabled="deploying"
              @click="resetTemplate"
            >
              <Check :size="12" />
              {{ t('deploy.auto.3f259ade') }}
            </button>
          </div>
          <ComposeEditor
            v-model="composeText"
            :rows="18"
            :validate="validateOnNode"
            placeholder="x-yantr:&#10;  name: &quot;demo&quot;&#10;  ports:&#10;    - {port: 3000, protocol: HTTP, show: true, label: &quot;Web UI&quot;, service: web}&#10;services:&#10;  web:&#10;    image: nginx:alpine&#10;    ports:&#10;      - &quot;8080:3000&quot;"
          />
        </section>

        <LiveStackOp
          v-if="showLog"
          :machine="machine"
          :since="attemptAt"
          :waiting="t('deploy.configure.waiting')"
          @hide="showLog = false"
        />
      </div>

      <aside class="deploy-studio-rail">
        <div class="card deploy-rail-card">
          <div class="deploy-rail-node">
            <span class="tile"><Server :size="14" /></span>
            <div class="deploy-rail-node-copy">
              <strong>{{ machine.name }}</strong>
              <span :class="['status', { off: !online }]">
                <span :class="online ? 'dot-live' : 'dot-idle'" />
                {{ online ? t('nodes.online') : t('nodes.offline') }}
              </span>
            </div>
          </div>

          <div class="settings-divider" />

          <DeployPortMapping
            ref="portMappingRef"
            :machine="machine"
            :compose-text="composeText"
          />

          <DeployExpiryPicker
            v-model:enabled="temporary"
            v-model:hours="expiryHours"
          />

          <div class="settings-divider" />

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

          <button
            type="button"
            class="primary deploy-rail-submit"
            :disabled="deploying || !composeText.trim()"
            @click="deployStack"
          >
            <RefreshCw v-if="deploying" :size="13" class="spin" />
            <Play v-else :size="13" />
            {{ deploying ? t('deploy.configure.deploying') : t('deploy.configure.deployStack') }}
          </button>

          <button
            v-if="dirty"
            type="button"
            class="ghost small deploy-rail-reset"
            :disabled="deploying"
            @click="resetTemplate"
          >
            {{ t('deploy.auto.3f259ade') }}
          </button>
        </div>
      </aside>
    </div>
  </div>
</template>
