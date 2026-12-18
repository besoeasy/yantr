import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  LATENCY_SLOW_MS,
  LATENCY_WARN_MS,
  LATENCY_WINDOW,
  appendLatencySample,
  averageLatency,
  formatLatency,
  latencyTone,
} from '../src/lib/latency.js'

test('appendLatencySample keeps a bounded rolling window in order', () => {
  let samples = []
  for (let ms = 1; ms <= LATENCY_WINDOW + 5; ms++) {
    samples = appendLatencySample(samples, ms)
  }
  assert.equal(samples.length, LATENCY_WINDOW)
  assert.equal(samples[0], 6)
  assert.equal(samples.at(-1), LATENCY_WINDOW + 5)
})

test('appendLatencySample ignores invalid values and accepts a custom window', () => {
  const samples = appendLatencySample(appendLatencySample([], Number.NaN), -4)
  assert.deepEqual(samples, [])
  assert.deepEqual(appendLatencySample([1, 2, 3], 4, 2), [3, 4])
})

test('averageLatency averages samples and returns null when empty', () => {
  assert.equal(averageLatency([]), null)
  assert.equal(averageLatency([10, 20, 30]), 20)
  assert.equal(averageLatency([10, Number.NaN, 30]), 20)
  assert.equal(averageLatency(null), null)
})

test('formatLatency renders sub-millisecond, millisecond and second values', () => {
  assert.equal(formatLatency(null), '—')
  assert.equal(formatLatency(-1), '—')
  assert.equal(formatLatency(0.4), '<1ms')
  assert.equal(formatLatency(24.4), '24ms')
  assert.equal(formatLatency(999), '999ms')
  assert.equal(formatLatency(1250), '1.3s')
  assert.equal(formatLatency(12500), '13s')
})

test('latencyTone marks elevated and slow averages', () => {
  assert.equal(latencyTone(null), 'none')
  assert.equal(latencyTone(-5), 'none')
  assert.equal(latencyTone(0), 'ok')
  assert.equal(latencyTone(LATENCY_WARN_MS - 1), 'ok')
  assert.equal(latencyTone(LATENCY_WARN_MS), 'warn')
  assert.equal(latencyTone(LATENCY_SLOW_MS - 1), 'warn')
  assert.equal(latencyTone(LATENCY_SLOW_MS), 'err')
})
