// One-line facts for each host metric page: the numbers the widget would
// show, before the domain's full cards take over. Labels and values are
// already translated here, so the page only renders rows.
import {
  currentRates,
  diskPercent,
  formatBytes,
  formatKb,
  formatLoad,
  formatPercent,
  formatRate,
  formatTemperature,
  formatUptime,
  memoryPercent,
  memoryUsedKb,
} from './machineMetrics.js'

function row(key, label, value, note = '') {
  return { key, label, value: value || '—', note }
}

export function metricFacts(domain, { snapshot, samples = [], t }) {
  const h = snapshot?.host || {}
  const rates = currentRates(samples)
  const yes = t('machine.host.yes')
  const no = t('machine.host.no')

  switch (domain) {
    case 'cpu':
      return [
        row('cpu', t('machine.vitals.cpu'), formatPercent(h.cpu_percent)),
        row(
          'load',
          t('metrics.labels.load'),
          `${formatLoad(h.load1)} · ${formatLoad(h.load5)} · ${formatLoad(h.load15)}`,
        ),
        row('threads', t('machine.host.threads'), String(h.cpus ?? '—')),
        row('uptime', t('machine.host.uptime'), formatUptime(h.uptime_sec)),
      ]
    case 'memory':
      return [
        row(
          'used',
          t('machine.vitals.memory'),
          formatPercent(memoryPercent(snapshot)),
          `${formatKb(memoryUsedKb(snapshot))} / ${formatKb(h.mem_total_kb)}`,
        ),
        row('available', t('metrics.labels.available'), formatKb(h.mem_available_kb)),
        row('cached', t('metrics.labels.cached'), formatKb(h.cached_kb)),
        row(
          'swap',
          t('machine.host.swap'),
          `${formatKb(h.swap_used_kb)} / ${formatKb(h.swap_total_kb)}`,
        ),
      ]
    case 'network':
      return [
        row('rx', t('metrics.labels.receive'), formatRate(rates.netRxBps)),
        row('tx', t('metrics.labels.send'), formatRate(rates.netTxBps)),
        row('ifaces', t('metrics.labels.interfaces'), String((h.net_interfaces || []).length)),
        row('hostname', t('machine.host.hostname'), h.hostname),
      ]
    case 'disk':
      return [
        row(
          'used',
          t('machine.vitals.disk'),
          formatPercent(diskPercent(snapshot)),
          `${formatBytes(h.disk_used_bytes)} / ${formatBytes(h.disk_total_bytes)}`,
        ),
        row('read', t('metrics.labels.read'), formatRate(rates.diskReadBps)),
        row('write', t('metrics.labels.write'), formatRate(rates.diskWriteBps)),
        row('filesystems', t('metrics.labels.filesystems'), String((h.disks || []).length)),
      ]
    case 'thermal':
      return [
        row('temp', t('machine.host.hotSensor'), formatTemperature(h.temp_c)),
        row(
          'fan',
          t('machine.host.fastFan'),
          h.fan_rpm == null ? '—' : `${Math.round(h.fan_rpm)} rpm`,
        ),
        row('sensors', t('metrics.labels.sensors'), String((h.sensors || []).length)),
      ]
    case 'pressure': {
      const pressure = h.pressure
      if (!pressure?.ready) return []
      const some = (entry) =>
        entry?.ready ? `${Number(entry.some_avg10 || 0).toFixed(2)}%` : '—'
      return [
        row('cpu', t('machine.host.psiCpu'), some(pressure.cpu)),
        row('mem', t('machine.host.psiMem'), some(pressure.mem)),
        row('io', t('machine.host.psiIo'), some(pressure.io)),
      ]
    }
    case 'gpu': {
      const gpus = h.gpus || []
      const first = gpus[0]
      if (first) {
        return [
          row(
            'vram',
            t('metrics.labels.vram'),
            `${formatBytes(first.vram_used_bytes)} / ${formatBytes(first.vram_total_bytes)}`,
          ),
          row('temp', t('metrics.labels.temperature'), formatTemperature(first.temp_c)),
          row('gpus', t('metrics.labels.gpuCount'), String(gpus.length)),
        ]
      }
      return [row('gpus', t('metrics.labels.gpuCount'), String(gpus.length))]
    }
    case 'swap': {
      const vm = h.vm || {}
      return [
        row(
          'used',
          t('machine.host.swap'),
          `${formatKb(h.swap_used_kb)} / ${formatKb(h.swap_total_kb)}`,
        ),
        row('swapIn', t('metrics.labels.swapIn'), formatRate(vm.swap_in_bps)),
        row('swapOut', t('metrics.labels.swapOut'), formatRate(vm.swap_out_bps)),
        row('dirty', t('metrics.labels.dirty'), formatBytes(vm.dirty_bytes)),
        row('writeback', t('metrics.labels.writeback'), formatBytes(vm.writeback_bytes)),
      ]
    }
    case 'podman': {
      const info = h.podman_info || {}
      return [
        row('version', t('machine.host.version'), h.podman_version),
        row('rootless', t('machine.host.rootless'), info.rootless ? yes : no),
        row('socket', t('machine.host.socket'), info.socket_path || h.host_podman_socket),
        row('images', t('machine.host.images'), String(info.images ?? '—')),
      ]
    }
    case 'host': {
      const board = h.board || {}
      return [
        row('uptime', t('machine.host.uptime'), formatUptime(h.uptime_sec)),
        row('hostname', t('machine.host.hostname'), h.hostname),
        row('os', t('machine.host.os'), h.os_name || h.os),
        row('kernel', t('machine.host.kernel'), h.kernel),
        row('arch', t('machine.host.arch'), h.arch),
        row('processor', t('overview.processor'), h.cpu_model),
        row('board', t('machine.host.board'), board.product || board.board),
      ]
    }
    default:
      return []
  }
}
