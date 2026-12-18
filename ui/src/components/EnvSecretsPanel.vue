<script setup>
import { useI18n } from 'vue-i18n'
import { computed, onBeforeUnmount, ref } from 'vue'
import {
  Check,
  Copy,
  Eye,
  EyeOff,
  KeyRound,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  TriangleAlert,
} from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { secretEntropyBits, secretStrength } from '../lib/deploy.js'
const { t } = useI18n()

const props = defineProps({
  generators: { type: Object, default: () => ({}) },
  values: { type: Object, default: () => ({}) },
})
defineEmits(['regenerate', 'regenerate-all'])

const STRENGTH_ICONS = {
  strong: ShieldCheck,
  fair: TriangleAlert,
  weak: ShieldAlert,
  missing: ShieldAlert,
}

const revealed = ref({})
const copied = ref('')
let copyTimer = null

const entries = computed(() =>
  Object.entries(props.generators || {}).map(([name, rule]) => {
    const value = props.values?.[name] || ''
    const strength = value ? secretStrength(rule) : 'missing'
    return {
      name,
      value,
      bits: secretEntropyBits(rule),
      strength,
      icon: STRENGTH_ICONS[strength],
      tone:
        strength === 'strong'
          ? 'success'
          : strength === 'fair'
            ? 'warning'
            : 'error',
    }
  }),
)

function masked(entry) {
  return entry.value ? '•'.repeat(Math.min(entry.value.length, 20)) : t('env.notSet')
}

function strengthTitle(entry) {
  if (!entry.value) return t('env.strengthMissing', { name: entry.name })
  return t('env.strengthInfo', {
    bits: entry.bits,
    strength: t(`env.strength.${entry.strength}`),
  })
}

function toggle(name) {
  revealed.value = { ...revealed.value, [name]: !revealed.value[name] }
}

async function copy(entry) {
  if (!entry.value) return
  if (await copyText(entry.value)) {
    copied.value = entry.name
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => {
      if (copied.value === entry.name) copied.value = ''
    }, 1400)
  }
}

onBeforeUnmount(() => clearTimeout(copyTimer))

</script>

<template>
  <section v-if="entries.length" class="env-secrets" :aria-label="t('env.auto.4c1b3285')">
    <div class="env-secrets-head">
      <span class="env-secrets-title">
        <KeyRound :size="11" /> {{ t('env.auto.4c1b3285') }} <span class="count">{{ entries.length }}</span>
      </span>
      <button type="button" class="ghost small" @click="$emit('regenerate-all')">
        <RefreshCw :size="11" /> {{ t('env.auto.0348ddb0') }} </button>
    </div>

    <ul class="env-secret-list">
      <li v-for="entry in entries" :key="entry.name" class="env-secret" :data-missing="!entry.value">
        <code class="env-secret-name">{{ entry.name }}</code>
        <code class="env-secret-value" :title="revealed[entry.name] ? '' : t('env.hiddenSecret')">
          {{ revealed[entry.name] && entry.value ? entry.value : masked(entry) }}
        </code>
        <span class="env-secret-strength" :data-tone="entry.tone" :title="strengthTitle(entry)">
          <component :is="entry.icon" :size="10" />
          {{ t(`env.strength.${entry.strength}`) }}
        </span>
        <div class="env-secret-actions">
          <button
            type="button"
            :aria-label="revealed[entry.name] ? t('env.hideItem', { name: entry.name }) : t('env.showItem', { name: entry.name })"
            :aria-pressed="!!revealed[entry.name]"
            :title="revealed[entry.name] ? t('env.hideItem', { name: entry.name }) : t('env.showItem', { name: entry.name })"
            @click="toggle(entry.name)"
          >
            <EyeOff v-if="revealed[entry.name]" :size="11" />
            <Eye v-else :size="11" />
          </button>
          <button
            type="button"
            :aria-label="t('env.copyItem', { name: entry.name })"
            :title="t('env.copyItem', { name: entry.name })"
            :disabled="!entry.value"
            @click="copy(entry)"
          >
            <Check v-if="copied === entry.name" :size="11" />
            <Copy v-else :size="11" />
          </button>
          <button
            type="button"
            :aria-label="t('env.regenerateItem', { name: entry.name })"
            :title="t('env.regenerateItem', { name: entry.name })"
            @click="$emit('regenerate', entry.name)"
          >
            <RefreshCw :size="11" />
          </button>
        </div>
      </li>
    </ul>
  </section>
</template>
