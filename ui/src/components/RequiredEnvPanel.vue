<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, KeySquare, TriangleAlert } from '@lucide/vue'

const { t } = useI18n()

const props = defineProps({
  names: { type: Array, default: () => [] },
  values: { type: Object, default: () => ({}) },
})
defineEmits(['select'])

const entries = computed(() =>
  (props.names || []).map((name) => {
    const raw = props.values?.[name] ?? ''
    const set = String(raw).trim().length > 0
    return {
      name,
      set,
      tone: set ? 'success' : 'warning',
      icon: set ? Check : TriangleAlert,
    }
  }),
)
</script>

<template>
  <section v-if="entries.length" class="env-secrets" :aria-label="t('env.requiredTitle')">
    <div class="env-secrets-head">
      <span class="env-secrets-title">
        <KeySquare :size="11" />
        {{ t('env.requiredTitle') }}
        <span class="count">{{ entries.length }}</span>
      </span>
    </div>

    <ul class="env-secret-list">
      <li
        v-for="entry in entries"
        :key="entry.name"
        class="env-secret env-secret--manual"
        :data-missing="!entry.set"
        @click="$emit('select', entry.name)"
      >
        <code class="env-secret-name">{{ entry.name }}</code>
        <span class="env-secret-value env-secret-hint">
          {{ entry.set ? t('env.requiredSetHint') : t('env.notSet') }}
        </span>
        <span
          class="env-secret-strength"
          :data-tone="entry.tone"
          :title="entry.set ? t('env.requiredSetHint') : t('env.strengthMissing', { name: entry.name })"
        >
          <component :is="entry.icon" :size="10" />
          {{ entry.set ? t('env.requiredSet') : t('env.requiredMissing') }}
        </span>
      </li>
    </ul>
  </section>
</template>
