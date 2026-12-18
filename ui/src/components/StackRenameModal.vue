<script setup>
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Pencil, X } from '@lucide/vue'

const { t } = useI18n()

const props = defineProps({
  open: { type: Boolean, default: false },
  stack: { type: Object, default: null },
  busy: { type: String, default: '' },
})

const emit = defineEmits(['close', 'save'])

const draft = ref('')

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) draft.value = props.stack?.metadata?.name || ''
  },
)

function submit() {
  const name = draft.value.trim()
  if (!name) return
  emit('save', name)
}
</script>

<template>
  <div v-if="open && stack" class="modal-backdrop" @click.self="emit('close')">
    <div class="modal rename-modal">
      <div class="modal-head">
        <div class="modal-title">
          <div class="tile"><Pencil :size="15" /></div>
          <div>
            <h2>{{ t('stack.auto.6100011c') }}</h2>
            <p class="muted tiny">
              {{ t('stack.auto.52252667') }}
              <code class="inline-code">{{ stack.id }}</code>
              {{ t('stack.auto.39e3bf13') }}
            </p>
          </div>
        </div>
        <button type="button" class="icon-btn" :aria-label="t('stack.auto.bbfa773e')" @click="emit('close')">
          <X :size="14" />
        </button>
      </div>
      <form class="rename-form" @submit.prevent="submit">
        <label class="field">
          {{ t('stack.auto.c7874aaa') }}
          <input
            v-model="draft"
            maxlength="120"
            :placeholder="t('stack.auto.96113019')"
            autocomplete="off"
          />
        </label>
        <div class="form-actions">
          <button type="button" class="ghost small" @click="emit('close')">{{ t('stack.auto.77dfd213') }}</button>
          <button
            type="submit"
            class="primary small"
            :disabled="!draft.trim() || busy === 'stack.rename'"
          >
            {{ busy === 'stack.rename' ? t('stackPage.saving') : t('stackPage.saveName') }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
