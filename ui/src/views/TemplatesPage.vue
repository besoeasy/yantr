<script setup>
import { RouterLink, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Plus, Server } from '@lucide/vue'
import { useTemplateTarget } from '../composables/useTemplateTarget.js'
import { nodeDeployPath, templatePath } from '../lib/routes.js'
import TemplateCatalog from '../components/TemplateCatalog.vue'

const { t } = useI18n()
const router = useRouter()
const { onlineNodes, targetNode, targetNodeId, installedIds } = useTemplateTarget()

function chooseTemplate(item) {
  const machine = targetNode.value
  if (!machine || !item?.slug) return
  void router.push(nodeDeployPath(machine.id, item.slug))
}

function openTemplate(item) {
  if (!item?.slug) return
  void router.push(templatePath(item.slug))
}

function chooseCustom() {
  const machine = targetNode.value
  if (!machine) return
  void router.push(nodeDeployPath(machine.id, 'blank'))
}
</script>

<template>
  <div class="page templates-page">
    <header class="templates-hero">
      <div>
        <h2>{{ t('templates.title') }}</h2>
        <p class="templates-sub">{{ t('templates.subtitle') }}</p>
      </div>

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

    <TemplateCatalog
      :installed-ids="installedIds"
      :disabled="!targetNode"
      show-custom
      @select="chooseTemplate"
      @open="openTemplate"
      @custom="chooseCustom"
    />
  </div>
</template>
