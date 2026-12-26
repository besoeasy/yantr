<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  AlertTriangle,
  ArrowUpRight,
  Clock,
  Layers,
  RadioTower,
  RefreshCw,
} from '@lucide/vue'
import { formatPercent, formatUptime } from '../lib/machineMetrics.js'
import { nodePath } from '../lib/routes.js'
import MachineSpark from './MachineSpark.vue'
import FleetNodeMenu from './FleetNodeMenu.vue'

const props = defineProps({
  entry: { type: Object, required: true },
})

const emit = defineEmits(['open', 'remove'])
const { t } = useI18n()

const machine = computed(() => props.entry.machine)
const status = computed(() => props.entry.health?.status || 'offline')
const sparkTone = computed(() => {
  if (!props.entry.online) return 'offline'
  const cpu = props.entry.meters.find((m) => m.key === 'cpu')
  return cpu?.tone || ''
})

const envLine = computed(() => {
  const host = props.entry.snapshot?.host || props.entry.summary?.host
  if (!host) {
    return props.entry.machine.lastSeen ? t('nodes.waitingCheckin') : t('nodes.notConnected')
  }
  const parts = []
  if (props.entry.osLabel) parts.push(props.entry.osLabel)
  if (host.arch) parts.push(host.arch)
  if (host.podman_ok && host.podman_version) {
    parts.push(t('nodes.podmanVersion', { version: host.podman_version }))
  }
  if (Number(host.uptime_sec) > 0 && props.entry.online) {
    parts.push(t('nodes.uptimeShort', { uptime: formatUptime(host.uptime_sec) }))
  }
  return parts.join(' · ') || t('nodes.unknownHost')
})

const issueChips = computed(() => {
  const chips = []
  for (const issue of props.entry.health?.issues || []) {
    if (issue.kind === 'offline') continue
    if (issue.kind === 'podman_down') {
      chips.push({ key: issue.kind, tone: 'danger', icon: 'alert', label: t('nodes.issue.podmanDown') })
    } else if (issue.kind === 'disk_high' || issue.kind === 'disk_warn') {
      chips.push({ key: issue.kind, tone: issue.tone, icon: 'alert', label: t('nodes.issue.disk', { n: issue.value }) })
    } else if (issue.kind === 'memory_high' || issue.kind === 'memory_warn') {
      chips.push({ key: issue.kind, tone: issue.tone, icon: 'alert', label: t('nodes.issue.memory', { n: issue.value }) })
    } else if (issue.kind === 'cpu_high' || issue.kind === 'cpu_warn') {
      chips.push({ key: issue.kind, tone: issue.tone, icon: 'alert', label: t('nodes.issue.cpu', { n: issue.value }) })
    } else if (issue.kind === 'temp_high' || issue.kind === 'temp_warn') {
      chips.push({ key: issue.kind, tone: issue.tone, icon: 'alert', label: t('nodes.issue.temp', { n: issue.value }) })
    } else if (issue.kind === 'stack_partial') {
      chips.push({ key: issue.kind, tone: 'warn', icon: 'layers', label: t('nodes.issue.stackPartial', { n: issue.value }) })
    } else if (issue.kind === 'image_stale') {
      chips.push({
        key: issue.kind,
        tone: 'warn',
        icon: 'refresh',
        label: t('nodes.updateStaleBadge'),
        title: props.entry.updateBadge?.title || '',
      })
    } else if (issue.kind === 'image_outdated') {
      chips.push({
        key: issue.kind,
        tone: 'info',
        icon: 'refresh',
        label: t('nodes.updateBadge'),
        title: props.entry.updateBadge?.title || '',
      })
    }
  }
  return chips
})
</script>

<template>
  <RouterLink
    :to="nodePath(machine.id)"
    :class="['fcard', status, { offline: !entry.online }]"
  >
    <header class="fcard-head">
      <div class="fcard-id-block">
        <div class="fcard-title-row">
          <span :class="['fcard-dot', status]" aria-hidden="true" />
          <h3 class="fcard-name">{{ machine.name }}</h3>
          <span v-if="entry.hostLabel" class="fcard-host" :title="entry.hostLabel">
            {{ entry.hostLabel }}
          </span>
        </div>
        <div class="fcard-sub" :title="[entry.ip, ...entry.capacity, envLine].filter(Boolean).join(' · ')">
          <span v-if="entry.ip" class="fcard-ip">{{ entry.ip }}</span>
          <span v-if="entry.ip && (entry.capacity.length || envLine)" aria-hidden="true">·</span>
          <span class="fcard-sub-text">
            <span v-if="entry.capacity.length" class="mono">{{ entry.capacity.join(' · ') }}</span>
            <span v-if="entry.capacity.length && envLine"> · </span>
            <span>{{ envLine }}</span>
          </span>
        </div>
      </div>

      <div class="fcard-head-actions">
        <span :class="['fcard-status-pill', status]">
          {{ t(`nodes.health.${status}`) }}
        </span>
        <FleetNodeMenu
          :machine="machine"
          :ip="entry.ip"
          @open="emit('open', $event)"
          @remove="emit('remove', $event)"
        />
      </div>
    </header>

    <div v-if="entry.relay || issueChips.length" class="fcard-chips">
      <span
        v-if="entry.relay"
        :class="['fchip', entry.relay.status]"
        :title="entry.relay.title"
      >
        <RadioTower :size="10" />
        <span>{{ entry.relay.label }}</span>
      </span>
      <span
        v-for="chip in issueChips"
        :key="chip.key"
        :class="['fchip', chip.tone]"
        :title="chip.title || chip.label"
      >
        <AlertTriangle v-if="chip.icon === 'alert'" :size="10" />
        <Layers v-else-if="chip.icon === 'layers'" :size="10" />
        <RefreshCw v-else :size="10" />
        <span>{{ chip.label }}</span>
      </span>
    </div>

    <div class="fcard-telemetry">
      <div v-if="!entry.online && machine.lastSeen" class="fcard-stale-banner">
        <Clock :size="10" />
        <span>{{ t('nodes.lastSnapshot', { age: entry.lastSeenLabel }) }}</span>
      </div>

      <div class="fcard-spark-row">
        <span class="fcard-spark-label">{{ t('machine.vitals.cpu') }}</span>
        <div v-if="entry.sparkPoints.length" :class="['fcard-spark', sparkTone]">
          <MachineSpark
            :points="entry.sparkPoints"
            :min="0"
            :max="100"
            :height="30"
            :aria-label="t('machine.vitals.cpu')"
          />
        </div>
        <div v-else class="fcard-spark-empty" aria-hidden="true" />
      </div>

      <div v-if="entry.meters.length" class="fcard-gauges">
        <div
          v-for="meter in entry.meters"
          :key="meter.key"
          :class="['fcard-gauge', meter.tone]"
          :title="meter.detail ? `${t(`machine.vitals.${meter.key}`)}: ${meter.detail}` : t(`machine.vitals.${meter.key}`)"
        >
          <div class="fcard-gauge-head">
            <span class="fcard-gauge-label">{{ t(`machine.vitals.${meter.key}`) }}</span>
            <strong class="fcard-gauge-val">{{ entry.online ? formatPercent(meter.percent, 0) : '—' }}</strong>
          </div>
          <div class="fcard-meter-track">
            <i :style="{ width: `${entry.online ? meter.percent : 0}%` }" />
          </div>
        </div>
      </div>
      <div v-else class="fcard-no-telemetry">
        {{ t('nodes.noTelemetryYet') }}
      </div>
    </div>

    <footer class="fcard-foot">
      <div class="fcard-stat">
        <span class="fcard-stat-k">{{ t('nodes.containers') }}</span>
        <span class="fcard-stat-v">
          {{ entry.stat?.containers ?? '—' }}
          <small v-if="entry.stat?.running">· {{ t('nodes.up', { n: entry.stat.running }) }}</small>
        </span>
      </div>
      <div class="fcard-stat">
        <span class="fcard-stat-k">{{ t('nodes.stacks') }}</span>
        <span class="fcard-stat-v">{{ entry.stat?.stacks ?? '—' }}</span>
      </div>
      <div class="fcard-stat">
        <span class="fcard-stat-k">{{ t('nodes.lastSeen') }}</span>
        <span class="fcard-stat-v">{{ entry.lastSeenLabel }}</span>
      </div>
      <span class="fcard-open" aria-hidden="true">
        <ArrowUpRight :size="15" />
      </span>
    </footer>
  </RouterLink>
</template>
