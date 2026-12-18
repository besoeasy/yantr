<script setup>
import { computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { RefreshCw, TriangleAlert } from '@lucide/vue'
import { attentionItems } from '../lib/machineMetrics.js'
import { imageStatus } from '../lib/buildInfo.js'
import MachineRelay from '../components/MachineRelay.vue'
import MachineNetwork from '../components/MachineNetwork.vue'
import MachineExpiring from '../components/MachineExpiring.vue'
import NodeMetricsGrid from '../components/NodeMetricsGrid.vue'
import { isOnline, state, loadHistory, loadNodeHistory } from '../composables/useDashboard.js'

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

// The node stamps its image build time; the panel knows its own. A recent
// image with a newer panel build is just a pending auto-update, but an image
// older than two days means the auto-update timer is not doing its job.
const updateNotice = computed(() => {
  const status = imageStatus(snapshot.value?.build_time, state.now)
  if (status.level === 'stale') {
    return {
      tone: 'warn',
      title: t('nodePage.updateStaleTitle', { days: Math.max(status.days, 2) }),
      detail: t('nodePage.updateStaleDetail'),
      command: 'podman auto-update',
    }
  }
  if (status.level === 'outdated') {
    return {
      tone: 'info',
      title: t('nodePage.updateOutdatedTitle'),
      detail: t('nodePage.updateOutdatedDetail'),
      command: 'podman auto-update',
    }
  }
  return null
})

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
  loadHistory(machine.value)
  // The node keeps its own hour of vitals, so the metric cards have complete
  // rates and history even when few state events are retained.
  loadNodeHistory(machine.value).catch(() => {})
}

watch(() => route.params.id, loadOverviewHistory)
onMounted(loadOverviewHistory)
</script>

<template>
  <div v-if="snapshot" class="node-tab">
    <section v-if="attention.length" class="mv-attn" role="status">
      <div class="mv-attn-icon"><TriangleAlert :size="17" /></div>
      <div class="mv-attn-body">
        <strong>
          {{ attention.length === 1 ? attention[0].title : t('overview.thingsNeedAttention', { count: attention.length }) }}
        </strong>
        <ul class="mv-attn-list">
          <li v-for="(item, index) in attention" :key="index" :class="`tone-${item.tone}`">
            <span class="mv-attn-dot" />
            <span>
              <strong v-if="attention.length > 1">{{ item.title }}:</strong>
              {{ item.detail }}
            </span>
          </li>
        </ul>
      </div>
    </section>

    <section
      v-if="updateNotice"
      :class="['mv-attn', 'mv-update', `tone-${updateNotice.tone}`]"
      role="status"
    >
      <div class="mv-attn-icon"><RefreshCw :size="17" /></div>
      <div class="mv-attn-body">
        <strong>{{ updateNotice.title }}</strong>
        <p class="mv-update-detail">{{ updateNotice.detail }}</p>
        <code class="mv-update-cmd">{{ updateNotice.command }}</code>
      </div>
    </section>

    <NodeMetricsGrid
      :machine-id="machine.id"
      :snapshot="snapshot"
      :samples="historySamples"
      :now="state.now"
      :online="online"
    />

    <MachineExpiring :snapshot="snapshot" :now="state.now" />

    <div class="mv-relay-row">
      <MachineNetwork :snapshot="snapshot" :machine="machine" />
      <MachineRelay :snapshot="snapshot" />
    </div>
  </div>

  <p v-else class="empty-inline">
    {{ t('overview.noLiveState') }}
  </p>
</template>
