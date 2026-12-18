<script setup>
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ArrowRight, FileCode2 } from '@lucide/vue'
import TemplateCatalog from './TemplateCatalog.vue'
const { t } = useI18n()

const props = defineProps({
  machine: { type: Object, required: true },
})
const router = useRouter()

function startBlank() {
  router.push(`/nodes/${props.machine.id}/deploy/blank`)
}

function chooseTemplate(template) {
  router.push(`/nodes/${props.machine.id}/deploy/${template.slug}`)
}

</script>

<template>
  <div class="deploy-step-body">
    <section class="card deploy-choice">
      <div class="deploy-choice-main">
        <div class="tile"><FileCode2 :size="16" /></div>
        <div>
          <strong>{{ t('deploy.auto.7d19036b') }}</strong>
          <p class="muted tiny"> {{ t('deploy.auto.080fb0c8') }} <code class="inline-code">x-yantr</code> block.
          </p>
        </div>
      </div>
      <button type="button" class="ghost small" @click="startBlank"> {{ t('deploy.auto.064c239c') }} <ArrowRight :size="12" />
      </button>
    </section>

    <TemplateCatalog :action-label="t('templates.useTemplate')" @select="chooseTemplate" />
  </div>
</template>
