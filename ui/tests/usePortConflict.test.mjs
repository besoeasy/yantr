import { test } from 'node:test'
import assert from 'node:assert/strict'
import { usePortConflict } from '../src/composables/usePortConflict.js'

function containersRef(list) {
  return { value: list }
}

test('detects conflicts with container bindings by port and protocol', () => {
  const containers = containersRef([
    {
      id: 'a',
      name: 'web-1',
      ports: [
        { host_port: 8080, container_port: 80, protocol: 'tcp' },
        { host_port: 5353, container_port: 53, protocol: 'udp' },
      ],
    },
  ])
  const { checkPortConflict } = usePortConflict(containers)
  assert.equal(checkPortConflict(8080, 'tcp').name, 'web-1')
  assert.equal(checkPortConflict(8080, 'udp'), null)
  assert.equal(checkPortConflict(5353, 'udp').name, 'web-1')
  assert.equal(checkPortConflict(9999, 'tcp'), null)
  assert.equal(checkPortConflict(8080, 'tcp', 'a'), null)
})

test('getPortStatus reports available, warning, conflict, duplicate and invalid', () => {
  const containers = containersRef([
    {
      id: 'a',
      name: 'web-1',
      ports: [{ host_port: 8080, container_port: 80, protocol: 'tcp' }],
    },
  ])
  const { getPortStatus } = usePortConflict(containers)
  const port = { key: 'web:80/tcp', service: 'web', containerPort: 80, protocol: 'tcp', originalHostPort: 8080 }
  const other = { key: 'api:80/tcp', service: 'api', containerPort: 80, protocol: 'tcp', originalHostPort: 0 }

  const conflict = getPortStatus(port, { 'web:80/tcp': '8080' })
  assert.equal(conflict.status, 'conflict')
  assert.match(conflict.message, /web-1/)

  const available = getPortStatus(port, { 'web:80/tcp': '5255', 'api:80/tcp': '5256' })
  assert.equal(available.status, 'available')

  const duplicate = getPortStatus(port, { 'web:80/tcp': '5255', 'api:80/tcp': '5255' })
  assert.equal(duplicate.status, 'conflict')
  assert.match(duplicate.message, /another port/)

  const privileged = getPortStatus(port, { 'web:80/tcp': '80', 'api:80/tcp': '5256' })
  assert.equal(privileged.status, 'warning')

  const invalid = getPortStatus(port, { 'web:80/tcp': '70000' })
  assert.equal(invalid.status, 'invalid')

  // Clearing a port that the compose file bound is invalid; an originally
  // ephemeral port may stay empty.
  assert.equal(getPortStatus(port, { 'web:80/tcp': '' }).status, 'invalid')
  assert.equal(getPortStatus(other, { 'api:80/tcp': '' }).status, 'auto')

  // TCP and UDP may share a host port.
  const udp = { key: 'dns:53/udp', service: 'dns', containerPort: 53, protocol: 'udp', originalHostPort: 0 }
  const shared = getPortStatus(udp, {
    'web:80/tcp': '5353',
    'api:80/tcp': '5354',
    'dns:53/udp': '5353',
  })
  assert.equal(shared.status, 'available')
})
