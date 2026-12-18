<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { Hourglass, Timer } from '@lucide/vue'
import {
  EXPIRY_TIERS,
  DEFAULT_EXPIRY_HOURS,
  expiryPreview,
} from '../lib/expiry.js'
const { t } = useI18n()

const props = defineProps({
  enabled: { type: Boolean, default: false },
  hours: { type: Number, default: DEFAULT_EXPIRY_HOURS },
})

const emit = defineEmits(['update:enabled', 'update:hours'])

const preview = computed(() => expiryPreview(props.hours))

const TIER_KEYS = {
  1: 'expiry.tier.1h',
  6: 'expiry.tier.6h',
  12: 'expiry.tier.12h',
  24: 'expiry.tier.24h',
  72: 'expiry.tier.3d',
  168: 'expiry.tier.7d',
  336: 'expiry.tier.14d',
  720: 'expiry.tier.30d',
}

function tierLabel(tier) {
  return t(TIER_KEYS[tier.hours] || 'expiry.tier.24h')
}

</script>

<template>
  <section class="deploy-expiry" :aria-label="t('expiry.auto.e5171142')">
    <div class="deploy-expiry-head">
      <span class="deploy-section-title">
        <Timer :size="13" aria-hidden="true" /> {{ t('expiry.auto.e5171142') }} </span>
      <div class="deploy-expiry-mode" role="group" :aria-label="t('expiry.auto.ea63d293')">
        <button
          type="button"
          :class="{ active: !enabled }"
          :aria-pressed="!enabled"
          @click="emit('update:enabled', false)"
        > {{ t('expiry.auto.af0fa7cd') }} </button>
        <button
          type="button"
          :class="{ active: enabled }"
          :aria-pressed="enabled"
          @click="emit('update:enabled', true)"
        > {{ t('expiry.auto.33d5667c') }} </button>
      </div>
    </div>
    <p class="muted tiny"> {{ t('expiry.auto.b4eb6e08') }} </p>
    <template v-if="enabled">
      <div class="deploy-expiry-tiers" role="group" :aria-label="t('expiry.auto.7ad8236a')">
        <button
          v-for="tier in EXPIRY_TIERS"
          :key="tier.hours"
          type="button"
          :class="['deploy-expiry-tier', { active: hours === tier.hours }]"
          :aria-pressed="hours === tier.hours"
          :title="t('expiry.expireAfter', { label: tierLabel(tier) })"
          @click="emit('update:hours', tier.hours)"
        >
          {{ tier.short }}
        </button>
      </div>
      <p class="deploy-expiry-preview">
        <Hourglass :size="12" aria-hidden="true" />
        <span>{{ t('expiry.auto.a99be3da') }} {{ preview.date }}</span>
        <span class="muted">{{ t('expiry.auto.1131d822') }} {{ preview.relative }}</span>
      </p>
    </template>
  </section>
</template>
