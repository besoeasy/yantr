<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Hourglass, Timer } from '@lucide/vue'
import { expiringStacks } from '../lib/expiry.js'
import { stackPath } from '../lib/routes.js'

const { t } = useI18n()

const props = defineProps({
  machineId: { type: String, required: true },
  snapshot: { type: Object, default: null },
  now: { type: Number, default: () => Date.now() },
  limit: { type: Number, default: 5 },
})

const entries = computed(() => expiringStacks(props.snapshot?.stacks, props.now))
const visible = computed(() => entries.value.slice(0, props.limit))
const hiddenCount = computed(() => Math.max(0, entries.value.length - visible.value.length))
const next = computed(() => entries.value[0] || null)

const headline = computed(() => {
  const n = next.value
  if (!n) return ''
  if (n.info.expired) return t('machine.expiring.expired')
  return t('machine.expiring.inDuration', { duration: n.info.duration })
})

function remainingLabel(info) {
  return info.expired
    ? t('machine.expiring.expired')
    : t('machine.expiring.left', { duration: info.duration })
}

function moreLabel() {
  return hiddenCount.value === 1
    ? t('machine.expiring.moreOne', { count: hiddenCount.value })
    : t('machine.expiring.moreMany', { count: hiddenCount.value })
}
</script>

<template>
  <section
    v-if="entries.length"
    class="mv-card mv-expiring mv-reveal"
    :data-tone="next.info.tone"
    :aria-label="t('machine.expiring.ariaLabel')"
  >
    <div class="mv-card-head mv-exp-head">
      <div class="mv-title-row">
        <span class="tile mv-exp-ico" aria-hidden="true"><Timer :size="15" /></span>
        <div>
          <h3 class="mv-eyebrow">{{ t('machine.expiring.title') }}</h3>
          <p class="mv-card-sub">
            {{ t('machine.expiring.subtitle', { count: entries.length }, entries.length) }}
          </p>
        </div>
      </div>
      <span class="mv-exp-next" :data-tone="next.info.tone">
        <Hourglass :size="12" aria-hidden="true" />
        {{ t('machine.expiring.next', { headline }) }}
      </span>
    </div>

    <ul class="mv-exp-list">
      <li
        v-for="entry in visible"
        :key="entry.stack.id"
        class="mv-exp-row"
        :data-tone="entry.info.tone"
      >
        <div class="mv-exp-main">
          <RouterLink class="mv-exp-name" :to="stackPath(machineId, entry.stack.id)">
            <strong>{{ entry.stack.metadata?.name || entry.stack.id }}</strong>
          </RouterLink>
          <span class="mv-exp-meta">
            {{
              t('machine.expiring.rowMeta', {
                running: entry.stack.running,
                total: entry.stack.containers,
                date: entry.info.date,
              })
            }}
          </span>
        </div>
        <div
          class="mv-exp-progress"
          :title="
            entry.info.expired
              ? t('machine.expiring.expiredTitle')
              : t('machine.expiring.progressTitle', {
                  label: remainingLabel(entry.info),
                  date: entry.info.date,
                })
          "
        >
          <span class="mv-exp-track">
            <i :style="{ width: `${entry.info.pct}%` }" />
          </span>
        </div>
        <span class="mv-exp-countdown mv-num">
          {{ remainingLabel(entry.info) }}
        </span>
      </li>
    </ul>

    <p v-if="hiddenCount" class="muted tiny mv-exp-more">
      {{ moreLabel() }}
    </p>
  </section>
</template>
