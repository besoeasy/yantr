<script setup>
import { useI18n } from 'vue-i18n'
import { LoaderCircle, Trash2, TriangleAlert, X } from '@lucide/vue'
import { formatBytes } from '../lib/machineMetrics.js'

const { t } = useI18n()

defineProps({
  open: { type: Boolean, default: false },
  target: { type: Object, default: null },
  busy: { type: String, default: '' },
})

const emit = defineEmits(['close', 'confirm'])
</script>

<template>
  <div v-if="open && target" class="modal-backdrop" @click.self="emit('close')">
    <div
      class="modal cleanup-modal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="cleanup-modal-title"
    >
      <div class="modal-head">
        <div class="modal-title">
          <div class="tile"><Trash2 :size="17" /></div>
          <div>
            <h2 id="cleanup-modal-title">
              <template v-if="!target.bulk">
                {{
                  target.kind === 'image'
                    ? t('volumes.removeImageHeading')
                    : t('volumes.removeVolumeHeading')
                }}
              </template>
              <template v-else-if="target.selected">
                {{
                  t(
                    target.kind === 'image'
                      ? 'volumes.purgeSelectedHeadingImages'
                      : 'volumes.purgeSelectedHeadingVolumes',
                    { count: target.items.length },
                    target.items.length,
                  )
                }}
              </template>
              <template v-else>
                {{
                  t(
                    target.kind === 'image'
                      ? 'volumes.purgeUnusedHeadingImages'
                      : 'volumes.purgeUnusedHeadingVolumes',
                    { count: target.items.length },
                    target.items.length,
                  )
                }}
              </template>
            </h2>
            <p class="muted tiny">
              <template v-if="!target.bulk">{{ t('volumes.cannotUndo') }}</template>
              <template v-else-if="target.selected">{{ t('volumes.onlySelectedRemoved') }}</template>
              <template v-else>{{ t('volumes.onlyUnusedRemoved') }}</template>
            </p>
          </div>
        </div>
        <button
          type="button"
          class="icon-btn"
          :aria-label="t('volumes.close')"
          @click="emit('close')"
        >
          <X :size="14" />
        </button>
      </div>

      <div class="cleanup-list">
        <div v-for="(item, index) in target.items" :key="index" class="cleanup-item">
          <span class="mono" :title="item.name">{{ item.name }}</span>
          <span class="muted">{{ item.size }}</span>
        </div>
      </div>

      <div class="cleanup-total">
        <span>
          {{
            t(
              target.kind === 'image' ? 'volumes.imageCount' : 'volumes.volumeCount',
              { count: target.items.length },
              target.items.length,
            )
          }}
        </span>
        <strong>{{ formatBytes(target.totalBytes) }}</strong>
      </div>

      <p class="vol-warn">
        <TriangleAlert :size="12" />
        <span>{{ t(target.warningKey) }}</span>
      </p>

      <div class="modal-actions">
        <button
          type="button"
          class="ghost small"
          :disabled="busy === target.cmd"
          @click="emit('close')"
        >
          {{ t('volumes.cancel') }}
        </button>
        <button
          type="button"
          class="ghost small danger"
          :disabled="busy === target.cmd"
          @click="emit('confirm')"
        >
          <LoaderCircle v-if="busy === target.cmd" :size="11" class="spin" />
          <Trash2 v-else :size="11" />
          {{
            target.bulk
              ? t('volumes.purgeCountButton', { count: target.items.length })
              : t('volumes.remove')
          }}
        </button>
      </div>
    </div>
  </div>
</template>
