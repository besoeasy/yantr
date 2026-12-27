import test from 'node:test'
import assert from 'node:assert/strict'
import {
  computeFleetSummary,
  filterFleetEntries,
  meterTone,
  nodeCapacityParts,
  nodeHealth,
  nodeHostLabel,
  nodeIpLabel,
  nodeMeters,
  sortFleetEntries,
} from '../src/lib/fleet.js'

function makeSnapshot(hostOverrides = {}, extra = {}) {
  return {
    node_id: 'abc123',
    active_relay: 'https://relay.example.com',
    stacks: [],
    containers: [],
    host: {
      hostname: 'box1',
      os: 'linux',
      os_name: 'Debian 12',
      arch: 'amd64',
      podman_ok: true,
      podman_version: '5.4.0',
      cpus: 4,
      cpu_percent: 24,
      load1: 0.42,
      mem_total_kb: 16 * 1024 * 1024,
      mem_available_kb: 10 * 1024 * 1024,
      disk_total_bytes: 120 * 1024 * 1024 * 1024,
      disk_used_bytes: 40 * 1024 * 1024 * 1024,
      ...hostOverrides,
    },
    ...extra,
  }
}

test('nodeHostLabel, nodeIpLabel, and nodeCapacityParts prioritize override and format specs', () => {
  const snap = makeSnapshot({
    hostname_override: 'homelab.local',
    detected_hostname: 'debian',
    lan_ip: '192.168.1.42',
    internet_ip: '203.0.113.5',
  })
  assert.equal(nodeHostLabel(snap, null), 'homelab.local')
  assert.equal(nodeIpLabel(snap, null), '192.168.1.42')
  assert.equal(
    nodeIpLabel(makeSnapshot({ detected_lan_ip: '192.168.1.77' }), null),
    '192.168.1.77',
  )
  assert.deepEqual(nodeCapacityParts(snap, null), ['4c', '16 GB', '120 GB'])
})

test('nodeMeters returns cpu, memory, and disk percentages with capacity details and tones', () => {
  const snap = makeSnapshot({ cpu_percent: 85, mem_available_kb: 1 * 1024 * 1024 })
  const meters = nodeMeters(snap, null)
  assert.equal(meters.length, 3)
  assert.equal(meters[0].key, 'cpu')
  assert.equal(meters[0].tone, 'warn')
  assert.equal(meters[0].detail, 'load 0.42')
  assert.equal(meters[1].key, 'memory')
  assert.equal(meters[1].tone, 'danger')
  assert.match(meters[1].detail, /15\.0 GB \/ 16 GB/)
  assert.equal(meters[2].key, 'disk')
  assert.equal(meters[2].tone, '')
  assert.equal(meterTone(92), 'danger')
  assert.equal(meterTone(76), 'warn')
  assert.equal(meterTone(20), '')
})

test('nodeHealth classifies offline, critical, warn, and healthy states accurately', () => {
  assert.equal(nodeHealth({ online: false }).status, 'offline')
  assert.equal(
    nodeHealth({ online: true, snapshot: makeSnapshot({ podman_ok: false }) }).status,
    'critical',
  )
  assert.equal(
    nodeHealth({
      online: true,
      snapshot: makeSnapshot({ disk_used_bytes: 112 * 1024 * 1024 * 1024 }),
    }).status,
    'critical',
  )
  assert.equal(
    nodeHealth({ online: true, snapshot: makeSnapshot(), relayStatus: 'pending' }).status,
    'warn',
  )
  assert.equal(
    nodeHealth({ online: true, snapshot: makeSnapshot(), updateLevel: 'stale' }).status,
    'warn',
  )
  assert.equal(
    nodeHealth({ online: true, snapshot: makeSnapshot(), updateLevel: 'outdated' }).status,
    'healthy',
  )
  assert.equal(
    nodeHealth({
      online: true,
      snapshot: makeSnapshot({}, { stacks: [{ id: 's1', status: 'partial' }] }),
    }).status,
    'warn',
  )
})

test('computeFleetSummary, filterFleetEntries, and sortFleetEntries work across fleet data', () => {
  const s1 = makeSnapshot({ cpu_percent: 20, mem_available_kb: 12 * 1024 * 1024, lan_ip: '10.0.0.2' })
  const s2 = makeSnapshot({ cpu_percent: 80, mem_available_kb: 4 * 1024 * 1024, podman_ok: false, hostname: 'gpu-node' })
  const entries = [
    {
      machine: { name: 'aaaaa', publicKey: '1111aaaaa', lastSeen: 100 },
      online: true,
      snapshot: s1,
      stat: { stacks: 2, containers: 4, running: 4 },
      hostLabel: 'web',
      ip: '10.0.0.2',
      osLabel: 'Debian 12',
      meters: nodeMeters(s1, null),
      health: nodeHealth({ online: true, snapshot: s1 }),
      relay: { label: 'relay.example.com' },
    },
    {
      machine: { name: 'bbbbb', publicKey: '2222bbbbb', lastSeen: 50 },
      online: true,
      snapshot: s2,
      stat: { stacks: 1, containers: 2, running: 1 },
      hostLabel: 'gpu-node',
      ip: '',
      osLabel: 'Debian 12',
      meters: nodeMeters(s2, null),
      health: nodeHealth({ online: true, snapshot: s2 }),
      relay: { label: 'relay.example.com' },
    },
    {
      machine: { name: 'ccccc', publicKey: '3333ccccc', lastSeen: 10 },
      online: false,
      snapshot: null,
      stat: { stacks: 1, containers: 1, running: 0 },
      hostLabel: 'nas',
      ip: '10.0.0.9',
      osLabel: '',
      meters: [],
      health: nodeHealth({ online: false }),
      relay: null,
    },
  ]

  const summary = computeFleetSummary(entries)
  assert.equal(summary.total, 3)
  assert.equal(summary.online, 2)
  assert.equal(summary.offline, 1)
  assert.equal(summary.healthy, 1)
  assert.equal(summary.critical, 1)
  assert.equal(summary.attention, 2)
  assert.equal(summary.stacks, 4)
  assert.equal(summary.containers, 7)
  assert.equal(summary.running, 5)
  assert.equal(summary.avgCpu, 50)
  assert.equal(summary.totalCores, 8)
  assert.equal(summary.memPercent, 50)

  assert.equal(filterFleetEntries(entries, { status: 'attention' }).length, 2)
  assert.equal(filterFleetEntries(entries, { query: '10.0.0.2' }).length, 1)
  assert.equal(filterFleetEntries(entries, { query: 'gpu-node' }).length, 1)

  assert.deepEqual(
    sortFleetEntries(entries, 'health').map((e) => e.machine.name),
    ['bbbbb', 'ccccc', 'aaaaa'],
  )
  assert.deepEqual(
    sortFleetEntries(entries, 'cpu').map((e) => e.machine.name),
    ['bbbbb', 'aaaaa', 'ccccc'],
  )
  assert.deepEqual(
    sortFleetEntries(entries, 'containers').map((e) => e.machine.name),
    ['aaaaa', 'bbbbb', 'ccccc'],
  )
})
