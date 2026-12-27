<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Check, ChevronRight, Copy, TriangleAlert } from '@lucide/vue'
import { attentionItems } from '../lib/machineMetrics.js'
import { imageStatus } from '../lib/buildInfo.js'
import { copyText } from '../lib/clipboard.js'
import { nodeMetricPath, nodePath } from '../lib/routes.js'
import MachineRelay from '../components/MachineRelay.vue'
import MachineNetwork from '../components/MachineNetwork.vue'
import MachineExpiring from '../components/MachineExpiring.vue'
import NodeVitalsStrip from '../components/NodeVitalsStrip.vue'
import NodeResourcesSection from '../components/NodeResourcesSection.vue'
import NodeMetricsGrid from '../components/NodeMetricsGrid.vue'
import NodeStacksSection from '../components/NodeStacksSection.vue'
import { isOnline, state, ensureNodeHistory } from '../composables/useDashboard.js'

const SECONDARY_DOMAINS = ['thermal', 'pressure', 'gpu', 'swap', 'podman', 'host']

const route = useRoute()
const { t } = useI18n()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const online = computed(() => (machine.value ? isOnline(machine.value) : false))

const historySamples = computed(() =>
  machine.value ? state.history[machine.value.publicKey] || [] : [],
)

const attention = computed(() =>
  attentionItems(snapshot.value, online.value).map(translateAttention),
)

const updateNotice = computed(() => {
  const summary = machine.value?.summary || null
  const version = snapshot.value?.version || summary?.version || ''
  const buildTime = snapshot.value?.build_time || summary?.buildTime
  const status = imageStatus({ version, buildTime, now: state.now })
  if (status.level === 'stale') {
    return {
      tone: 'warn',
      badge: t('nodes.updateStaleBadge'),
      title: t('nodePage.updateStaleTitle', { days: Math.max(status.days, 2) }),
      detail: t('nodePage.updateStaleDetail'),
      command: 'podman auto-update',
    }
  }
  if (status.level === 'outdated') {
    return {
      tone: 'info',
      badge: t('nodes.updateBadge'),
      title: t('nodePage.updateOutdatedTitle'),
      detail: t('nodePage.updateOutdatedDetail'),
      command: 'podman auto-update',
    }
  }
  return null
})

const updateCmdCopied = ref(false)
let updateCopyTimer = null

async function copyUpdateCmd() {
  if (!updateNotice.value) return
  if (await copyText(updateNotice.value.command)) {
    updateCmdCopied.value = true
    clearTimeout(updateCopyTimer)
    updateCopyTimer = setTimeout(() => (updateCmdCopied.value = false), 1500)
  }
}

function attentionTo(item) {
  if (!machine.value || !item?.link) return null
  if (item.link.kind === 'metric' && item.link.domain) {
    return nodeMetricPath(machine.value.id, item.link.domain)
  }
  if (item.link.kind === 'stacks') {
    return { path: nodePath(machine.value.id), hash: '#stacks' }
  }
  return null
}

function translateAttention(item) {
  let title = item.title
  let detail = item.detail
  let m
  if (title === 'Node is offline') title = t('overview.attn.nodeOffline')
  else if (title === 'Podman is unavailable') title = t('overview.attn.podmanUnavailable')
  else if (title === 'Disk usage is high') title = t('overview.attn.diskHigh')
  else if (title === 'Memory usage is high') title = t('overview.attn.memoryHigh')
  else if (title === 'Host temperature is high') title = t('overview.attn.tempHigh')
  else if (title === 'Full pressure stalls') title = t('overview.attn.fullPressure')
  else if (title === 'Host is swapping') title = t('overview.attn.swapping')
  else if ((m = title.match(/^(\d+) stacks? partially running$/))) {
    const count = Number(m[1])
    title = t('overview.attn.partialStacks', { count }, count)
  } else if ((m = title.match(/^(\d+) filesystems? nearly full$/))) {
    const count = Number(m[1])
    title = t('overview.attn.filesystemsFull', { count }, count)
  }

  if (detail === 'No fresh state has arrived from this node in the last few seconds.') {
    detail = t('overview.attn.nodeOfflineDetail')
  } else if (detail === 'The Podman socket did not respond.') {
    detail = t('overview.attn.podmanUnavailableDetail')
  } else if ((m = detail.match(/^(\d+)% of (.*) is used\.$/))) {
    detail = t('overview.attn.diskHighDetail', { percent: Number(m[1]), total: m[2] })
  } else if ((m = detail.match(/^(\d+)% of host memory is in use\.$/))) {
    detail = t('overview.attn.memoryHighDetail', { percent: Number(m[1]) })
  } else if ((m = detail.match(/^Hottest sensor reads (.*)\.$/))) {
    detail = t('overview.attn.tempHighDetail', { value: m[1] })
  } else if ((m = detail.match(/^In (.*) · out (.*)\.$/))) {
    detail = t('overview.attn.swapDetail', { in: m[1], out: m[2] })
  } else if (item.title === 'Full pressure stalls') {
    const labels = {
      CPU: t('overview.attn.cpu'),
      memory: t('overview.attn.memory'),
      'I/O': t('overview.attn.io'),
    }
    detail = detail
      .split(' · ')
      .map((seg) => {
        const part = seg.match(/^(.+) ([\d.]+%)$/)
        if (!part) return seg
        return t('overview.attn.pressureDetailItem', {
          label: labels[part[1]] || part[1],
          percent: part[2],
        })
      })
      .join(' · ')
  } else if (/filesystems? nearly full$/.test(item.title)) {
    detail = detail
      .split(', ')
      .map((seg) => {
        const part = seg.match(/^(.+) at (\d+)%$/)
        return part
          ? t('overview.attn.filesystemDetailItem', {
              mount: part[1],
              percent: Number(part[2]),
            })
          : seg
      })
      .join(', ')
  }
  return { ...item, title, detail }
}

function loadOverviewHistory() {
  if (!state.identity || !machine.value) return
  ensureNodeHistory(machine.value).catch(() => {})
}

watch(() => route.params.id, loadOverviewHistory)
onMounted(loadOverviewHistory)
onBeforeUnmount(() => clearTimeout(updateCopyTimer))
</script>

<template>
  <div v-if="machine" class="no-page">
    <template v-if="snapshot">
      <div v-if="attention.length || updateNotice" class="no-alerts">
        <section v-if="attention.length" class="mv-attn" role="status">
          <div class="mv-attn-icon"><TriangleAlert :size="17" /></div>
          <div class="mv-attn-body">
            <strong>
              {{ attention.length === 1 ? attention[0].title : t('overview.thingsNeedAttention', { count: attention.length }) }}
            </strong>
            <ul class="mv-attn-list">
              <li v-for="(item, index) in attention" :key="index" :class="`tone-${item.tone}`">
                <span class="mv-attn-dot" />
                <RouterLink v-if="attentionTo(item)" :to="attentionTo(item)" class="mv-attn-link">
                  <span>
                    <strong v-if="attention.length > 1">{{ item.title }}:</strong>
                    {{ item.detail }}
                  </span>
                  <ChevronRight :size="12" aria-hidden="true" />
                </RouterLink>
                <span v-else>
                  <strong v-if="attention.length > 1">{{ item.title }}:</strong>
                  {{ item.detail }}
                </span>
              </li>
            </ul>
          </div>
        </section>

        <section
          v-if="updateNotice"
          :class="['no-update-bar', `tone-${updateNotice.tone}`]"
          role="status"
          :aria-label="updateNotice.title"
        >
          <div class="no-update-copy">
            <strong>{{ updateNotice.title }}</strong>
            <span>{{ updateNotice.detail }}</span>
          </div>
          <div class="no-update-actions">
            <code class="no-update-cmd">{{ updateNotice.command }}</code>
            <button type="button" class="ghost small" @click="copyUpdateCmd">
              <Check v-if="updateCmdCopied" :size="12" />
              <Copy v-else :size="12" />
              {{ updateCmdCopied ? t('nodePage.copied') : t('nodePage.copy') }}
            </button>
          </div>
        </section>
      </div>

      <MachineExpiring :machine-id="machine.id" :snapshot="snapshot" :now="state.now" />

      <NodeStacksSection :machine="machine" :snapshot="snapshot" />

      <NodeResourcesSection :machine-id="machine.id" :snapshot="snapshot" />

      <section class="no-section" :aria-label="t('overview.systemTelemetry')">
        <header class="no-section-head">
          <div class="no-section-title">
            <h3>{{ t('overview.systemTelemetry') }}</h3>
          </div>
        </header>
        <div class="no-telemetry-grid">
          <NodeVitalsStrip
            :machine-id="machine.id"
            :snapshot="snapshot"
            :samples="historySamples"
            :now="state.now"
            :online="online"
          />
          <NodeMetricsGrid
            :machine-id="machine.id"
            :snapshot="snapshot"
            :samples="historySamples"
            :now="state.now"
            :online="online"
            :domains="SECONDARY_DOMAINS"
          />
        </div>
      </section>

      <section class="no-section" :aria-label="t('nodePage.networkCard')">
        <header class="no-section-head">
          <div class="no-section-title">
            <h3>{{ t('nodePage.networkCard') }}</h3>
          </div>
        </header>
        <MachineNetwork :snapshot="snapshot" :machine="machine" />
      </section>

      <section class="no-section" :aria-label="t('nodePage.relayCard')">
        <header class="no-section-head">
          <div class="no-section-title">
            <h3>{{ t('nodePage.relayCard') }}</h3>
          </div>
        </header>
        <div class="no-config-grid">
          <MachineRelay :snapshot="snapshot" />
        </div>
      </section>
    </template>

    <p v-else class="empty-inline">
      {{ t('overview.noLiveState') }}
    </p>
  </div>
</template>
