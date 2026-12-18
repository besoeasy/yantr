<script setup>
import { useI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
import {
  Activity,
  ChevronDown,
  Container,
  Cpu,
  HardDrive,
  History,
  Network,
  Server,
  TriangleAlert,
} from '@lucide/vue'
import {
  currentRates,
  deriveActivity,
  diskPercent,
  formatBytes,
  formatClock,
  formatKb,
  formatLoad,
  formatPercent,
  formatRate,
  formatRpm,
  formatTemperature,
  formatUptime,
  formatWatts,
  podmanSecurityChips,
} from '../lib/machineMetrics.js'
import { timeAgo } from '../lib/time.js'
const { t, locale } = useI18n()

const props = defineProps({
  snapshot: { type: Object, default: null },
  samples: { type: Array, default: () => [] },
  now: { type: Number, default: () => Date.now() },
  defaultOpen: { type: Boolean, default: false },
})

const open = ref(props.defaultOpen)
const tab = ref('activity')
const host = computed(() => props.snapshot?.host || {})
const podman = computed(() => host.value.podman_info || null)
const securityChips = computed(() => podmanSecurityChips(podman.value?.security_options))
const activity = computed(() => deriveActivity(props.samples, 40))
const rates = computed(() => currentRates(props.samples))

const tabs = computed(() => [
  { key: 'activity', label: t('machine.host.activity'), icon: Activity },
  { key: 'hardware', label: t('machine.host.hardware'), icon: Cpu },
  { key: 'storage', label: t('machine.host.storage'), icon: HardDrive },
  { key: 'network', label: t('machine.host.network'), icon: Network },
  { key: 'podman', label: t('machine.host.podman'), icon: Container },
])

const hostLine = computed(() => {
  const h = host.value
  const parts = []
  if (h.os_name || h.os) parts.push(h.os_name || h.os)
  if (h.kernel) parts.push(h.kernel)
  if (h.arch) parts.push(h.arch)
  return parts.join(' · ') || t('machine.host.infoFallback')
})

const hardwareRows = computed(() => {
  const h = host.value
  const rows = [
    { label: t('machine.host.hostname'), value: h.hostname || '—', mono: true },
    {
      label: t('machine.host.os'),
      value: h.os_name || h.os || '—',
    },
    { label: t('machine.host.kernel'), value: h.kernel || '—', mono: true },
    { label: t('machine.host.arch'), value: h.arch || '—', mono: true },
    { label: t('machine.host.cpu'), value: h.cpu_model || '—', wide: true },
    { label: t('machine.host.threads'), value: h.cpus != null ? String(h.cpus) : '—' },
    {
      label: t('machine.host.loadAverage'),
      value: `${formatLoad(h.load1)} · ${formatLoad(h.load5)} · ${formatLoad(h.load15)}`,
      mono: true,
    },
    {
      label: t('machine.host.memory'),
      value:
        Number(h.mem_total_kb) > 0
          ? `${formatKb(Number(h.mem_total_kb) - Number(h.mem_available_kb), 1)} / ${formatKb(h.mem_total_kb, 1)}`
          : '—',
    },
    {
      label: t('machine.host.swap'),
      value:
        Number(h.swap_total_kb) > 0
          ? `${formatKb(h.swap_used_kb, 1)} / ${formatKb(h.swap_total_kb, 1)}`
          : t('machine.host.none'),
    },
    { label: t('machine.host.uptime'), value: formatUptime(h.uptime_sec) },
  ]
  if (h.temp_c != null) {
    rows.push({ label: t('machine.host.hotSensor'), value: formatTemperature(h.temp_c, 1), mono: true })
  }
  if (h.fan_rpm != null) {
    rows.push({ label: t('machine.host.fastFan'), value: formatRpm(h.fan_rpm), mono: true })
  }
  const pressure = h.pressure?.ready ? h.pressure : null
  if (pressure) {
    const psi = (entry) =>
      entry?.ready
        ? t('machine.host.psiValue', {
            some: Number(entry.some_avg10 || 0).toFixed(2),
            full: Number(entry.full_avg10 || 0).toFixed(2),
          })
        : '—'
    rows.push({ label: t('machine.host.psiCpu'), value: psi(pressure.cpu), mono: true })
    rows.push({ label: t('machine.host.psiMem'), value: psi(pressure.mem), mono: true })
    rows.push({ label: t('machine.host.psiIo'), value: psi(pressure.io), mono: true, wide: true })
  }
  for (const gpu of h.gpus || []) {
    const bits = []
    if (gpu.busy_pct != null) {
      bits.push(t('machine.host.busyPct', { pct: Math.round(Number(gpu.busy_pct)) }))
    }
    if (gpu.vram_total_bytes) {
      bits.push(
        t('machine.host.vram', {
          used: formatBytes(gpu.vram_used_bytes, 1),
          total: formatBytes(gpu.vram_total_bytes, 1),
        }),
      )
    }
    if (gpu.temp_c != null) bits.push(formatTemperature(gpu.temp_c, 0))
    if (gpu.power_w != null) bits.push(formatWatts(gpu.power_w))
    rows.push({
      label: t('machine.host.gpu', { card: gpu.card }) + (gpu.driver ? ` (${gpu.driver})` : ''),
      value: bits.join(' · ') || '—',
      wide: true,
    })
  }
  if (h.board) {
    if (h.board.vendor) rows.push({ label: t('machine.host.boardVendor'), value: h.board.vendor })
    if (h.board.board) rows.push({ label: t('machine.host.board'), value: h.board.board })
    if (h.board.product) rows.push({ label: t('machine.host.product'), value: h.board.product })
    if (h.board.bios) rows.push({ label: t('machine.host.bios'), value: h.board.bios, wide: true })
  }
  return rows
})

const storageRows = computed(() => {
  const h = host.value
  const r = rates.value
  return [
    { label: t('machine.host.mount'), value: h.disk_mount || '/', mono: true },
    { label: t('machine.host.filesystem'), value: h.disk_fs || t('machine.host.unknown'), mono: true },
    {
      label: t('machine.host.free'),
      value: h.disk_total_bytes ? formatBytes(h.disk_free_bytes, 1) : '—',
    },
    {
      label: t('machine.host.readNow'),
      value: r.diskReadBps == null ? '—' : formatRate(r.diskReadBps),
      mono: true,
    },
    {
      label: t('machine.host.writeNow'),
      value: r.diskWriteBps == null ? '—' : formatRate(r.diskWriteBps),
      mono: true,
    },
    {
      label: t('machine.host.totalRead'),
      value: h.disk_read_bytes ? formatBytes(h.disk_read_bytes, 1) : '—',
    },
    {
      label: t('machine.host.totalWritten'),
      value: h.disk_write_bytes ? formatBytes(h.disk_write_bytes, 1) : '—',
    },
  ]
})

function autoUpdateLabel(value) {
  const v = String(value || '').trim().toLowerCase()
  if (!v) return '—'
  if (v === 'off' || v === 'disabled' || v === 'false' || v === '0') return t('machine.host.autoUpdateOff')
  if (v === 'registry') return t('machine.host.autoUpdateRegistry')
  return v
}

const podmanRows = computed(() => {
  const h = host.value
  const p = podman.value || {}
  const rows = [
    { label: t('machine.host.version'), value: p.version || h.podman_version || '—', mono: true },
    { label: t('machine.host.apiVersion'), value: p.api_version || '—', mono: true },
    { label: t('machine.host.socket'), value: p.socket_path || '—', mono: true, wide: true },
    { label: t('machine.host.hostSocket'), value: h.host_podman_socket || '—', mono: true, wide: true },
    { label: t('machine.host.autoUpdate'), value: autoUpdateLabel(h.auto_update), mono: true },
    { label: t('machine.host.storageDriver'), value: p.driver || '—', mono: true },
    {
      label: t('machine.host.rootless'),
      value: p.rootless != null ? (p.rootless ? t('machine.host.yes') : t('machine.host.no')) : '—',
    },
    { label: t('machine.host.cgroup'), value: [p.cgroup_manager, p.cgroup_version].filter(Boolean).join(' · ') || '—' },
    { label: t('machine.host.eventLogger'), value: p.event_logger || '—', mono: true },
    { label: t('machine.host.database'), value: p.database_backend || '—', mono: true },
    { label: t('machine.host.networkBackend'), value: p.network_backend || '—', mono: true },
    { label: t('machine.host.containers'), value: p.containers != null ? String(p.containers) : '—' },
    { label: t('machine.host.images'), value: p.images != null ? String(p.images) : '—' },
    { label: t('machine.host.rootDir'), value: p.root_dir || '—', mono: true, wide: true },
    { label: t('machine.host.runRoot'), value: p.run_root || '—', mono: true, wide: true },
  ]
  return rows
})

function ago(ts) {
  return timeAgo(ts, props.now)
}

function selectTab(key) {
  tab.value = key
}

</script>

<template>
  <section class="mv-card mv-host mv-reveal" style="--i: 8" :aria-label="t('machine.auto.dca507fe')">
    <button
      type="button"
      class="mv-host-toggle"
      :aria-expanded="open"
      aria-controls="mv-host-panel"
      @click="open = !open"
    >
      <span class="tile"><Server :size="16" /></span>
      <span class="mv-host-summary">
        <span class="mv-title-row">
          <span class="mv-eyebrow">{{ t('machine.auto.dca507fe') }}</span>
          <span v-if="host.podman_ok" class="mv-state is-up">
            <span class="dot-live" /> {{ t('machine.auto.d5892c43') }} </span>
          <span v-else class="mv-state is-down">
            <span class="dot-idle" /> {{ t('machine.auto.6b28643a') }} </span>
        </span>
        <span class="mv-card-sub">{{ hostLine }}</span>
      </span>
      <span class="mv-host-tabs-hint">{{ t('machine.auto.20824270') }}</span>
      <span class="mv-host-chevron" :class="{ open }"><ChevronDown :size="16" /></span>
    </button>

    <div
      id="mv-host-panel"
      class="mv-host-collapse"
      :class="{ open }"
      :aria-hidden="!open"
    >
      <div class="mv-host-inner">
        <div class="mv-tabs" role="tablist" :aria-label="t('machine.auto.43dea5ad')">
          <button
            v-for="t in tabs"
            :key="t.key"
            type="button"
            role="tab"
            class="mv-tab-btn"
            :aria-selected="tab === t.key"
            :class="{ active: tab === t.key }"
            @click="selectTab(t.key)"
          >
            <component :is="t.icon" :size="12" />
            {{ t.label }}
          </button>
        </div>

        <Transition name="mv-tab" mode="out-in">
          <div :key="tab" class="mv-host-panel" role="tabpanel">
            <template v-if="tab === 'activity'">
              <ol v-if="activity.length" class="mv-timeline">
                <li v-for="ev in activity" :key="ev.key" class="mv-time-item">
                  <span :class="['mv-time-dot', `tone-${ev.tone}`]" />
                  <div class="mv-time-main">
                    <div class="mv-time-title">{{ ev.title }}</div>
                    <div class="mv-time-detail">{{ ev.detail }}</div>
                  </div>
                  <time
                    class="mv-time-clock"
                    :title="new Date(ev.t).toLocaleString(locale)"
                  >
                    {{ ago(ev.t) }}
                    <span>{{ formatClock(ev.t) }}</span>
                  </time>
                </li>
              </ol>
              <div v-else class="mv-empty-mini">
                <History :size="16" />
                <p>{{ t('machine.auto.c3e47125') }}</p>
              </div>
            </template>

            <template v-else-if="tab === 'hardware'">
              <dl class="mv-kv">
                <div v-for="row in hardwareRows" :key="row.label" :class="{ wide: row.wide }">
                  <dt>{{ row.label }}</dt>
                  <dd :class="{ mono: row.mono }">{{ row.value }}</dd>
                </div>
              </dl>
              <p v-if="!host.board" class="mv-note"> {{ t('machine.auto.a498fbcf') }} </p>
            </template>

            <template v-else-if="tab === 'storage'">
              <div v-if="host.disk_total_bytes" class="mv-storage-summary">
                <div class="mv-storage-figure">
                  <strong class="mv-num">{{ formatBytes(host.disk_used_bytes, 1) }}</strong>
                  <span class="mv-num">/ {{ formatBytes(host.disk_total_bytes, 1) }}</span>
                  <span class="pill">{{ formatPercent(diskPercent(snapshot), 0) }} {{ t('machine.auto.192a5675') }}</span>
                </div>
                <div class="mv-meter" aria-hidden="true">
                  <span :style="{ '--w': `${diskPercent(snapshot)}%` }" />
                </div>
              </div>
              <p v-else class="mv-note"> {{ t('machine.auto.a0f27fae') }} </p>
              <dl class="mv-kv">
                <div v-for="row in storageRows" :key="row.label">
                  <dt>{{ row.label }}</dt>
                  <dd :class="{ mono: row.mono }">{{ row.value }}</dd>
                </div>
              </dl>
              <div v-if="host.disks?.length" class="mv-table-wrap">
                <table class="mv-table">
                  <thead>
                    <tr>
                      <th>{{ t('machine.auto.25ee0959') }}</th>
                      <th>{{ t('machine.auto.092fe85f') }}</th>
                      <th class="mv-num">{{ t('machine.auto.02c0e4a1') }}</th>
                      <th class="mv-num">{{ t('machine.auto.7adb6736') }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="disk in host.disks" :key="disk.mount">
                      <td class="mono">{{ disk.mount }}</td>
                      <td>{{ disk.fs_type || '—' }}</td>
                      <td class="mv-num">
                        {{ formatBytes(disk.used_bytes, 1) }} / {{ formatBytes(disk.total_bytes, 1) }}
                      </td>
                      <td class="mv-num">{{ formatPercent(disk.used_pct, 0) }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <div v-if="host.disk_io_devices?.length" class="mv-table-wrap">
                <table class="mv-table">
                  <thead>
                    <tr>
                      <th>{{ t('machine.auto.a5a74a6d') }}</th>
                      <th class="mv-num">{{ t('machine.auto.852b438f') }}</th>
                      <th class="mv-num">{{ t('machine.auto.4a489327') }}</th>
                      <th class="mv-num">{{ t('machine.auto.4c31156e') }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="dev in host.disk_io_devices" :key="dev.device">
                      <td class="mono">{{ dev.device }}</td>
                      <td class="mv-num">{{ formatRate(dev.read_bps) }}</td>
                      <td class="mv-num">{{ formatRate(dev.write_bps) }}</td>
                      <td class="mv-num">{{ formatPercent(dev.util_pct, 0) }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </template>

            <template v-else-if="tab === 'network'">
              <div class="mv-net-rates">
                <div>
                  <span class="mv-kv-label">{{ t('machine.auto.df6a4708') }}</span>
                  <strong class="mv-num">{{ formatRate(rates.netRxBps) }}</strong>
                  <small class="mv-num">{{ t('machine.auto.b25928c6') }} {{ formatBytes(host.net_rx_bytes, 1) }}</small>
                </div>
                <div>
                  <span class="mv-kv-label">{{ t('machine.auto.08b7dd2a') }}</span>
                  <strong class="mv-num">{{ formatRate(rates.netTxBps) }}</strong>
                  <small class="mv-num">{{ t('machine.auto.b25928c6') }} {{ formatBytes(host.net_tx_bytes, 1) }}</small>
                </div>
              </div>
              <div v-if="host.net_interfaces?.length" class="mv-table-wrap">
                <table class="mv-table">
                  <thead>
                    <tr>
                      <th>{{ t('machine.auto.7b4db7ef') }}</th>
                      <th>{{ t('machine.auto.d0517071') }}</th>
                      <th class="mv-num">{{ t('machine.auto.7ec139ab') }}</th>
                      <th class="mv-num">{{ t('machine.auto.353f1834') }}</th>
                      <th class="mv-num">{{ t('machine.auto.27548c4f') }}</th>
                      <th class="mv-num">{{ t('machine.auto.35f49dcf') }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="iface in host.net_interfaces" :key="iface.name">
                      <td class="mono">
                        {{ iface.name }}
                        <small v-if="iface.oper_state" class="mv-io-queue">
                          {{ iface.oper_state }}
                        </small>
                      </td>
                      <td class="mono">
                        {{
                          [iface.speed_mbps ? `${iface.speed_mbps} Mbps` : '', iface.duplex]
                            .filter(Boolean)
                            .join(' · ') || '—'
                        }}
                      </td>
                      <td class="mv-num">{{ formatRate(iface.rx_bps) }}</td>
                      <td class="mv-num">{{ formatRate(iface.tx_bps) }}</td>
                      <td class="mv-num">{{ formatBytes(iface.rx_bytes, 1) }}</td>
                      <td class="mv-num">{{ formatBytes(iface.tx_bytes, 1) }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <p v-else class="mv-note">{{ t('machine.auto.7bf69669') }}</p>
            </template>

            <template v-else-if="tab === 'podman'">
              <div v-if="!host.podman_ok" class="mv-alert">
                <TriangleAlert :size="15" />
                <div>
                  <strong>{{ t('machine.auto.edc83a59') }}</strong>
                  <p>{{ host.podman_error || t('machine.host.podmanSocketFallback') }}</p>
                </div>
              </div>
              <dl v-else class="mv-kv">
                <div
                  v-for="row in podmanRows"
                  :key="row.label"
                  :class="{ wide: row.wide }"
                >
                  <dt>{{ row.label }}</dt>
                  <dd :class="{ mono: row.mono }">{{ row.value }}</dd>
                </div>
              </dl>
              <div v-if="host.podman_ok && podman" class="mv-chip-row">
                <span :class="['pill', podman.seccomp_enabled ? 'ok' : '']"> {{ t('machine.auto.fa7cb1c0') }} {{ podman.seccomp_enabled ? t('machine.host.on') : t('machine.host.off') }}
                </span>
                <span :class="['pill', podman.selinux_enabled ? 'ok' : '']"> {{ t('machine.auto.dd5c47ec') }} {{ podman.selinux_enabled ? t('machine.host.on') : t('machine.host.off') }}
                </span>
                <span :class="['pill', podman.apparmor_enabled ? 'ok' : '']"> {{ t('machine.auto.d482c406') }} {{ podman.apparmor_enabled ? t('machine.host.on') : t('machine.host.off') }}
                </span>
                <span
                  v-for="chip in securityChips"
                  :key="chip"
                  class="chip"
                >
                  {{ chip }}
                </span>
              </div>
              <p v-if="host.podman_ok && !podman" class="mv-note"> {{ t('machine.auto.4aa3cf07') }} </p>
            </template>
          </div>
        </Transition>
      </div>
    </div>
  </section>
</template>
