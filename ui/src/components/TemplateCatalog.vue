<script setup>
import { useI18n } from 'vue-i18n'
import { computed, onBeforeUnmount, ref } from 'vue'
import { Check, Copy, Play, Search } from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { templates, templatesError } from '../lib/templates.js'
import { templateIcon } from '../lib/templateIcons.js'
const { t } = useI18n()

defineProps({
  actionLabel: { type: String, default: '' },
})
const emit = defineEmits(['select'])

const filter = ref('')
const copied = ref('')
let copyTimer = null

const filtered = computed(() => {
  const q = filter.value.trim().toLowerCase()
  if (!q) return templates.value
  return templates.value.filter(
    (t) =>
      t.name.toLowerCase().includes(q) ||
      t.description.toLowerCase().includes(q) ||
      t.file.toLowerCase().includes(q),
  )
})

async function copyTemplate(template) {
  if (await copyText(template.content)) {
    copied.value = template.slug
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      if (copied.value === template.slug) copied.value = ''
    }, 1500)
  }
}

onBeforeUnmount(() => clearTimeout(copyTimer))

</script>

<template>
  <div class="template-catalog">
    <div class="sec-head">
      <div class="sec-title"> {{ t('templates.auto.184f7757') }} <span class="count">{{ filtered.length }}</span>
      </div>
      <label class="search">
        <Search :size="11" />
        <input v-model="filter" :placeholder="t('templates.auto.ea73467c')" :aria-label="t('templates.auto.08b9a69c')" />
      </label>
    </div>

    <div v-if="filtered.length" class="grid templates">
      <article v-for="template in filtered" :key="template.slug" class="tpl-card">
        <div class="tpl-top">
          <div class="tile">
            <component :is="templateIcon(template.icon)" :size="17" />
          </div>
          <span class="pill">{{ template.tag }}</span>
        </div>
        <div>
          <h3>{{ template.name }}</h3>
        </div>
        <p>{{ template.description }}</p>
        <div class="stack-ports">
          <span v-for="port in template.ports" :key="port" class="chip">{{ port }}</span>
        </div>
        <div class="tpl-foot">
          <span class="tpl-file">{{ template.file }}</span>
          <div class="row-actions">
            <button
              type="button"
              class="icon-btn"
              :title="t('templates.copyFile', { file: template.file })"
              :aria-label="t('templates.copyFile', { file: template.file })"
              @click="copyTemplate(template)"
            >
              <Check v-if="copied === template.slug" :size="12" />
              <Copy v-else :size="12" />
            </button>
            <button type="button" class="primary small" @click="emit('select', template)">
              <Play :size="12" />
              {{ actionLabel || t('templates.deploy') }}
            </button>
          </div>
        </div>
      </article>
    </div>
    <p v-else-if="templatesError" class="muted empty-filter"> {{ t('templates.auto.1dabe317') }} {{ templatesError }}
    </p>
    <p v-else class="muted empty-filter">{{ t('templates.auto.5cf5f281') }}{{ filter }}”.</p>
  </div>
</template>
