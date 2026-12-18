import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  commandRelays,
  decodeDiscovery,
  formatRelayRevisionTitle,
  jitterDelay,
  needsRelaySync,
  nextRelayRevision,
  normalizeRelayList,
  planRelaySync,
  pollRelays,
  pruneDiscovery,
  relayRevisionFromStorage,
  relayRevisionDrift,
  relayRevisionToMs,
  RELAY_REV_DRIFT_WARN_MS,
  relaySyncBackoff,
  relaySyncState,
  relayTransitionSummary,
  retainDiscovery,
  sameRelayList,
} from '../src/lib/relaySync.js'

test('relay list normalization validates and deduplicates', () => {
  assert.deepEqual(
    normalizeRelayList(' https://a.example/ , https://b.example,, https://a.example '),
    ['https://a.example', 'https://b.example'],
  )
  assert.equal(sameRelayList(['https://a.example/'], ['https://a.example']), true)
  assert.equal(sameRelayList(['https://a.example'], ['https://b.example']), false)
  assert.equal(sameRelayList('https://a.example,https://b.example', ['https://a.example']), false)
})

test('relay revisions are monotonic and default to a timestamp window', () => {
  assert.equal(relayRevisionFromStorage('42', 1000), 42)
  assert.equal(relayRevisionFromStorage('bad', 1000), 1000 * 1000)
  assert.equal(nextRelayRevision(1000 * 1000, 1000), 1000 * 1000 + 1)
  assert.equal(nextRelayRevision(42, 1000), 1000 * 1000)

  const sampleMs = 1_766_098_045_123
  assert.equal(relayRevisionToMs(sampleMs * 1000), sampleMs)
  assert.equal(relayRevisionToMs(42), 0)
  assert.equal(relayRevisionToMs(0), 0)
  assert.match(formatRelayRevisionTitle(sampleMs * 1000), /\(rev 1766098045123000\)/)
  assert.equal(formatRelayRevisionTitle(42), '#42')
  assert.equal(formatRelayRevisionTitle(0), '—')

  // Drift detection: strictly > 2 days.
  assert.deepEqual(relayRevisionDrift(sampleMs * 1000, sampleMs * 1000), {
    drifted: false,
    driftMs: 0,
    direction: null,
  })
  assert.equal(
    relayRevisionDrift((sampleMs - RELAY_REV_DRIFT_WARN_MS) * 1000, sampleMs * 1000).drifted,
    false,
  )
  assert.deepEqual(
    relayRevisionDrift((sampleMs - RELAY_REV_DRIFT_WARN_MS - 1) * 1000, sampleMs * 1000),
    { drifted: true, driftMs: RELAY_REV_DRIFT_WARN_MS + 1, direction: 'behind' },
  )
  assert.deepEqual(
    relayRevisionDrift((sampleMs + RELAY_REV_DRIFT_WARN_MS + 1) * 1000, sampleMs * 1000),
    { drifted: true, driftMs: RELAY_REV_DRIFT_WARN_MS + 1, direction: 'ahead' },
  )
  assert.equal(relayRevisionDrift(42, sampleMs * 1000).drifted, false)
  assert.equal(relayRevisionDrift(0, sampleMs * 1000).drifted, false)
})

test('retainDiscovery keeps old relays bounded and drops current ones', () => {
  const now = 10_000_000
  const discovery = retainDiscovery(
    [{ url: 'https://old0.example', addedAt: now - 10 }],
    ['https://old0.example', 'https://old1.example'],
    ['https://new.example'],
    now,
    { max: 2, ttlMs: 60_000 },
  )
  assert.deepEqual(
    discovery.map((entry) => entry.url),
    ['https://old1.example', 'https://old0.example'],
  )
  const currentAgain = retainDiscovery(discovery, [], ['https://old0.example', 'https://new.example'], now + 1)
  assert.deepEqual(
    currentAgain.map((entry) => entry.url),
    ['https://old1.example'],
  )
})

test('pruneDiscovery clears old relays once all nodes acknowledge the new revision', () => {
  const now = 10_000_000
  const discovery = [
    { url: 'https://old.example', addedAt: now },
    { url: 'https://expired.example', addedAt: now - 2 * 24 * 60 * 60 * 1000 },
  ]
  const machines = [{ publicKey: 'node-a' }, { publicKey: 'node-b' }]
  const stale = {
    'node-a': { relay_rev: 5, relays: ['https://new.example'] },
    'node-b': { relay_rev: 4, relays: ['https://old.example'] },
  }
  assert.deepEqual(
    pruneDiscovery(discovery, 'https://new.example', machines, stale, 5, now).map((e) => e.url),
    ['https://old.example'],
  )
  const acked = {
    'node-a': { relay_rev: 5, relays: ['https://new.example'] },
    'node-b': { relay_rev: 5, relays: ['https://new.example'] },
  }
  assert.deepEqual(pruneDiscovery(discovery, 'https://new.example', machines, acked, 5, now), [])
})

test('poll and command relay sets fan out discovery and prefer active relay', () => {
  const discovery = [{ url: 'https://old.example', addedAt: 1 }]
  assert.deepEqual(pollRelays('https://new.example', discovery), [
    'https://new.example',
    'https://old.example',
  ])
  assert.deepEqual(commandRelays('https://active.example', 'https://new.example', discovery), [
    'https://active.example',
    'https://new.example',
    'https://old.example',
  ])
  assert.deepEqual(commandRelays('https://new.example', 'https://new.example', discovery), [
    'https://new.example',
    'https://old.example',
  ])
})

test('needsRelaySync compares revision and list reported by the node', () => {
  const snapshot = { relay_rev: 7, relays: ['https://a.example'] }
  assert.equal(needsRelaySync(snapshot, 7, 'https://a.example'), false)
  assert.equal(needsRelaySync(snapshot, 8, 'https://a.example'), true)
  assert.equal(needsRelaySync(snapshot, 7, 'https://b.example'), true)
  assert.equal(needsRelaySync(null, 7, 'https://a.example'), true)
  assert.equal(needsRelaySync(snapshot, 7, ''), false)
  assert.equal(relaySyncState(snapshot, 7, 'https://a.example'), 'synced')
  assert.equal(relaySyncState(snapshot, 7, 'https://b.example'), 'pending')
  assert.equal(relaySyncState(null, 7, 'https://a.example'), 'unknown')
})

test('jitterDelay stays within bounds and decodeDiscovery tolerates junk', () => {
  assert.equal(jitterDelay(1000, 0.25, () => 0), 750)
  assert.equal(jitterDelay(1000, 0.25, () => 1), 1250)
  assert.deepEqual(decodeDiscovery('{bad'), [])
  assert.deepEqual(decodeDiscovery('[{"url":"https://a.example"}]'), [{ url: 'https://a.example' }])
})

test('planRelaySync retries after backoff, skips in-flight nodes and honors force', () => {
  const now = 1_000_000
  const machines = [{ publicKey: 'node-a' }, { publicKey: 'node-b' }]
  const snapshots = {
    'node-a': { relay_rev: 1, relays: ['https://old.example'] },
    'node-b': { relay_rev: 1, relays: ['https://old.example'] },
  }
  const book = new Map()
  assert.deepEqual(
    planRelaySync(machines, snapshots, book, 2, 'https://new.example', now).map((m) => m.publicKey),
    ['node-a', 'node-b'],
  )
  // A failed attempt backs off; the other node is still attempted right away.
  assert.equal(
    relaySyncBackoff(1, { baseMs: 5000, maxMs: 60000, random: () => 0.5 }),
    10000,
  )
  book.set('node-a', { sending: false, attempts: 1, nextAt: now + 10000 })
  assert.deepEqual(
    planRelaySync(machines, snapshots, book, 2, 'https://new.example', now + 9999).map(
      (m) => m.publicKey,
    ),
    ['node-b'],
  )
  assert.deepEqual(
    planRelaySync(machines, snapshots, book, 2, 'https://new.example', now + 10000).map(
      (m) => m.publicKey,
    ),
    ['node-a', 'node-b'],
  )
  // Manual sync ignores the retry window, but never duplicates an in-flight set.
  book.set('node-b', { sending: true, attempts: 0, nextAt: 0 })
  assert.deepEqual(
    planRelaySync(machines, snapshots, book, 2, 'https://new.example', now, {
      force: true,
    }).map((m) => m.publicKey),
    ['node-a'],
  )
})

test('multi-node sync waits for every node ack before pruning retained relays', () => {
  const now = 20_000_000
  const oldRelay = 'https://old.example'
  const newRelay = 'https://new.example'
  const machines = [{ publicKey: 'node-a' }, { publicKey: 'node-b' }]
  const discovery = retainDiscovery([], [oldRelay], [newRelay], now, { ttlMs: 60_000 })
  const snapshots = {
    'node-a': { relay_rev: 1, relays: [oldRelay], active_relay: oldRelay },
    'node-b': { relay_rev: 1, relays: [oldRelay], active_relay: oldRelay },
  }
  assert.equal(planRelaySync(machines, snapshots, new Map(), 2, newRelay, now).length, 2)

  // node-a acknowledges revision 2; node-b still reports the old relay active.
  snapshots['node-a'] = { relay_rev: 2, relays: [newRelay], active_relay: newRelay }
  const mid = relayTransitionSummary(newRelay, discovery, machines, snapshots, 2, now + 1000, {
    ttlMs: 60_000,
  })
  assert.equal(mid.entries.length, 1)
  assert.equal(mid.entries[0].url, oldRelay)
  assert.deepEqual(
    mid.entries[0].activeNodes.map((m) => m.publicKey),
    ['node-b'],
  )
  assert.equal(mid.active, true)
  assert.deepEqual(
    mid.pending.map((item) => item.machine.publicKey),
    ['node-b'],
  )
  assert.deepEqual(
    pruneDiscovery(discovery, newRelay, machines, snapshots, 2, now + 1000, {
      ttlMs: 60_000,
    }).map((entry) => entry.url),
    [oldRelay],
  )

  // Once node-b acknowledges, retained discovery is cleared.
  snapshots['node-b'] = { relay_rev: 2, relays: [newRelay], active_relay: newRelay }
  assert.deepEqual(
    pruneDiscovery(discovery, newRelay, machines, snapshots, 2, now + 1000, {
      ttlMs: 60_000,
    }),
    [],
  )
  const done = relayTransitionSummary(newRelay, discovery, machines, snapshots, 2, now + 1000, {
    ttlMs: 60_000,
  })
  assert.equal(done.active, false)
  assert.equal(done.pending.length, 0)
})
