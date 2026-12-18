<script setup>
import { computed, onBeforeUnmount, onMounted, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Layers, Plus, Server, TriangleAlert } from '@lucide/vue'
import { resolveStackPorts } from '../lib/stackPorts.js'
import { attentionItems, formatLoad, formatUptime } from '../lib/machineMetrics.js'
import MachineVitals from '../components/MachineVitals.vue'
import MachineChart from '../components/MachineChart.vue'
import MachineConsumers from '../components/MachineConsumers.vue'
import MachineHostDetails from '../components/MachineHostDetails.vue'
import MachineTelemetry from '../components/MachineTelemetry.vue'
import MachineRelay from '../components/MachineRelay.vue'
import MachineStackCard from '../components/MachineStackCard.vue'
import MachineExpiring from '../components/MachineExpiring.vue'
import { useMachineOps } from '../composables/useMachineOps.js'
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
const historyLoading = computed(() =>
  machine.value ? !!state.historyLoading[machine.value.publicKey] : false,
)
const historyError = computed(() =>
  machine.value ? state.historyError[machine.value.publicKey] || '' : '',
)

const attention = computed(() =>
  attentionItems(snapshot.value, online.value).map(translateAttention),
)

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

// Hardware identity next to the live vitals: the split panel says what machine
// is loaded, the vitals say how loaded it is right now.
function oneLine(value) {
  return String(value ?? '').replace(/\s+/g, ' ').trim()
}

const hostSummary = computed(() => {
  const h = snapshot.value?.host || {}
  const hostname = oneLine(h.hostname) || oneLine(machine.value?.name) || '—'
  const osLine =
    oneLine([h.os_name || h.os, h.arch].filter(Boolean).join(' · ')) || t('overview.hostMachine')
  const podmanOK = !!h.podman_ok
  return {
    hostname,
    osLine,
    kernel: oneLine(h.kernel) || '—',
    processor: oneLine(h.cpu_model) || '—',
    podmanOK,
    podmanValue: podmanOK
      ? oneLine(h.podman_version) || t('overview.connected')
      : t('overview.unavailable'),
    podmanNote: podmanOK
      ? t('overview.socketConnected')
      : oneLine(h.podman_error) || t('overview.socketUnreachable'),
    cpuValue: h.cpus ? t('overview.threads', { count: h.cpus }) : '—',
    cpuNote: t('overview.loadValue', { load: formatLoad(h.load1) }),
    uptimeValue: formatUptime(h.uptime_sec),
    uptimeNote: oneLine([h.os || '', h.arch || ''].filter(Boolean).join(' · ')) || '—',
  }
})

const { busy, stackAction } = useMachineOps(() => machine.value)

const stackPortsById = computed(() => {
  const out = {}
  for (const stack of snapshot.value?.stacks || []) {
    out[stack.id] = resolveStackPorts(snapshot.value, stack)
  }
  return out
})

let historyTimer = null

function refreshHistory(force = false) {
  if (!state.identity || !machine.value) return
  loadHistory(machine.value, { force })
}

function startHistoryLoop() {
  stopHistoryLoop()
  refreshHistory()
  // The node keeps its own hour of vitals, so the chart stays complete even
  // when few state events are retained. One request per visit is enough; the
  // open page adds fresh samples as state arrives.
  if (machine.value) loadNodeHistory(machine.value).catch(() => {})
  historyTimer = setInterval(() => refreshHistory(), 30000)
}

function stopHistoryLoop() {
  if (historyTimer) {
    clearInterval(historyTimer)
    historyTimer = null
  }
}

watch(() => route.params.id, startHistoryLoop)
onMounted(startHistoryLoop)
onBeforeUnmount(stopHistoryLoop)
</script>

<template>
  <div v-if="snapshot" class="node-tab">
    <div class="mv-sec-head">
      <div class="mv-title-row">
        <h3 class="mv-eyebrow">{{ t('overview.stacks') }}</h3>
        <span class="count">{{ snapshot.stacks?.length || 0 }}</span>
        <span class="mv-card-sub mv-inline-sub">{{ t('overview.stacksHint') }}</span>
      </div>
      <RouterLink
        v-if="snapshot.stacks?.length"
        :to="`/nodes/${machine.id}/deploy`"
        class="ghost small"
      >
        <Plus :size="12" />
        {{ t('overview.newStack') }}
      </RouterLink>
    </div>

    <div v-if="!snapshot.stacks?.length" class="mv-card mv-empty">
      <div class="tile big"><Layers :size="20" /></div>
      <div>
        <strong>{{ t('overview.noStacks') }}</strong>
        <p class="muted tiny">{{ t('overview.noStacksHint') }}</p>
      </div>
      <RouterLink :to="`/nodes/${machine.id}/deploy`" class="primary small">
        <Plus :size="13" />
        {{ t('overview.deployStack') }}
      </RouterLink>
    </div>
    <div v-else class="mv-stack-grid">
      <MachineStackCard
        v-for="(stack, index) in snapshot.stacks"
        :key="stack.id"
        :stack="stack"
        :ports="stackPortsById[stack.id] || []"
        :busy="busy"
        :index="index"
        :now="state.now"
        @stack-action="stackAction"
      />
    </div>

    <MachineVitals :snapshot="snapshot" :samples="historySamples" :now="state.now" />

    <section class="mv-metal" :aria-label="t('overview.hardwareSummary')">
      <div class="mv-metal-main">
        <div class="mv-metal-id">
          <span class="tile mv-metal-ico" aria-hidden="true"><Server :size="16" /></span>
          <div class="mv-metal-id-text">
            <strong class="mv-metal-host" :title="`${hostSummary.hostname} · ${hostSummary.osLine}`">
              {{ hostSummary.hostname }}
            </strong>
            <span class="mv-metal-os" :title="hostSummary.osLine">{{ hostSummary.osLine }}</span>
          </div>
        </div>
        <div class="mv-metal-specs">
          <div class="mv-metal-spec" :title="t('overview.kernelTitle', { value: hostSummary.kernel })">
            <span class="mv-metal-label">{{ t('overview.kernel') }}</span>
            <span class="mv-metal-value mono">{{ hostSummary.kernel }}</span>
          </div>
          <div class="mv-metal-spec" :title="t('overview.processorTitle', { value: hostSummary.processor })">
            <span class="mv-metal-label">{{ t('overview.processor') }}</span>
            <span class="mv-metal-value">{{ hostSummary.processor }}</span>
          </div>
        </div>
      </div>

      <div class="mv-metal-stats">
        <div
          class="mv-metal-stat"
          :title="t('overview.podmanTitle', { value: hostSummary.podmanValue, note: hostSummary.podmanNote })"
        >
          <span class="mv-metal-label">Podman</span>
          <span class="mv-metal-value with-dot">
            <span :class="['mv-metal-dot', hostSummary.podmanOK ? 'ok' : 'error']" />
            <span class="mv-metal-value-text">{{ hostSummary.podmanValue }}</span>
          </span>
          <span class="mv-metal-note">{{ hostSummary.podmanNote }}</span>
        </div>
        <div
          class="mv-metal-stat"
          :title="t('overview.cpuTitle', { value: hostSummary.cpuValue, note: hostSummary.cpuNote })"
        >
          <span class="mv-metal-label">CPU</span>
          <span class="mv-metal-value">{{ hostSummary.cpuValue }}</span>
          <span class="mv-metal-note">{{ hostSummary.cpuNote }}</span>
        </div>
        <div
          class="mv-metal-stat"
          :title="t('overview.uptimeTitle', { value: hostSummary.uptimeValue, note: hostSummary.uptimeNote })"
        >
          <span class="mv-metal-label">{{ t('overview.uptime') }}</span>
          <span class="mv-metal-value">{{ hostSummary.uptimeValue }}</span>
          <span class="mv-metal-note">{{ hostSummary.uptimeNote }}</span>
        </div>
      </div>
    </section>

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

    <MachineExpiring :snapshot="snapshot" :now="state.now" />

    <div class="mv-main-grid">
      <MachineChart
        :samples="historySamples"
        :now="state.now"
        :loading="historyLoading"
        :error="historyError"
      />
      <MachineConsumers :snapshot="snapshot" />
    </div>

    <MachineTelemetry :snapshot="snapshot" :samples="historySamples" :now="state.now" />

    <MachineRelay :snapshot="snapshot" />

    <MachineHostDetails
      :snapshot="snapshot"
      :samples="historySamples"
      :now="state.now"
    />
  </div>

  <p v-else class="empty-inline">
    {{ t('overview.noLiveState') }}
  </p>
</template>
