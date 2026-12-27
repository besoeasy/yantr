import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  containerPorts,
  containersForStack,
  openablePortCount,
  portChipLabel,
  publishedPortCount,
  resolveStackPorts,
} from '../src/lib/stackPorts.js'

function fixture(overrides = {}) {
  const stack = {
    id: 'whoami',
    status: 'running',
    metadata: {
      name: 'Whoami',
      ports: [
        { port: 80, protocol: 'HTTP', show: true, label: 'Whoami', service: 'whoami' },
        { port: 443, protocol: 'HTTPS', show: true, label: 'Web TLS', service: 'whoami' },
        { port: 9000, protocol: 'TCP', show: true, label: 'Metrics', service: 'whoami' },
        { port: 81, protocol: 'HTTP', show: false, label: 'Hidden', service: 'whoami' },
      ],
    },
    ...overrides.stack,
  }
  const snapshot = {
    host: { hostname: 'meth' },
    stacks: [stack],
    containers: [
      {
        id: 'c1',
        name: 'yantr-whoami_whoami_1',
        image: 'traefik/whoami',
        state: 'running',
        stack: 'yantr-whoami',
        service: 'whoami',
        ports: [
          { host_port: 34135, container_port: 80, protocol: 'tcp' },
          { host_port: 9001, container_port: 9000, protocol: 'tcp' },
          { host_port: 9020, container_port: 9020, protocol: 'tcp' },
        ],
      },
    ],
    ...overrides.snapshot,
  }
  return { stack, snapshot }
}

test('resolves metadata ports against Podman host port mappings', () => {
  const { stack, snapshot } = fixture()
  const ports = resolveStackPorts(snapshot, stack)
  const byLabel = Object.fromEntries(ports.map((p) => [p.label, p]))

  assert.equal(ports.length, 5)
  assert.equal(byLabel.Whoami.mapped, true)
  assert.equal(byLabel.Whoami.hostPort, 34135)
  assert.equal(byLabel.Whoami.containerPort, 80)
  assert.equal(byLabel.Whoami.openable, true)
  assert.equal(byLabel.Whoami.url, 'http://meth:34135')
  assert.equal(byLabel.Whoami.address, 'meth:34135')
  assert.equal(portChipLabel(byLabel.Whoami), 'Whoami · HTTP :34135 → 80')
})

test('does not create links for unpublished, hidden or non-web ports', () => {
  const { stack, snapshot } = fixture()
  const ports = resolveStackPorts(snapshot, stack)
  const byLabel = Object.fromEntries(ports.map((p) => [p.label, p]))

  assert.equal(byLabel['Web TLS'].mapped, false)
  assert.equal(byLabel['Web TLS'].openable, false)
  assert.equal(byLabel['Web TLS'].url, '')

  assert.equal(byLabel.Metrics.mapped, true)
  assert.equal(byLabel.Metrics.openable, false)
  assert.equal(byLabel.Metrics.address, 'meth:9001')

  assert.equal(byLabel.Hidden.show, false)
  assert.equal(byLabel.Hidden.openable, false)
  assert.equal(byLabel.Hidden.hostPort, 0)
  assert.equal(portChipLabel(byLabel.Hidden), 'Hidden · HTTP :81 · not published · hidden')

  assert.equal(openablePortCount(ports), 1)
  assert.equal(publishedPortCount(ports), 3)
})

test('marks hidden metadata ports even when mapped, but not extra container ports', () => {
  const { stack, snapshot } = fixture({
    stack: {
      metadata: {
        name: 'Whoami',
        ports: [{ port: 80, protocol: 'HTTP', show: false, label: 'Hidden', service: 'whoami' }],
      },
    },
    snapshot: {
      host: { hostname: 'meth' },
      containers: [
        {
          id: 'c1',
          name: 'yantr-whoami_whoami_1',
          state: 'running',
          stack: 'yantr-whoami',
          service: 'whoami',
          ports: [
            { host_port: 34135, container_port: 80, protocol: 'tcp' },
            { host_port: 9020, container_port: 9020, protocol: 'tcp' },
          ],
        },
      ],
    },
  })
  const ports = resolveStackPorts(snapshot, stack)
  assert.equal(portChipLabel(ports[0]), 'Hidden · HTTP :34135 → 80 · hidden')
  assert.equal(portChipLabel(ports[1]), 'whoami :9020 · TCP :9020 → 9020')
  assert.ok(ports.every((p) => !p.openable))
})

test('lists container-published ports missing from x-yantr metadata', () => {
  const { stack, snapshot } = fixture()
  const ports = resolveStackPorts(snapshot, stack)
  const extra = ports[ports.length - 1]

  assert.equal(extra.source, 'container')
  assert.equal(extra.label, 'whoami :9020')
  assert.equal(extra.protocol, 'TCP')
  assert.equal(extra.openable, false)
  assert.equal(extra.address, 'meth:9020')
})

test('stopped containers keep mappings but cannot be opened', () => {
  const { stack, snapshot } = fixture({
    snapshot: {
      host: { hostname: 'meth' },
      containers: [
        {
          id: 'c1',
          name: 'yantr-whoami_whoami_1',
          state: 'exited',
          stack: 'yantr-whoami',
          service: 'whoami',
          ports: [{ host_port: 34135, container_port: 80, protocol: 'tcp' }],
        },
      ],
    },
  })
  const ports = resolveStackPorts(snapshot, stack)
  assert.equal(ports[0].mapped, true)
  assert.equal(ports[0].running, false)
  assert.equal(ports[0].openable, false)
  assert.equal(openablePortCount(ports), 0)
})

test('active tunnel replaces the direct URL with the public link', () => {
  const { stack, snapshot } = fixture({
    stack: {
      proxy: {
        stack_id: 'whoami',
        service: 'whoami',
        container_port: 80,
        upstream_port: 20000,
        public_url: 'https://whoami-tunnel.trycloudflare.com',
        status: 'active',
        enabled_at: 1,
        expires_at: 9999999999,
      },
    },
  })
  const ports = resolveStackPorts(snapshot, stack)
  const byLabel = Object.fromEntries(ports.map((p) => [p.label, p]))
  assert.equal(byLabel.Whoami.proxied, true)
  assert.equal(byLabel.Whoami.openable, true)
  assert.equal(byLabel.Whoami.url, 'https://whoami-tunnel.trycloudflare.com')

  // Non-active tunnels keep the direct address.
  const starting = fixture({
    stack: {
      proxy: {
        stack_id: 'whoami',
        service: 'whoami',
        container_port: 80,
        upstream_port: 20000,
        public_url: '',
        status: 'starting',
        enabled_at: 1,
        expires_at: 9999999999,
      },
    },
  })
  const direct = resolveStackPorts(starting.snapshot, starting.stack)
  const directWhoami = direct.find((p) => p.label === 'Whoami')
  assert.equal(directWhoami.proxied, false)
  assert.equal(directWhoami.url, 'http://meth:34135')
})

test('formats IPv6 hostnames and matches stack containers', () => {
  const { stack, snapshot } = fixture({ snapshot: { host: { hostname: '2001:db8::1' } } })
  const ports = resolveStackPorts(snapshot, stack)
  assert.equal(ports[0].url, 'http://[2001:db8::1]:34135')
  assert.equal(containersForStack(snapshot, stack).length, 1)

  const other = resolveStackPorts(snapshot, { ...stack, id: 'other' })
  assert.ok(other.every((p) => p.source === 'metadata' && !p.openable))
})

test('resolves node network identity by panel origin', async () => {
  const { hostFor, nodeNetworkHosts } = await import('../src/lib/stackPorts.js')
  const snapshot = {
    host: {
      hostname: 'node.example.com',
      lan_ip: '192.168.1.50',
      internet_ip: '203.0.113.10',
    },
  }
  // Local panel prefers the LAN address.
  assert.equal(hostFor(snapshot, '192.168.1.10'), '192.168.1.50')
  assert.equal(hostFor(snapshot, 'localhost'), '192.168.1.50')
  // Remote panel prefers the internet address.
  assert.equal(hostFor(snapshot, 'panel.example.com'), '203.0.113.10')
  // Missing LAN/internet fall back to the hostname.
  assert.equal(hostFor({ host: { hostname: 'node.example.com' } }, '192.168.1.10'), 'node.example.com')
  assert.equal(hostFor({ host: { hostname: 'node.example.com' } }, 'panel.example.com'), 'node.example.com')
  // DDNS names and IPv6 addresses work.
  assert.equal(
    hostFor({ host: { internet_ip: 'node.duckdns.org' } }, 'panel.example.com'),
    'node.duckdns.org',
  )
  assert.equal(hostFor({ host: { lan_ip: 'fd00::1' } }, '192.168.1.10'), '[fd00::1]')
  assert.equal(nodeNetworkHosts(snapshot, '192.168.1.10').source, 'lan')
  assert.equal(nodeNetworkHosts(snapshot, 'panel.example.com').source, 'internet')
  // Auto-detected addresses work even when only detected_lan_ip is present.
  assert.equal(hostFor({ host: { detected_lan_ip: '192.168.1.60' } }, '192.168.1.10'), '192.168.1.60')
  assert.equal(
    hostFor({ host: { lan_ip: '10.0.0.5', detected_lan_ip: '192.168.1.60' } }, '192.168.1.10'),
    '10.0.0.5',
  )
})

test('containerPorts shows every port for a container without duplicating mapped ones', () => {
  const { snapshot } = fixture()
  const ports = containerPorts(snapshot, snapshot.containers[0])
  // Metadata ports for the service (including unpublished/hidden) plus the
  // extra container-published port, with no raw duplicate of :34135 → 80.
  assert.deepEqual(
    ports.map((p) => `${p.protocol}:${p.hostPort}->${p.containerPort}`),
    ['HTTP:34135->80', 'HTTPS:0->443', 'TCP:9001->9000', 'HTTP:0->81', 'TCP:9020->9020'],
  )
  assert.equal(ports[0].openable, true)
  assert.equal(ports[0].url, 'http://meth:34135')
  assert.equal(ports.at(-1).source, 'container')
})

test('containerPorts falls back to raw mappings, including exposed-only ports', () => {
  const snapshot = {
    host: { hostname: 'meth' },
    stacks: [],
    containers: [],
  }
  const container = {
    id: 'solo',
    name: 'solo-1',
    state: 'running',
    ports: [
      { host_port: 8080, container_port: 80, protocol: 'tcp' },
      { host_port: 0, container_port: 9000, protocol: 'udp' },
    ],
  }
  const ports = containerPorts(snapshot, container)
  assert.equal(ports.length, 2)
  assert.equal(ports[0].mapped, true)
  assert.equal(ports[0].openable, false)
  assert.equal(ports[1].mapped, false)
  assert.equal(ports[1].protocol, 'UDP')
  assert.equal(ports[1].address, '')
})

test('containerPorts keeps stopped containers listed but not openable', () => {
  const { snapshot } = fixture({
    snapshot: {
      host: { hostname: 'meth' },
      containers: [
        {
          id: 'c1',
          name: 'yantr-whoami_whoami_1',
          state: 'exited',
          stack: 'yantr-whoami',
          service: 'whoami',
          ports: [{ host_port: 34135, container_port: 80, protocol: 'tcp' }],
        },
      ],
    },
  })
  const ports = containerPorts(snapshot, snapshot.containers[0])
  assert.equal(ports[0].hostPort, 34135)
  assert.equal(ports[0].openable, false)
})

test('validates network identity input before saving', async () => {
  const { validateNetworkIdentity, isValidIPAddress, isValidHostname } = await import(
    '../src/lib/stackPorts.js'
  )
  assert.equal(isValidHostname('node.example.com'), true)
  assert.equal(isValidHostname('https://node.example.com'), false)
  assert.equal(isValidHostname('node.example.com:8080'), false)
  assert.equal(isValidHostname('-bad.example'), false)
  assert.equal(isValidIPAddress('192.168.1.50'), true)
  assert.equal(isValidIPAddress('999.1.1.1'), false)
  assert.equal(isValidIPAddress('fd00::1'), true)
  assert.equal(isValidIPAddress('fd00:::1'), false)
  assert.deepEqual(validateNetworkIdentity({ hostname: 'node.example.com', lanIp: '192.168.1.50', internetIp: 'node.duckdns.org' }), {})
  assert.deepEqual(validateNetworkIdentity({ hostname: 'bad/host', lanIp: 'not-ip', internetIp: 'http://x' }), {
    hostname: true,
    lanIp: true,
    internetIp: true,
  })
  assert.deepEqual(validateNetworkIdentity({ internetIp: '203.0.113.10' }), {})
})
