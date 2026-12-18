<script setup>
import { useI18n } from 'vue-i18n'
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import {
  AlertCircle,
  Check,
  CircleAlert,
  ExternalLink,
  Play,
  RefreshCw,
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
import { templateBySlug } from '../lib/templates.js'
import { lintCompose } from '../lib/compose.js'
import { DEFAULT_EXPIRY_HOURS } from '../lib/expiry.js'
import ComposeEditor from './ComposeEditor.vue'
import DeployPortMapping from './DeployPortMapping.vue'
import DeployExpiryPicker from './DeployExpiryPicker.vue'
import EnvSecretsPanel from './EnvSecretsPanel.vue'
import { templateIcon } from '../lib/templateIcons.js'
import LiveStackOp from './LiveStackOp.vue'
import { refreshSnapshot, runCommand } from '../composables/useDashboard.js'
const { t } = useI18n()

const props = defineProps({
  machine: { type: Object, required: true },
  slug: { type: String, required: true },
})

const router = useRouter()
const isBlank = computed(() => props.slug === 'blank')
const template = computed(() => (isBlank.value ? null : templateBySlug(props.slug)))
const missingTemplate = computed(() => !isBlank.value && !template.value)
const composeText = ref(template.value?.content || '')
// A draft keeps the generated secrets stable across navigation; rotating them
// just because the user went back to the catalog and returned would be a trap.
const draftKey = envDraftKey(props.machine.id, props.slug)
const envText = ref('')
let draftReady = false
let suppressDraftSave = false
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
// Seconds; the log card ignores anything the node still reports from an
// earlier operation, so a new deploy never shows stale output.
const attemptAt = ref(0)

const temporary = ref(false)
const expiryHours = ref(DEFAULT_EXPIRY_HOURS)
const portMappingRef = ref(null)

const envGenerators = computed(() => template.value?.envGenerators || {})
const hasEnvGenerators = computed(() => Object.keys(envGenerators.value).length > 0)

const envValues = computed(() => peekEnv(envText.value))

const envLint = computed(() =>
  lintEnvText(envText.value, { generators: envGenerators.value }),
)

watch(envText, (text) => {
  if (draftReady && !suppressDraftSave) void saveEnvDraft(draftKey, text)
})

async function validateOnNode(compose) {
  const res = await runCommand(props.machine, 'stack.validate', { compose }, { timeoutMs: 20000 })
  error.value = ''
  return res || {}
}

const dirty = computed(
  () => !!template.value && composeText.value !== template.value.content,
)

function regenerateEnv() {
  envText.value = mergeEnvText(envText.value, generateEnv(envGenerators.value))
}

function regenerateSecret(name) {
  const rule = envGenerators.value[name]
  if (!rule) return
  envText.value = mergeEnvText(envText.value, { [name]: generateSecret(rule) })
}

function resetTemplate() {
  if (template.value) composeText.value = template.value.content
  portMappingRef.value?.reset?.()
}

async function deployStack() {
  if (!composeText.value.trim()) {
    error.value = t('deploy.configure.needCompose')
    return
  }
  const lint = lintCompose(composeText.value)
  if (lint.errors > 0) {
    const first = lint.issues.find((issue) => issue.severity === 'error')
    error.value = t('deploy.configure.lineError', { line: first.line, message: first.message })
    return
  }
  if (envLint.value.errors > 0) {
    const first = envLint.value.issues.find((issue) => issue.severity === 'error')
    error.value = t('deploy.configure.envLineError', { line: first.line, message: first.message })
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
    const info = await runCommand(
      props.machine,
      'stack.deploy',
      args,
      { timeoutMs: 15 * 60 * 1000 },
    )
    try {
      await refreshSnapshot(props.machine)
    } catch {
      // The deploy succeeded; a later state poll can fill in the snapshot.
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
    <p class="muted">
      “{{ slug }}{{ t('deploy.auto.0ba7e613') }} </p>
    <RouterLink :to="`/nodes/${machine.id}/deploy`" class="primary small"> {{ t('deploy.auto.b65c748e') }} </RouterLink>
  </div>

  <div v-else class="deploy-config">
    <section v-if="template" class="card deploy-template-card">
      <div class="deploy-template-main">
        <div class="tile big">
          <component :is="templateIcon(template.icon)" :size="20" />
        </div>
        <div class="deploy-template-info">
          <div class="stack-title">
            <strong>{{ template.name }}</strong>
            <span class="pill">{{ template.tag }}</span>
            <span class="chip">{{ template.file }}</span>
          </div>
          <p>{{ template.description }}</p>
          <div class="stack-ports">
            <span v-for="port in template.ports" :key="port" class="chip">{{ port }}</span>
          </div>
          <ul v-if="template.notes?.length" class="notes">
            <li v-for="(note, i) in template.notes" :key="i">{{ note }}</li>
          </ul>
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
      <RouterLink :to="`/nodes/${machine.id}/deploy`" class="ghost small"> {{ t('deploy.auto.19b4d546') }} </RouterLink>
    </section>

    <p v-if="error" class="banner error-banner">{{ error }}</p>

    <section class="card deploy-editor">
      <div class="deploy-head">
        <div>
          <strong>{{ template ? t('deploy.configure.composeAndEnv') : t('deploy.configure.customCompose') }}</strong>
          <p class="muted tiny"> {{ t('deploy.auto.ffe55230') }} <code class="inline-code">x-yantr</code> {{ t('deploy.auto.651b276b') }} <code class="inline-code">x-yantr.name</code> {{ t('deploy.auto.a4839167') }} </p>
        </div>
      </div>

      <div class="deploy-field">
        <span>{{ t('deploy.auto.a98ae906') }}</span>
        <ComposeEditor
          v-model="composeText"
          :rows="16"
          :validate="validateOnNode"
          placeholder="x-yantr:&#10;  name: &quot;demo&quot;&#10;  ports:&#10;    - {port: 3000, protocol: HTTP, show: true, label: &quot;Web UI&quot;, service: web}&#10;services:&#10;  web:&#10;    image: nginx:alpine&#10;    ports:&#10;      - &quot;8080:3000&quot;"
        />
      </div>
      <div class="deploy-env-field">
        <div class="deploy-env-head">
          <span class="deploy-env-label"> {{ t('deploy.auto.d443a118') }} {{ hasEnvGenerators ? t('deploy.configure.envGenerated') : t('deploy.configure.envOptional') }}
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
            rows="3"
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

      <DeployPortMapping
        ref="portMappingRef"
        :machine="machine"
        :compose-text="composeText"
      />

      <DeployExpiryPicker
        v-model:enabled="temporary"
        v-model:hours="expiryHours"
      />

      <div class="form-actions deploy-form-actions">
        <RouterLink :to="`/nodes/${machine.id}/deploy`" class="ghost small"> {{ t('deploy.auto.b1b0b93a') }} </RouterLink>
        <button
          v-if="dirty"
          type="button"
          class="ghost small"
          :disabled="deploying"
          @click="resetTemplate"
        >
          <Check :size="12" /> {{ t('deploy.auto.3f259ade') }} </button>
        <button
          type="button"
          class="primary small"
          :disabled="deploying || !composeText.trim()"
          @click="deployStack"
        >
          <RefreshCw v-if="deploying" :size="12" class="spin" />
          <Play v-else :size="12" />
          {{ deploying ? t('deploy.configure.deploying') : t('deploy.configure.deployStack') }}
        </button>
      </div>
    </section>

    <LiveStackOp
      v-if="showLog"
      :machine="machine"
      :since="attemptAt"
      :waiting="t('deploy.configure.waiting')"
      @hide="showLog = false"
    />
  </div>
</template>
