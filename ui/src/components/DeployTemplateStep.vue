<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import TemplateCatalog from './TemplateCatalog.vue'
import { nodeDeployPath } from '../lib/routes.js'
import { state } from '../composables/useDashboard.js'

const { t } = useI18n()
const router = useRouter()

const props = defineProps({
  machine: { type: Object, required: true },
})

const installedIds = computed(() => {
  const snap = state.snapshots[props.machine.publicKey]
  const set = new Set()
  for (const stack of snap?.stacks || []) {
    const id = String(stack?.id || '').toLowerCase()
    const name = String(stack?.metadata?.name || '').toLowerCase()
    if (id) set.add(id)
    if (name) set.add(name)
  }
  return set
})

function startBlank() {
  router.push(nodeDeployPath(props.machine.id, 'blank'))
}

function chooseTemplate(template) {
  router.push(nodeDeployPath(props.machine.id, template.slug))
}
</script>

<template>
  <TemplateCatalog
    :action-label="t('templates.useTemplate')"
    :installed-ids="installedIds"
    show-custom
    @select="chooseTemplate"
    @custom="startBlank"
  />
</template>
