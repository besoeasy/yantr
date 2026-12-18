<script setup>
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import { Timer } from '@lucide/vue'
import { expiryProgress } from '../lib/expiry.js'
const { t } = useI18n()

const props = defineProps({
  stack: { type: Object, required: true },
  now: { type: Number, default: () => Date.now() },
})

const info = computed(() => expiryProgress(props.stack, props.now))
const remaining = computed(() => {
  if (!info.value) return ''
  return info.value.expired
    ? t('expiry.expired')
    : t('expiry.left', { duration: info.value.duration })
})

</script>

<template>
  <div
    v-if="info"
    class="stack-expiry-card"
    :data-tone="info.tone"
    role="status"
  >
    <span class="tile stack-expiry-ico" aria-hidden="true"><Timer :size="15" /></span>
    <div class="stack-expiry-main">
      <div class="stack-expiry-head">
        <strong>{{ info.expired ? t('expiry.temporaryExpired') : t('expiry.temporary') }}</strong>
        <span class="stack-expiry-count mv-num">{{ remaining }}</span>
      </div>
      <p class="muted tiny">
        {{
          info.expired
            ? t('expiry.expiredBody')
            : t('expiry.removedBody', { date: info.date })
        }}
      </p>
      <span class="stack-expiry-track" aria-hidden="true">
        <i :style="{ width: `${info.pct}%` }" />
      </span>
    </div>
  </div>
</template>
