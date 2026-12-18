<script setup>
import { useI18n } from 'vue-i18n'
import { computed, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { Check, ChevronRight, LayoutTemplate, Server } from '@lucide/vue'
import DeployConfigureStep from '../components/DeployConfigureStep.vue'
import DeployTemplateStep from '../components/DeployTemplateStep.vue'
import { templateBySlug } from '../lib/templates.js'
import { fingerprint, isOnline, state } from '../composables/useDashboard.js'
const { t } = useI18n()

const route = useRoute()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const online = computed(() => (machine.value ? isOnline(machine.value) : false))
const slug = computed(() => {
  const value = route.params.slug
  return Array.isArray(value) ? value[0] || '' : value || ''
})
const configure = computed(() => !!slug.value)
const template = computed(() =>
  slug.value && slug.value !== 'blank' ? templateBySlug(slug.value) : null,
)
const pageTitle = computed(() => {
  if (!configure.value) return t('deployPage.titleStack')
  if (template.value) return t('deployPage.titleTemplate', { name: template.value.name })
  return slug.value === 'blank' ? t('deployPage.titleCustom') : t('deployPage.titleMissing')
})

watch(
  machine,
  (m) => {
    if (m) state.selectedId = m.id
  },
  { immediate: true },
)

watch(
  [machine, pageTitle],
  ([m, title]) => {
    if (m) document.title = `${title} · yantr`
  },
  { immediate: true },
)

</script>

<template>
  <div v-if="machine" class="page deploy-page">
    <div class="crumb">
      <RouterLink to="/nodes">{{ t('deployPage.auto.9e325452') }}</RouterLink>
      <ChevronRight :size="11" />
      <RouterLink :to="`/nodes/${machine.id}`">{{ machine.name }}</RouterLink>
      <ChevronRight :size="11" />
      <b>{{ pageTitle }}</b>
    </div>

    <header class="deploy-page-head">
      <div class="deploy-page-title">
        <div class="tile big"><LayoutTemplate :size="21" /></div>
        <div>
          <h2>{{ t('deployPage.auto.6a1e5504') }}</h2>
          <div class="sub">
            <span :class="['status', { off: !online }]">
              <span :class="online ? 'dot-live' : 'dot-idle'" />
              {{ online ? t('deployPage.online') : t('deployPage.offline') }}
            </span>
            <span>{{ machine.name }} · {{ fingerprint(machine.publicKey) }}</span>
          </div>
        </div>
      </div>
      <RouterLink :to="`/nodes/${machine.id}`" class="ghost small"> {{ t('deployPage.auto.6c2298ec') }} </RouterLink>
    </header>

    <nav class="deploy-steps" :aria-label="t('deployPage.auto.5d54d47d')">
      <RouterLink
        v-if="configure"
        :to="`/nodes/${machine.id}/deploy`"
        class="deploy-step done"
      >
        <span class="deploy-step-n"><Check :size="11" /></span> {{ t('deployPage.auto.736c02c4') }} </RouterLink>
      <span v-else class="deploy-step active">
        <span class="deploy-step-n">1</span> {{ t('deployPage.auto.736c02c4') }} </span>
      <ChevronRight :size="12" class="deploy-step-sep" />
      <span :class="['deploy-step', { active: configure }]">
        <span class="deploy-step-n">2</span> {{ t('deployPage.auto.8a7f0cee') }} </span>
    </nav>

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
