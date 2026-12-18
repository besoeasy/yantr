import test from 'node:test'
import assert from 'node:assert/strict'
import {
  MAX_PERSISTED_AGE_MS,
  pruneTimedStorage,
  readTimedValue,
  writeTimedValue,
} from '../src/lib/persistence.js'

function memoryStorage(initial = {}) {
  const map = new Map(Object.entries(initial))
  return {
    map,
    get length() {
      return map.size
    },
    key: (index) => [...map.keys()][index] ?? null,
    getItem: (key) => map.get(key) ?? null,
    setItem: (key, value) => map.set(key, value),
    removeItem: (key) => map.delete(key),
  }
}

test('timed values expire after 7 days and are removed on read', () => {
  const storage = memoryStorage()
  const now = 1_800_000_000_000
  writeTimedValue(storage, 'k', 'value', now)
  assert.equal(readTimedValue(storage, 'k', now + MAX_PERSISTED_AGE_MS), 'value')
  assert.equal(readTimedValue(storage, 'k', now + MAX_PERSISTED_AGE_MS + 1), '')
  assert.equal(storage.getItem('k'), null)
})

test('pruneTimedStorage sweeps expired entries under a prefix only', () => {
  const storage = memoryStorage()
  const now = 1_800_000_000_000
  writeTimedValue(storage, 'yantr-access-email:old', 'a@example.com', now - MAX_PERSISTED_AGE_MS - 1)
  writeTimedValue(storage, 'yantr-access-email:new', 'b@example.com', now)
  writeTimedValue(storage, 'other:old', 'keep', now - MAX_PERSISTED_AGE_MS - 1)
  pruneTimedStorage(storage, 'yantr-access-email:', now)
  assert.deepEqual([...storage.map.keys()].sort(), ['other:old', 'yantr-access-email:new'])
})
