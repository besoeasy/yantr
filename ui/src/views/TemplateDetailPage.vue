<script setup>
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Check, ExternalLink, Play, Plus, Server } from '@lucide/vue'
import { loadTemplates, templateBySlug } from '../lib/templates.js'
import { monogramFor, tileClassForTags } from '../lib/templateTiles.js'
import { useTemplateTarget } from '../composables/useTemplateTarget.js'
import { nodeDeployPath, templatesPath } from '../lib/routes.js'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { onlineNodes, targetNode, targetNodeId, installedIds } = useTemplateTarget()

const loading = ref(true)
const slug = computed(() => String(route.params.slug || ''))
const entry = computed(() => templateBySlug(slug.value))

const isInstalled = computed(() => {
  const item = entry.value
  if (!item) return false
  const itemSlug = String(item.slug || '').toLowerCase()
  const name = String(item.name || '').toLowerCase()
  if (!installedIds.value.size) return false
  if (installedIds.value.has(itemSlug) || installedIds.value.has(name)) return true
  for (const id of installedIds.value) {
    if (itemSlug && id.startsWith(`${itemSlug}-`)) return true
  }
  return false
})

function deploy() {
  const machine = targetNode.value
  if (!machine || !entry.value?.slug) return
  void router.push(nodeDeployPath(machine.id, entry.value.slug))
}

onMounted(async () => {
  await loadTemplates()
  loading.value = false
})
</script>

<template>
  <div class="page template-detail-page">
    <RouterLink :to="templatesPath()" class="ghost small link-button template-detail-back">
      <ArrowLeft :size="12" />
      {{ t('deploy.auto.b1b0b93a') }}
    </RouterLink>

    <p v-if="loading && !entry" class="muted">{{ t('inspect.auto.33ce4174') }}</p>

    <div v-else-if="!entry" class="card empty-card">
      <Server :size="18" />
      <p class="muted">{{ t('deploy.auto.a2d38583') }}: {{ slug }}</p>
      <RouterLink :to="templatesPath()" class="ghost small link-button">
        {{ t('deploy.auto.b1b0b93a') }}
      </RouterLink>
    </div>

    <template v-else>
      <header class="template-detail-head">
        <span :class="['tpl-tile tpl-tile-lg', tileClassForTags(entry.tags)]" aria-hidden="true">
          {{ monogramFor(entry.name) }}
        </span>
        <div class="template-detail-title">
          <h2>{{ entry.name }}</h2>
          <div class="template-detail-pills">
            <span v-for="tag in entry.tags" :key="tag" class="pill">{{ tag }}</span>
            <span v-if="isInstalled" class="pill ok">
              <Check :size="9" />
              {{ t('templates.installed') }}
            </span>
          </div>
        </div>
      </header>

      <div v-if="!targetNode" class="card templates-empty-node">
        <div class="templates-empty-main">
          <span class="tile big"><Server :size="20" /></span>
          <div>
            <h3>{{ t('templates.emptyTitle') }}</h3>
            <p class="muted">{{ t('templates.emptyCopy') }}</p>
          </div>
        </div>
        <div class="head-actions">
          <RouterLink to="/nodes" class="ghost small link-button">
            {{ t('templates.goNodes') }}
          </RouterLink>
          <RouterLink to="/nodes/add" class="primary small link-button">
            <Plus :size="12" />
            {{ t('templates.addNode') }}
          </RouterLink>
        </div>
      </div>

      <div class="template-detail-grid">
        <div class="template-detail-main">
          <section v-if="entry.description || entry.short_description" class="card template-detail-card">
            <p class="template-detail-desc">{{ entry.description || entry.short_description }}</p>
          </section>

          <section v-if="entry.services?.length" class="card template-detail-card">
            <h3>{{ t('inspect.auto.5823449e') }}</h3>
            <ul class="template-detail-services">
              <li v-for="svc in entry.services" :key="svc.name">
                <span class="mono template-detail-svc-name">{{ svc.name }}</span>
                <span v-if="svc.image" class="mono muted template-detail-svc-img">{{ svc.image }}</span>
              </li>
            </ul>
          </section>

          <section v-if="entry.ports?.length" class="card template-detail-card">
            <h3>{{ t('inspect.auto.16c2eb4d') }}</h3>
            <div class="template-detail-ports">
              <span v-for="port in entry.ports" :key="port" class="chip mono">{{ port }}</span>
            </div>
          </section>

          <section v-if="entry.notes?.length" class="card template-detail-card">
            <h3>{{ t('templates.notesLabel') }}</h3>
            <ul class="template-detail-notes muted">
              <li v-for="(note, idx) in entry.notes" :key="idx">{{ note }}</li>
            </ul>
          </section>
        </div>

        <aside class="card template-detail-deploy">
          <label v-if="onlineNodes.length" class="templates-target" :title="t('templates.targetNodeHint')">
            <span class="dot-live" aria-hidden="true" />
            <span class="templates-target-label">{{ t('templates.targetNode') }}</span>
            <select v-model="targetNodeId" :aria-label="t('templates.targetNode')">
              <option v-for="machine in onlineNodes" :key="machine.id" :value="machine.id">
                {{ machine.name }}
              </option>
            </select>
          </label>
          <span v-else class="templates-target templates-target-empty">
            <span class="dot-idle" aria-hidden="true" />
            {{ t('templates.noOnlineNodes') }}
          </span>
          <button type="button" class="primary template-detail-deploy-btn" :disabled="!targetNode" @click="deploy">
            <Play :size="12" />
            {{ t('templates.deploy') }}
          </button>
          <span v-if="isInstalled" class="pill ok template-detail-installed-pill">
            <Check :size="9" />
            {{ t('templates.installed') }}
          </span>
          <a
            v-if="entry.website"
            class="template-detail-site mono"
            :href="entry.website"
            target="_blank"
            rel="noopener noreferrer"
          >
            <ExternalLink :size="11" />
            <span>{{ entry.website }}</span>
          </a>
        </aside>
      </div>
    </template>
  </div>
</template>
