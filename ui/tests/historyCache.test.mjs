import test from 'node:test'
import assert from 'node:assert/strict'
import {
  appendHistorySamples,
  HISTORY_BUCKET_MS,
  HISTORY_CACHE_TTL_MS,
  loadCachedHistory,
  mergeIntervals,
  mergeTimeRanges,
  missingTimeRanges,
  resetHistoryCacheMemory,
  saveHistoryChunk,
} from '../src/lib/historyCache.js'

const HOUR = 60 * 60 * 1000
const NOW = 1_800_000_000_000

function sample(t, cpu = 1) {
  return { t, cpu }
}

test('interval helpers merge overlaps and compute missing ranges', () => {
  assert.deepEqual(
    mergeIntervals([
      [10, 20],
      [30, 40],
      [15, 35],
      [100, 110],
    ]),
    [
      [10, 40],
      [100, 110],
    ],
  )
  assert.deepEqual(mergeTimeRanges([[0, 50]], 20, 80), [[20, 50]])
  assert.deepEqual(missingTimeRanges([], 10, 20), [[10, 20]])
  assert.deepEqual(
    missingTimeRanges(
      [
        [10, 14],
        [16, 18],
      ],
      10,
      20,
    ),
    [
      [15, 15],
      [19, 20],
    ],
  )
  assert.deepEqual(missingTimeRanges([[10, 20]], 10, 20), [])
})

test('history cache saves samples, coverage and fills only missing ranges', async () => {
  resetHistoryCacheMemory()
  const node = 'aa'.repeat(32)
  const from = NOW - 2 * HOUR
  const to = NOW - HOUR
  await saveHistoryChunk(
    node,
    from,
    to,
    60,
    [sample(from + 1000, 10), sample(from + 60_000, 20), sample(to, 30)],
    NOW,
  )
  const cached = await loadCachedHistory(node, from, to, 60, NOW + 1000)
  assert.equal(cached.samples.length, 3)
  assert.deepEqual(cached.coverage, [[from, to]])
  assert.deepEqual(missingTimeRanges(cached.coverage, from, to + 30_000), [
    [to + 1, to + 30_000],
  ])
})

test('coarse coverage does not satisfy a finer step, finer satisfies coarser', async () => {
  resetHistoryCacheMemory()
  const node = 'bb'.repeat(32)
  const from = NOW - 7 * 24 * HOUR
  const to = NOW
  await saveHistoryChunk(node, from, to, 900, [sample(to - HOUR, 5)], NOW)
  const coarse = await loadCachedHistory(node, to - 6 * HOUR, to, 900, NOW)
  assert.deepEqual(coarse.coverage, [[to - 6 * HOUR, to]])
  const finer = await loadCachedHistory(node, to - 6 * HOUR, to, 60, NOW)
  assert.deepEqual(finer.coverage, [])
  await saveHistoryChunk(node, to - 6 * HOUR, to, 60, [sample(to - HOUR, 5)], NOW)
  const coarser = await loadCachedHistory(node, to - 6 * HOUR, to, 900, NOW)
  assert.deepEqual(coarser.coverage, [[to - 6 * HOUR, to]])
})

test('live history append merges samples without claiming coverage', async () => {
  resetHistoryCacheMemory()
  const node = 'dd'.repeat(32)
  const from = NOW - 2 * HOUR
  const to = NOW - HOUR
  await saveHistoryChunk(node, from, to, 60, [sample(from + 60_000, 1)], NOW)
  const liveAt = to + 5_000
  await appendHistorySamples(
    node,
    [sample(liveAt, 2), sample(from + 60_000, 9)],
    NOW + 10_000,
  )
  const loaded = await loadCachedHistory(node, from, liveAt, 60, NOW + 10_000)
  assert.deepEqual(
    loaded.samples.map((s) => [s.t, s.cpu]),
    [
      [from + 60_000, 9],
      [liveAt, 2],
    ],
  )
  assert.deepEqual(loaded.coverage, [[from, to]])
})

test('history cache records span hour buckets and expire after 30 days', async () => {
  resetHistoryCacheMemory()
  const node = 'cc'.repeat(32)
  const bucket = Math.floor((NOW - 2 * HOUR) / HISTORY_BUCKET_MS) * HISTORY_BUCKET_MS
  const from = bucket - HOUR
  const to = bucket + HOUR
  await saveHistoryChunk(
    node,
    from,
    to,
    60,
    [sample(from + 10), sample(bucket + 10), sample(to)],
    NOW,
  )
  const loaded = await loadCachedHistory(node, from, to, 60, NOW)
  assert.deepEqual(
    loaded.samples.map((s) => s.t),
    [from + 10, bucket + 10, to],
  )
  assert.deepEqual(loaded.coverage, [[from, to]])

  const expired = await loadCachedHistory(node, from, to, 60, NOW + HISTORY_CACHE_TTL_MS + 1)
  assert.deepEqual(expired, { samples: [], coverage: [], fetchedAt: 0 })
})
