// Panel-side sticky relay selection with rendezvous hashing keyed by the
// admin public key, matching daemon/rabta's deterministic order, circuit
// breaker and half-open health probes.
import { sha256 } from '@noble/hashes/sha2.js'
import { fetchJson, fetchJsonConditional } from './http.js'
import { MAX_EVENT_BYTES } from './rabta.js'
import { logEvent, measureAsync, perfNow, recordCount, recordPerf } from './diag.js'

const FAILURE_THRESHOLD = 3
const BREAKER_BASE_MS = 5000
const BREAKER_MAX_MS = 5 * 60 * 1000
const encoder = new TextEncoder()

function normalizeRelayUrl(raw) {
  return String(raw || '')
    .trim()
    .replace(/\/+$/, '')
}

function splitRelays(raw) {
  const out = []
  const seen = new Set()
  for (const part of String(raw || '').split(/[\s,]+/)) {
    const url = normalizeRelayUrl(part)
    if (!url || seen.has(url)) continue
    seen.add(url)
    out.push(url)
  }
  return out
}

export function deterministicRelayOrder(key, urls) {
  const secret = String(key || '').trim().toLowerCase()
  const scored = [...new Set((urls || []).map(normalizeRelayUrl).filter(Boolean))].map((url) => ({
    url,
    score: sha256(encoder.encode(`${secret}\u0000${url}`)),
  }))
  scored.sort((a, b) => {
    for (let i = 0; i < a.score.length; i++) {
      if (a.score[i] !== b.score[i]) return b.score[i] - a.score[i]
    }
    return a.url.localeCompare(b.url)
  })
  return scored.map((item) => item.url)
}

function rawKey(hex) {
  const clean = String(hex || '').trim().toLowerCase()
  return clean.replace(/^ed25519:/, '')
}

function buildEventParams(filter = {}) {
  const params = new URLSearchParams()
  if (filter.collection) params.set('collection', String(filter.collection).toLowerCase())
  if (filter.owner) {
    const owner = rawKey(filter.owner)
    params.set('owner', owner.includes(':') ? owner : `ed25519:${owner}`)
  }
  if (filter.labels?.length) params.set('labels', filter.labels.join(','))
  params.set('limit', String(Math.min(100, Math.max(1, Number(filter.limit) || 100))))
  if (filter.cursor) params.set('cursor', String(filter.cursor))
  return params
}

export function createRelayClient(options = {}) {
  const getRelays = options.getRelays || (() => [])
  const getKey = options.getKey || (() => '')
  const onLatency = options.onLatency
  const onActiveChange = options.onActiveChange
  let active = ''
  const breakers = new Map()

  function candidates() {
    const raw = getRelays() || []
    const primary = splitRelays(Array.isArray(raw) ? raw.join(',') : raw)
    const discoveryRaw = options.getDiscoveryRelays ? options.getDiscoveryRelays() : []
    const discovery = splitRelays(
      Array.isArray(discoveryRaw)
        ? discoveryRaw.map((entry) => entry?.url || entry).join(',')
        : discoveryRaw,
    ).filter((url) => !primary.includes(url))
    const key = getKey()
    return [
      ...deterministicRelayOrder(key, primary),
      ...deterministicRelayOrder(key, discovery),
    ]
  }

  function breaker(relay) {
    return breakers.get(relay) || null
  }

  function isOpen(relay, now) {
    const b = breaker(relay)
    return !!b && b.openUntil > now
  }

  function isHalfOpen(relay, now) {
    const b = breaker(relay)
    return !!b && b.openUntil > 0 && b.openUntil <= now
  }

  function backoff(opens) {
    const n = Math.max(1, opens)
    const base = Math.min(BREAKER_MAX_MS, BREAKER_BASE_MS * 2 ** (n - 1))
    return Math.min(BREAKER_MAX_MS, Math.round(base * (0.5 + Math.random())))
  }

  function recordSuccess(relay) {
    breakers.delete(relay)
  }

  function recordFailure(relay) {
    const b = breaker(relay) || { failures: 0, opens: 0, openUntil: 0 }
    b.failures += 1
    let switched = false
    let opened = false
    if (b.failures >= FAILURE_THRESHOLD) {
      b.failures = 0
      b.opens += 1
      b.openUntil = Date.now() + backoff(b.opens)
      opened = true
      if (active === relay) {
        const next = selectAvailable(Date.now(), relay)
        if (next) {
          active = next
          switched = true
          onActiveChange?.(active)
          logEvent('relay.active', { relay: active, reason: 'failover' })
        }
      }
    }
    breakers.set(relay, b)
    return { switched, opened }
  }

  function recordProbeFailure(relay) {
    const b = breaker(relay) || { failures: 0, opens: 0, openUntil: 0 }
    b.failures = 0
    b.opens += 1
    b.openUntil = Date.now() + backoff(b.opens)
    breakers.set(relay, b)
    let switched = false
    if (active === relay) {
      const next = selectAvailable(Date.now(), relay)
      if (next) {
        active = next
        switched = true
        onActiveChange?.(active)
      }
    }
    return { switched }
  }

  function selectAvailable(now, exclude) {
    const list = candidates()
    for (const relay of list) {
      if (relay === exclude) continue
      if (!isOpen(relay, now)) return relay
    }
    for (const relay of list) {
      if (relay === exclude) continue
      if (isHalfOpen(relay, now)) return relay
    }
    return ''
  }

  function acquire() {
    const now = Date.now()
    const list = candidates()
    if (list.length === 0) throw new Error('No relay configured')
    if (active && list.includes(active) && !isOpen(active, now)) {
      return { relay: active, halfOpen: isHalfOpen(active, now) }
    }
    const next = selectAvailable(now, active)
    if (!next) throw new Error('All relays are unavailable')
    if (next !== active) {
      active = next
      onActiveChange?.(active)
    }
    return { relay: active, halfOpen: isHalfOpen(active, now) }
  }

  async function probe(relay) {
    const data = await fetchJson(
      `${relay}/api/v1/health`,
      undefined,
      { retries: 0, timeoutMs: 5000 },
    )
    if (!data || data.status !== 'ok') throw new Error('Relay health check failed')
  }

  async function withRelay(fn) {
    const list = candidates()
    const attempts = Math.max(2, list.length + 2)
    let lastError = null
    for (let attempt = 0; attempt < attempts; attempt++) {
      const { relay, halfOpen } = acquire()
      if (halfOpen) {
        try {
          await probe(relay)
          recordSuccess(relay)
        } catch (err) {
          recordProbeFailure(relay)
          lastError = err
          continue
        }
      }
      const started = perfNow()
      try {
        const result = await fn(relay)
        recordPerf('relay.request', perfNow() - started)
        recordSuccess(relay)
        return result
      } catch (err) {
        recordPerf('relay.request', perfNow() - started)
        const { switched } = recordFailure(relay)
        lastError = err
        if (switched) continue
        throw err
      }
    }
    throw lastError || new Error('No relay available')
  }

  async function requestEvents(filter, etagCache) {
    const params = buildEventParams(filter)
    return withRelay(async (relay) => {
      const url = `${relay}/api/v1/events?${params}`
      const headers = {}
      const cached = etagCache?.get(url)
      if (cached) headers['if-none-match'] = cached
      const started = perfNow()
      const response = await fetchJsonConditional(
        url,
        Object.keys(headers).length ? { headers } : {},
        { retries: 0, timeoutMs: 10000 },
      )
      const elapsed = perfNow() - started
      onLatency?.(elapsed, relay)
      if (etagCache) {
        const etag = response.etag || cached || ''
        if (etag) etagCache.set(url, etag)
        else etagCache.delete(url)
      }
      if (response.notModified) {
        return { events: [], notModified: true, relay }
      }
      recordCount('relay.eventsReturned', response.data?.events?.length || 0)
      return {
        events: Array.isArray(response.data?.events) ? response.data.events : [],
        notModified: false,
        relay,
      }
    })
  }

  return {
    activeRelay: () => active,
    reset() {
      active = ''
      breakers.clear()
    },
    candidates,
    withRelay,
    async queryEvents(filter, options = {}) {
      const started = perfNow()
      const res = await requestEvents(filter, options.etagCache)
      recordPerf('poll.query', perfNow() - started)
      return res
    },
    async publishEvent(ev, preferredRelay = '') {
      const body = JSON.stringify(ev)
      if (encoder.encode(body).byteLength > MAX_EVENT_BYTES) {
        throw new Error(`Event envelope exceeds Rabta ${MAX_EVENT_BYTES}-byte limit`)
      }
      const post = async (relay) => {
        await fetchJson(
          `${relay}/api/v1/events`,
          {
            method: 'POST',
            headers: { 'content-type': 'application/json' },
            body,
          },
          { retries: 0, timeoutMs: 10000 },
        )
      }
      const preferred = normalizeRelayUrl(preferredRelay)
      if (preferred) {
        try {
          await measureAsync('relay.publish', () => post(preferred))
          recordSuccess(preferred)
          return
        } catch (err) {
          recordFailure(preferred)
        }
      }
      await withRelay((relay) => measureAsync('relay.publish', () => post(relay)))
    },
    async fetchEvent(id, preferredRelay = '') {
      const list = candidates()
      const preferred = normalizeRelayUrl(preferredRelay)
      const ordered = [
        ...(preferred && list.includes(preferred) ? [preferred] : []),
        ...(active && active !== preferred ? [active] : []),
        ...list.filter((relay) => relay !== preferred && relay !== active),
      ]
      const seen = new Set()
      let lastError = null
      for (const relay of ordered) {
        if (seen.has(relay)) continue
        seen.add(relay)
        try {
          const ev = await measureAsync('relay.fetchEvent', () =>
            fetchJson(
              `${relay}/api/v1/events/${encodeURIComponent(id)}`,
              undefined,
              { retries: 0, timeoutMs: 10000 },
            ),
          )
          if (ev?.id === id) {
            recordSuccess(relay)
            return ev
          }
        } catch (err) {
          lastError = err
        }
      }
      throw lastError || new Error(`Event ${id} not found`)
    },
  }
}
