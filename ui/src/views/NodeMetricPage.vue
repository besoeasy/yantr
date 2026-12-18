<script setup>
import { computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Activity,
  ArrowDownUp,
  Container,
  Cpu,
  Gauge,
  HardDrive,
  MemoryStick,
  Microchip,
  Network,
  Server,
  Thermometer,
} from '@lucide/vue'
import HostActivity from '../components/HostActivity.vue'
import HostNetwork from '../components/HostNetwork.vue'
import HostPodman from '../components/HostPodman.vue'
import HostStorage from '../components/HostStorage.vue'
import MachineConsumers from '../components/MachineConsumers.vue'
import MetricHistoryChart from '../components/MetricHistoryChart.vue'
import MachineGpuCard from '../components/MachineGpuCard.vue'
import MachineHostDetails from '../components/MachineHostDetails.vue'
import MachineNetworkCard from '../components/MachineNetworkCard.vue'
import MachinePressureCard from '../components/MachinePressureCard.vue'
import MachineStorageCard from '../components/MachineStorageCard.vue'
import MachineThermalCard from '../components/MachineThermalCard.vue'
import MachineVmCard from '../components/MachineVmCard.vue'
import MetricCard from '../components/MetricCard.vue'
import MetricFactsCard from '../components/MetricFactsCard.vue'
import NodeMetricsNav from '../components/NodeMetricsNav.vue'
import { isOnline, state, loadHistory, loadNodeHistory } from '../composables/useDashboard.js'
import { metricFacts } from '../lib/metricFacts.js'

const route = useRoute()
const { t } = useI18n()

const machine = computed(() => state.machines.find((m) => m.id === route.params.id) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const samples = computed(() =>
  machine.value ? state.history[machine.value.publicKey] || [] : [],
)
const historyLoading = computed(() =>
  machine.value ? !!state.historyLoading[machine.value.publicKey] : false,
)
const historyError = computed(() =>
  machine.value ? state.historyError[machine.value.publicKey] || '' : '',
)
const online = computed(() => (machine.value ? isOnline(machine.value) : false))
const host = computed(() => snapshot.value?.host || {})

const domainId = computed(() => String(route.meta?.domain || route.params.domain || ''))

const ICONS = {
  cpu: Cpu,
  memory: MemoryStick,
  network: Network,
  disk: HardDrive,
  thermal: Thermometer,
  pressure: Gauge,
  gpu: Microchip,
  swap: ArrowDownUp,
  podman: Container,
  host: Server,
}
const icon = computed(() => ICONS[domainId.value] || Server)

// Each domain gets its own single-metric history chart (not the old
// multi-tab chart that mixed CPU/memory/disk/network together).
const chartMetric = computed(() => {
  const id = domainId.value
  if (id === 'cpu') return 'cpu'
  if (id === 'memory') return 'memory'
  if (id === 'disk') return 'disk'
  if (id === 'network') return 'network'
  if (id === 'thermal') return 'temperature'
  if (id === 'pressure') return 'pressure'
  if (id === 'swap') return 'swap'
  return null
})

const facts = computed(() =>
  snapshot.value
    ? metricFacts(domainId.value, {
        snapshot: snapshot.value,
        samples: samples.value,
        now: state.now,
        t,
      })
    : [],
)

// A section is any card on the page. `content` wraps a bare host component in
// a MetricCard so every section keeps the same surface and heading.
const sections = computed(() => {
  const snap = snapshot.value
  if (!snap) return []
  const list = samples.value
  const now = state.now
  const wrapped = (key, title, sectionIcon, content) => ({
    key,
    component: MetricCard,
    props: { title, icon: sectionIcon },
    content,
  })

  const chart = chartMetric.value
    ? {
        key: 'chart',
        component: MetricHistoryChart,
        props: {
          metric: chartMetric.value,
          samples: list,
          now,
          loading: historyLoading.value,
          error: historyError.value,
          title: t('machine.auto.81c0d915'),
          subtitle: t(`metrics.${domainId.value}.hint`),
        },
      }
    : null

  switch (domainId.value) {
    case 'cpu':
      return [
        chart,
        { key: 'consumers', component: MachineConsumers, props: { snapshot: snap } },
      ].filter(Boolean)
    case 'memory':
      return [
        chart,
        { key: 'consumers', component: MachineConsumers, props: { snapshot: snap } },
        { key: 'vm', component: MachineVmCard, props: { snapshot: snap, samples: list, now } },
      ].filter(Boolean)
    case 'network':
      return [
        chart,
        { key: 'network', component: MachineNetworkCard, props: { snapshot: snap } },
        wrapped('links', t('machine.host.network'), Network, {
          component: HostNetwork,
          props: { host: host.value, samples: list },
        }),
      ].filter(Boolean)
    case 'disk':
      return [
        chart,
        { key: 'storage', component: MachineStorageCard, props: { snapshot: snap } },
        wrapped('filesystems', t('machine.host.storage'), HardDrive, {
          component: HostStorage,
          props: { host: host.value, snapshot: snap, samples: list },
        }),
      ].filter(Boolean)
    case 'thermal':
      return [
        chart,
        {
          key: 'thermal',
          component: MachineThermalCard,
          props: { snapshot: snap, samples: list, now },
        },
        { key: 'gpu', component: MachineGpuCard, props: { snapshot: snap } },
      ].filter(Boolean)
    case 'pressure':
      return [
        chart,
        {
          key: 'pressure',
          component: MachinePressureCard,
          props: { snapshot: snap, samples: list, now },
        },
      ].filter(Boolean)
    case 'gpu':
      return [{ key: 'gpu', component: MachineGpuCard, props: { snapshot: snap } }]
    case 'swap':
      return [
        chart,
        { key: 'vm', component: MachineVmCard, props: { snapshot: snap, samples: list, now } },
        wrapped('activity', t('machine.host.activity'), Activity, {
          component: HostActivity,
          props: { samples: list, now },
        }),
      ].filter(Boolean)
    case 'podman':
      return [
        wrapped('podman', t('machine.host.podman'), Container, {
          component: HostPodman,
          props: { host: host.value, podman: host.value.podman_info || null },
        }),
      ]
    case 'host':
      return [
        {
          key: 'details',
          component: MachineHostDetails,
          props: { snapshot: snap, samples: list, now },
        },
      ]
    default:
      return []
  }
})

function loadMetricsHistory() {
  if (!state.identity || !machine.value) return
  loadHistory(machine.value)
  loadNodeHistory(machine.value).catch(() => {})
}

watch(() => route.params.id, loadMetricsHistory)
onMounted(loadMetricsHistory)
</script>

<template>
  <div v-if="machine && snapshot" class="node-tab metric-page">
    <header class="metric-head">
      <span class="tile metric-tile" aria-hidden="true">
        <component :is="icon" :size="17" />
      </span>
      <div class="metric-head-copy">
        <h2>{{ t(`metrics.${domainId}.title`) }}</h2>
        <p class="muted">{{ t(`metrics.${domainId}.hint`) }}</p>
      </div>
      <span :class="['status', { off: !online }]">
        <span :class="online ? 'dot-live' : 'dot-idle'" />
        {{ online ? t('nodePage.online') : t('nodePage.offline') }}
      </span>
    </header>

    <NodeMetricsNav :machine-id="machine.id" />

    <MetricFactsCard v-if="facts.length" :title="t('metrics.live')" :items="facts" />

    <component
      v-for="section in sections"
      :key="section.key"
      :is="section.component"
      v-bind="section.props"
    >
      <component
        v-if="section.content"
        :is="section.content.component"
        v-bind="section.content.props"
      />
    </component>
  </div>

  <p v-else class="empty-inline">{{ t('overview.noLiveState') }}</p>
</template>
