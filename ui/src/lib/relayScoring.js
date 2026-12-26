// Directional relay health scores. Scores only prioritize and heal relays;
// every healthy relay still receives every event and every query.
export const FAILURE_THRESHOLD = 3
export const BREAKER_BASE_MS = 5000
export const BREAKER_MAX_MS = 5 * 60 * 1000
const EWMA_ALPHA = 0.3
const DEFAULT_RTT_MS = 1000
const STREAK_PENALTY_MS = 1500

function fields(op) {
  return op === 'write'
    ? {
        rtt: 'writeRttMs',
        failure: 'writeFailureRate',
        streak: 'writeStreak',
        opens: 'writeOpens',
        openUntil: 'writeOpenUntil',
      }
    : {
        rtt: 'readRttMs',
        failure: 'readFailureRate',
        streak: 'readStreak',
        opens: 'readOpens',
        openUntil: 'readOpenUntil',
      }
}

function defaultStats() {
  return {
    readRttMs: 0,
    writeRttMs: 0,
    readFailureRate: 0,
    writeFailureRate: 0,
    readStreak: 0,
    writeStreak: 0,
    readOpens: 0,
    writeOpens: 0,
    readOpenUntil: 0,
    writeOpenUntil: 0,
    lastError: '',
    lastOkAt: 0,
  }
}

export function relayScore(stats, op = 'read') {
  const f = fields(op)
  const rtt = Number(stats?.[f.rtt]) > 0 ? Number(stats[f.rtt]) : DEFAULT_RTT_MS
  const failure = Math.max(0, Math.min(1, Number(stats?.[f.failure]) || 0))
  const streak = Math.max(0, Number(stats?.[f.streak]) || 0)
  return rtt * (1 + 4 * failure) + streak * STREAK_PENALTY_MS
}

export function createRelayTracker(options = {}) {
  const now = options.now || (() => Date.now())
  const random = options.random || Math.random
  const stats = new Map()

  function stat(relay) {
    let entry = stats.get(relay)
    if (!entry) {
      entry = defaultStats()
      stats.set(relay, entry)
    }
    return entry
  }

  function backoff(opens) {
    const n = Math.max(1, opens)
    const base = Math.min(BREAKER_MAX_MS, BREAKER_BASE_MS * 2 ** (n - 1))
    return Math.min(BREAKER_MAX_MS, Math.round(base * (0.5 + random())))
  }

  function isOpen(relay, op = 'read', at = now()) {
    const f = fields(op)
    const until = Number(stat(relay)[f.openUntil]) || 0
    return until > 0 && until > at
  }

  function isHalfOpen(relay, op = 'read', at = now()) {
    const f = fields(op)
    const until = Number(stat(relay)[f.openUntil]) || 0
    return until > 0 && until <= at
  }

  function ordered(relays, op = 'read', at = now()) {
    const list = [...new Set(relays || [])]
    const index = new Map(list.map((relay, i) => [relay, i]))
    return list.sort((a, b) => {
      const openA = isOpen(a, op, at)
      const openB = isOpen(b, op, at)
      if (openA !== openB) return openA ? 1 : -1
      const scoreA = relayScore(stat(a), op)
      const scoreB = relayScore(stat(b), op)
      if (scoreA !== scoreB) return scoreA - scoreB
      return index.get(a) - index.get(b)
    })
  }

  function recordSuccess(relay, op = 'read', elapsedMs = 0) {
    const f = fields(op)
    const entry = stat(relay)
    const ms = Number(elapsedMs) || 0
    if (ms > 0) {
      entry[f.rtt] = entry[f.rtt] > 0
        ? EWMA_ALPHA * ms + (1 - EWMA_ALPHA) * entry[f.rtt]
        : ms
    }
    entry[f.failure] = (1 - EWMA_ALPHA) * entry[f.failure]
    entry[f.streak] = 0
    entry[f.opens] = 0
    entry[f.openUntil] = 0
    entry.lastOkAt = now()
  }

  function recordFailure(relay, op = 'read', err = null) {
    const f = fields(op)
    const entry = stat(relay)
    entry[f.failure] = EWMA_ALPHA + (1 - EWMA_ALPHA) * entry[f.failure]
    entry[f.streak] += 1
    if (err) entry.lastError = err?.message || String(err)
    if (entry[f.streak] >= FAILURE_THRESHOLD) {
      entry[f.streak] = 0
      entry[f.opens] += 1
      entry[f.openUntil] = now() + backoff(entry[f.opens])
    }
  }

  function recordProbeFailure(relay, op = 'read', err = null) {
    const f = fields(op)
    const entry = stat(relay)
    entry[f.failure] = EWMA_ALPHA + (1 - EWMA_ALPHA) * entry[f.failure]
    entry[f.streak] = 0
    entry[f.opens] += 1
    entry[f.openUntil] = now() + backoff(entry[f.opens])
    if (err) entry.lastError = err?.message || String(err)
  }

  return {
    stat: (relay) => stat(relay),
    snapshot() {
      const out = {}
      for (const [relay, entry] of stats) out[relay] = { ...entry }
      return out
    },
    isOpen,
    isHalfOpen,
    ordered,
    activeRelay: (relays, op = 'read') => ordered(relays, op)[0] || '',
    recordSuccess,
    recordFailure,
    recordProbeFailure,
    reset: () => stats.clear(),
  }
}
