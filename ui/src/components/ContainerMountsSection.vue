<script setup>
import { computed, onBeforeUnmount, onMounted, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ExternalLink, FolderOpen, HardDrive, LoaderCircle } from '@lucide/vue'
import { nodeStoragePath } from '../lib/routes.js'
import { hostFor } from '../lib/stackPorts.js'
import { browserUrl } from '../lib/volumes.js'
import { useVolumeBrowse } from '../composables/useVolumeBrowse.js'
import VolumeBrowseModal from './VolumeBrowseModal.vue'

const { t } = useI18n()

const props = defineProps({
  machine: { type: Object, required: true },
  container: { type: Object, default: null },
  snapshot: { type: Object, default: null },
  mounts: { type: Array, default: () => [] },
  busy: { type: String, default: '' },
  act: { type: Function, required: true },
})

const emit = defineEmits(['notice', 'error'])

const machineRef = computed(() => props.machine)
const containerRef = computed(() => props.container)
const busyRef = computed(() => props.busy)
const host = computed(() => hostFor(props.snapshot))

const sessionByVolume = computed(() => {
  const out = {}
  for (const b of props.snapshot?.browsers || []) {
    if (b?.volume) out[b.volume] = b
  }
  return out
})

const noticeProxy = {
  get value() { return '' },
  set value(val) { if (val) emit('notice', val) },
}
const errorProxy = {
  get value() { return '' },
  set value(val) { emit('error', val || '') },
}

const vb = useVolumeBrowse({
  machine: machineRef,
  container: containerRef,
  busy: busyRef,
  act: props.act,
  notice: noticeProxy,
  error: errorProxy,
  t,
})

function isNamedVolume(m) {
  return m?.type === 'volume' && Boolean(m?.name)
}

function sessionFor(m) {
  return isNamedVolume(m) ? sessionByVolume.value[m.name] || null : null
}

function onKeydown(event) {
  if (event.key === 'Escape' && vb.dialogOpen.value) vb.closeDialog()
}

watch(
  () => props.machine?.id,
  () => vb.closeDialog(),
)

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <section v-if="mounts.length" class="ct-section" :aria-label="t('inspect.auto.9516ba19')">
    <div class="sec-head">
      <div class="sec-title">
        {{ t('inspect.auto.9516ba19') }}
        <span class="count">{{ mounts.length }}</span>
      </div>
      <RouterLink
        :to="nodeStoragePath(machine.id, 'volumes')"
        class="ghost small link-button"
      >
        <HardDrive :size="12" />
        {{ t('containerPage.openStorage') }}
      </RouterLink>
    </div>

    <div class="mv-stack-grid">
      <article
        v-for="(m, i) in mounts"
        :key="`${m.destination}-${i}`"
        class="mv-stack ct-mount-card"
        style="--app-hue: 262"
      >
        <header class="mv-stack-head">
          <div class="mv-stack-title">
            <strong class="ct-mount-name" :title="m.name || m.source || m.type">
              {{ m.name || m.source || m.type }}
            </strong>
            <span class="muted tiny mono ct-mount-dest" :title="m.destination">
              {{ m.destination }}
            </span>
          </div>
          <div class="ct-mount-tags">
            <span class="pill">{{ m.type }}</span>
            <span v-if="m.read_only" class="pill">ro</span>
          </div>
        </header>

        <footer v-if="isNamedVolume(m)" class="mv-stack-foot ct-mount-foot">
          <template v-if="sessionFor(m)">
            <span class="muted tiny mv-num">:{{ sessionFor(m).port }}</span>
            <div class="ct-mount-actions">
              <a
                class="primary small"
                :href="browserUrl(host, sessionFor(m).port)"
                target="_blank"
                rel="noopener noreferrer"
              >
                <ExternalLink :size="11" />
                {{ t('volumes.open') }}
              </a>
              <button
                type="button"
                class="ghost small danger"
                :disabled="busy === 'volume.browse.stop'"
                @click="vb.stopBrowse(m.name)"
              >
                <LoaderCircle
                  v-if="busy === 'volume.browse.stop'"
                  :size="11"
                  class="spin"
                />
                {{ t('volumes.stop') }}
              </button>
            </div>
          </template>
          <div v-else class="ct-mount-actions">
            <button
              type="button"
              class="ghost small"
              :disabled="vb.starting.value"
              @click="vb.openDialog(m.name)"
            >
              <FolderOpen :size="11" />
              {{ t('volumes.browse') }}
            </button>
          </div>
        </footer>
      </article>
    </div>

    <VolumeBrowseModal
      v-model:username="vb.username.value"
      v-model:password="vb.password.value"
      :open="vb.dialogOpen.value"
      :volume="vb.browseVolume.value"
      :starting="vb.starting.value"
      :error="vb.dialogError.value"
      @close="vb.closeDialog"
      @submit="vb.submitBrowse"
    />
  </section>
</template>
