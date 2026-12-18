<script setup>
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Server } from '@lucide/vue'
import DeployConfigureStep from '../components/DeployConfigureStep.vue'
import DeployTemplateStep from '../components/DeployTemplateStep.vue'
import { state } from '../composables/useDashboard.js'

const { t } = useI18n()
const route = useRoute()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const slug = computed(() => {
  const value = route.params.slug
  return Array.isArray(value) ? value[0] || '' : value || ''
})
const configure = computed(() => !!slug.value)
</script>

<template>
  <div v-if="machine" class="node-tab deploy-page">
    <DeployTemplateStep v-if="!configure" :machine="machine" />
    <DeployConfigureStep v-else :key="slug" :machine="machine" :slug="slug" />
  </div>

  <div v-else class="placeholder">
    <div class="tile big"><Server :size="22" /></div>
    <h2>{{ t('deployPage.auto.a359e3d3') }}</h2>
    <p class="muted">{{ t('deployPage.auto.dcccf32b') }}</p>
    <RouterLink to="/nodes" class="ghost small link-button">{{ t('deployPage.auto.18d7ef2a') }}</RouterLink>
  </div>
</template>
