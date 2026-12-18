<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { FolderOpen, Images as ImagesIcon } from '@lucide/vue'
import { formatBytes } from '../lib/machineMetrics.js'

const { t } = useI18n()

const props = defineProps({
  imageSummary: { type: Object, required: true },
  volumeSummary: { type: Object, required: true },
  browserCount: { type: Number, default: 0 },
})

const imageUnusedPercent = computed(() =>
  props.imageSummary.totalBytes > 0
    ? Math.min(100, (props.imageSummary.unusedBytes / props.imageSummary.totalBytes) * 100)
    : 0,
)
const volumeUnusedPercent = computed(() =>
  props.volumeSummary.totalBytes > 0
    ? Math.min(100, (props.volumeSummary.unusedBytes / props.volumeSummary.totalBytes) * 100)
    : 0,
)
</script>

<template>
  <section class="storage-panel" :aria-label="t('volumes.storageSummaryAria')">
    <article class="storage-cell">
      <div class="storage-cell-top">
        <span class="mv-eyebrow"><ImagesIcon :size="12" /> {{ t('volumes.images') }}</span>
        <span :class="['storage-unused-pill', { 'is-clear': !imageSummary.unusedCount }]">
          {{
            t('volumes.unusedSize', {
              count: imageSummary.unusedCount,
              size: formatBytes(imageSummary.unusedBytes),
            })
          }}
        </span>
      </div>
      <div class="storage-cell-main">
        <strong>{{ imageSummary.count }}</strong>
        <span>{{ t('volumes.imagesSizeUnit', { size: formatBytes(imageSummary.totalBytes) }) }}</span>
      </div>
      <div class="storage-meter" aria-hidden="true">
        <i :style="{ width: `${imageUnusedPercent}%` }" />
      </div>
      <div class="storage-cell-meta">
        {{
          t('volumes.imagesMeta', {
            used: imageSummary.usedCount,
            unused: imageSummary.unusedCount,
          })
        }}
      </div>
    </article>
    <article class="storage-cell">
      <div class="storage-cell-top">
        <span class="mv-eyebrow"><FolderOpen :size="12" /> {{ t('volumes.volumes') }}</span>
        <span :class="['storage-unused-pill', { 'is-clear': !volumeSummary.unusedCount }]">
          {{
            t('volumes.unusedSize', {
              count: volumeSummary.unusedCount,
              size: formatBytes(volumeSummary.unusedBytes),
            })
          }}
        </span>
      </div>
      <div class="storage-cell-main">
        <strong>{{ volumeSummary.count }}</strong>
        <span>{{ t('volumes.volumesSizeUnit', { size: formatBytes(volumeSummary.totalBytes) }) }}</span>
      </div>
      <div class="storage-meter" aria-hidden="true">
        <i :style="{ width: `${volumeUnusedPercent}%` }" />
      </div>
      <div class="storage-cell-meta">
        {{ t('volumes.volumesMetaInUse', { used: volumeSummary.usedCount }) }}
        <template v-if="browserCount">
          · {{ t('volumes.activeBrowsersCount', { count: browserCount }, browserCount) }}
        </template>
        · {{ t('volumes.volumesMetaRemovable', { count: volumeSummary.unusedCount }) }}
      </div>
    </article>
  </section>
</template>
