import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  commandRelays,
  decodeDiscovery,
  jitterDelay,
  needsRelaySync,
  nextRelayRevision,
  normalizeRelayList,
  pollRelays,
  pruneDiscovery,
  relayRevisionFromStorage,
  relaySyncState,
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
