import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  buildPortOverrides,
  effectiveHostPort,
  nextFreePort,
  parseComposePorts,
  parseHostPort,
  parsePortScalar,
} from '../src/lib/portMappings.js'

const compose = `
services:
  web:
    image: nginx
    ports:
      - "8080:80"
      - "127.0.0.1:8443:443/tcp"
      - "3000"
  api:
    image: whoami
    ports:
      - target: 9000
        published: "9001"
        protocol: tcp
      - target: 53
        protocol: udp
`

test('parses compose scalar and long port syntax', () => {
  const ports = parseComposePorts(compose)
  assert.equal(ports.length, 5)
  const byKey = Object.fromEntries(ports.map((p) => [p.key, p]))

  assert.equal(byKey['web:80/tcp'].originalHostPort, 8080)
  assert.equal(byKey['web:443/tcp'].hostIP, '127.0.0.1')
  assert.equal(byKey['web:443/tcp'].originalHostPort, 8443)
  assert.equal(byKey['web:3000/tcp'].originalHostPort, 0)
  assert.equal(byKey['api:9000/tcp'].originalHostPort, 9001)
  assert.equal(byKey['api:53/udp'].originalHostPort, 0)
  assert.equal(byKey['api:53/udp'].protocol, 'udp')
})

test('parsePortScalar handles IPv6 and rejects ranges', () => {
  assert.deepEqual(parsePortScalar('[::1]:8080:80/tcp'), {
    hostIP: '[::1]',
    hostPort: 8080,
    containerPort: 80,
    protocol: 'tcp',
    hadProtocol: true,
  })
  assert.deepEqual(parsePortScalar('80'), {
    hostIP: '',
    hostPort: 0,
    containerPort: 80,
    protocol: 'tcp',
    hadProtocol: false,
  })
  assert.equal(parsePortScalar('8080-8082:3000'), null)
  assert.equal(parsePortScalar('not-a-port'), null)
  assert.equal(parsePortScalar('80/sctp'), null)
})

test('parseComposePorts returns nothing for malformed or portless compose', () => {
  assert.deepEqual(parseComposePorts('not: [valid'), [])
  assert.deepEqual(parseComposePorts('services:\n  web:\n    image: nginx\n'), [])
  assert.deepEqual(parseComposePorts(''), [])
})

test('parseHostPort and nextFreePort pick the first unused port', () => {
  assert.equal(parseHostPort(' 5255 '), 5255)
  assert.equal(parseHostPort(''), 0)
  assert.equal(parseHostPort('abc'), 0)
  assert.equal(parseHostPort('70000'), 0)
  assert.equal(nextFreePort(new Set([5255, 5256, 5258])), 5257)
  assert.equal(nextFreePort([5255], 5255), 5256)
  assert.equal(nextFreePort([5255], 5300), 5300)
})

test('builds overrides only for changed rows and supports ephemeral rows', () => {
  const ports = parseComposePorts(compose)
  const draft = {
    'web:80/tcp': '5255',
    'api:53/udp': '5353',
    'web:443/tcp': '8443',
    'web:3000/tcp': '',
  }
  const overrides = buildPortOverrides(ports, draft)
  assert.deepEqual(overrides, [
    { service: 'web', container_port: 80, protocol: 'tcp', host_port: 5255 },
    { service: 'api', container_port: 53, protocol: 'udp', host_port: 5353 },
  ])
  const web80 = ports.find((p) => p.key === 'web:80/tcp')
  assert.equal(effectiveHostPort(web80, draft), 5255)
  assert.equal(effectiveHostPort(web80, {}), 8080)
})
