<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight, Box, FolderOpen, HardDrive, Share2 } from '@lucide/vue'
import {
  nodeBrowsersPath,
  nodeContainersPath,
  nodeSharingPath,
  nodeStoragePath,
} from '../lib/routes.js'
import ResourceCardArt from './ResourceCardArt.vue'

const props = defineProps({
  machineId: { type: String, required: true },
  snapshot: { type: Object, required: true },
})

const { t } = useI18n()

const containerStats = computed(() => {
  const containers = props.snapshot?.containers || []
  const total = containers.length
  const running = containers.filter((c) => String(c.state || '').toLowerCase() === 'running').length
  const ratio = total ? Math.round((running / total) * 100) : 0
  const tone = total > 0 && running < total ? 'warn' : ''
  return { total, running, ratio, tone }
})

const storageStats = computed(() => {
  const info = props.snapshot?.host?.podman_info
  const images = info && info.images != null ? Number(info.images) : null
  const driver = info?.driver ? String(info.driver) : ''
  return { images, driver }
})

const browserCount = computed(() =>
  Array.isArray(props.snapshot?.browsers) ? props.snapshot.browsers.length : 0,
)

const sharingStats = computed(() => {
  const stacks = props.snapshot?.stacks || []
  const total = stacks.length
  const shared = stacks.filter((s) => s.proxy).length
  const ratio = total ? Math.round((shared / total) * 100) : 0
  return { total, shared, ratio }
})
</script>

<template>
  <section class="no-section" :aria-label="t('overview.resources')">
    <header class="no-section-head">
      <div class="no-section-title">
        <h3>{{ t('overview.resources') }}</h3>
      </div>
    </header>
    <div class="no-vitals-grid">
      <RouterLink
        :to="nodeContainersPath(machineId)"
        :class="['no-vital', 'nr-card', containerStats.tone]"
      >
        <div class="nr-top">
          <div class="nr-icon"><Box :size="16" aria-hidden="true" /></div>
          <ResourceCardArt kind="containers" :active="containerStats.running > 0" />
          <ArrowUpRight :size="14" class="no-vital-go nr-go" aria-hidden="true" />
        </div>
        <div class="nr-copy">
          <span class="nr-title">{{ t('nodePage.tabContainers') }}</span>
          <div class="no-vital-value-row">
            <strong class="no-vital-value">{{ containerStats.running }}</strong>
            <span class="no-vital-sub">/ {{ containerStats.total }}</span>
          </div>
        </div>
        <div :class="['no-vital-bar', containerStats.tone]" role="presentation">
          <i class="seg-used" :style="{ width: `${containerStats.ratio}%` }" />
        </div>
        <div class="no-vital-foot">
          <span>{{ t('machine.stack.containers', { running: containerStats.running, total: containerStats.total }) }}</span>
          <span>{{ containerStats.ratio }}%</span>
        </div>
      </RouterLink>

      <RouterLink :to="nodeStoragePath(machineId)" class="no-vital nr-card">
        <div class="nr-top">
          <div class="nr-icon"><HardDrive :size="16" aria-hidden="true" /></div>
          <ResourceCardArt kind="storage" :active="storageStats.images > 0" />
          <ArrowUpRight :size="14" class="no-vital-go nr-go" aria-hidden="true" />
        </div>
        <div class="nr-copy">
          <span class="nr-title">{{ t('nodePage.tabStorage') }}</span>
          <div class="no-vital-value-row">
            <strong class="no-vital-value">
              {{ storageStats.images != null ? storageStats.images : '—' }}
            </strong>
            <span class="no-vital-sub">{{ t('volumes.images') }}</span>
          </div>
        </div>
        <div class="no-vital-foot">
          <span>{{ storageStats.driver || `${t('volumes.images')} · ${t('volumes.volumes')}` }}</span>
        </div>
      </RouterLink>

      <RouterLink :to="nodeBrowsersPath(machineId)" class="no-vital nr-card">
        <div class="nr-top">
          <div class="nr-icon"><FolderOpen :size="16" aria-hidden="true" /></div>
          <ResourceCardArt kind="browsers" :active="browserCount > 0" />
          <ArrowUpRight :size="14" class="no-vital-go nr-go" aria-hidden="true" />
        </div>
        <div class="nr-copy">
          <span class="nr-title">{{ t('volumes.browsers') }}</span>
          <div class="no-vital-value-row">
            <strong class="no-vital-value">{{ browserCount }}</strong>
            <span class="no-vital-sub">dufs</span>
          </div>
        </div>
        <div class="no-vital-foot">
          <span>
            {{
              browserCount > 0
                ? t('volumes.activeBrowsersCount', { count: browserCount }, browserCount)
                : t('volumes.browsers')
            }}
          </span>
        </div>
      </RouterLink>

      <RouterLink :to="nodeSharingPath(machineId)" class="no-vital nr-card">
        <div class="nr-top">
          <div class="nr-icon"><Share2 :size="16" aria-hidden="true" /></div>
          <ResourceCardArt kind="sharing" :active="sharingStats.shared > 0" />
          <ArrowUpRight :size="14" class="no-vital-go nr-go" aria-hidden="true" />
        </div>
        <div class="nr-copy">
          <span class="nr-title">{{ t('nodePage.tabSharing') }}</span>
          <div class="no-vital-value-row">
            <strong class="no-vital-value">{{ sharingStats.shared }}</strong>
            <span class="no-vital-sub">/ {{ sharingStats.total }}</span>
          </div>
        </div>
        <div class="no-vital-bar" role="presentation">
          <i class="seg-used" :style="{ width: `${sharingStats.ratio}%` }" />
        </div>
        <div class="no-vital-foot">
          <span>{{ sharingStats.shared > 0 ? t('access.statusShared') : t('overview.stacks') }}</span>
          <span>{{ sharingStats.ratio }}%</span>
        </div>
      </RouterLink>
    </div>
  </section>
</template>
