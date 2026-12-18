<script setup>
import { useI18n } from 'vue-i18n'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Terminal } from '@lucide/vue'
import { snapshotFor } from '../composables/useDashboard.js'
const { t } = useI18n()

// The node publishes the running compose action (deploy, up, down, restart,
// delete) inside its state, so this card reads it from the snapshot the panel
// already polls — no extra channel, and it recovers after a page reload.
const props = defineProps({
  machine: { type: Object, default: null },
  stackId: { type: String, default: '' },
  // Wall-clock seconds; earlier operations are leftovers of a previous action.
  since: { type: Number, default: 0 },
  waiting: { type: String, default: '' },
  hideable: { type: Boolean, default: true },
})

const emit = defineEmits(['hide'])

const tick = ref(Date.now())
let clock = null

const op = computed(() => {
  const current = snapshotFor(props.machine)?.op
  if (!current) return null
  if (props.since && current.started_at < props.since - 2) return null
  if (props.stackId && current.stack_id && current.stack_id !== props.stackId) return null
  return current
})

const lines = computed(() => op.value?.lines || [])
const step = computed(() => op.value?.step || props.waiting || t('op.waiting'))
const failed = computed(() => !!op.value?.failed)
const done = computed(() => !!op.value?.done)
const running = computed(() => !!op.value && !done.value)

const elapsed = computed(() => {
  const started = op.value?.started_at
  if (!started) return ''
  const end = done.value ? op.value.updated_at * 1000 : tick.value
  const seconds = Math.max(0, Math.round((end - started * 1000) / 1000))
  if (seconds < 60) return `${seconds}s`
  const minutes = Math.floor(seconds / 60)
  return `${minutes}m ${seconds % 60}s`
})

const logEl = ref(null)

function scrollLog() {
  const el = logEl.value
  if (el) el.scrollTop = el.scrollHeight
}

watch(
  () => lines.value.length,
  () => nextTick(scrollLog),
)

onMounted(() => {
  nextTick(scrollLog)
  clock = setInterval(() => {
    tick.value = Date.now()
    if (done.value) {
      clearInterval(clock)
      clock = null
    }
  }, 1000)
})

onBeforeUnmount(() => {
  if (clock) clearInterval(clock)
  clock = null
})

</script>

<template>
  <section class="card op-log-card">
    <div class="op-log-head">
      <div class="op-log-title">
        <Terminal :size="15" />
        <strong>{{ step }}</strong>
        <span v-if="running" class="status">
          <span class="dot-live" /> {{ t('op.auto.65c821a5') }} </span>
        <span v-else-if="failed" class="status off">
          <span class="dot-idle" /> {{ t('op.auto.09fef5d8') }} </span>
        <span v-else-if="done" class="status">
          <span class="dot-live" /> {{ t('op.auto.e9b450d1') }} </span>
        <span v-if="elapsed" class="op-log-time">{{ elapsed }}</span>
      </div>
      <button v-if="hideable" type="button" class="ghost small" @click="emit('hide')"> {{ t('op.auto.d1fea8c5') }} </button>
    </div>
    <pre ref="logEl" class="logs op-log">{{ lines.length ? lines.join('\n') : t('op.waiting') }}</pre>
    <p class="muted tiny"> {{ t('op.auto.8f737b5d') }} </p>
  </section>
</template>
