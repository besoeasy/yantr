// Panel-side replicated relay mesh. Every event is published to every relay
// and every query reads every relay; directional scores only prioritize
// relays and drive circuit-breaker healing.
import { fetchJson, fetchJsonConditional } from './http.js'
import { MAX_EVENT_BYTES } from './rabta.js'
import { measureAsync, perfNow, recordCount, recordPerf } from './diag.js'
import { createRelayTracker } from './relayScoring.js'
import { createRelayOutbox } from './relayOutbox.js'

const ENCODER = new TextEncoder()
const DEFAULT_OUTBOX_TTL_MS = 10 * 60 * 1000
const RELAY_REQUEST_TIMEOUT_MS = 10000
const RELAY_PROBE_TIMEOUT_MS = 5000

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

function isRelayFailure(err) {
  const status = Number(err?.status) || 0
  if (!status) return true
  return status === 408 || status === 429 || status >= 500
}

export function createRelayClient(options = {}) {
  const getRelays = options.getRelays || (() => [])
  const onLatency = options.onLatency
  const now = options.now || (() => Date.now())
  const tracker = createRelayTracker({ now, random: options.random })
  const outbox = createRelayOutbox({ now })
  let flushing = null

  function candidates() {
    const raw = getRelays() || []
    const primary = splitRelays(Array.isArray(raw) ? raw.join(',') : raw)
    const discoveryRaw = options.getDiscoveryRelays ? options.getDiscoveryRelays() : []
    const discovery = splitRelays(
      Array.isArray(discoveryRaw)
        ? discoveryRaw.map((entry) => entry?.url || entry).join(',')
        : discoveryRaw,
    ).filter((url) => !primary.includes(url))
    return [...primary, ...discovery]
  }

  async function probeRelay(relay) {
    const data = await fetchJson(`${relay}/api/v1/health`, undefined, {
      retries: 0,
      timeoutMs: RELAY_PROBE_TIMEOUT_MS,
    })
    if (!data || data.status !== 'ok') throw new Error('Relay health check failed')
  }

  async function prepareRelay(relay, op) {
    const at = now()
    if (tracker.isOpen(relay, op, at)) throw new Error('Relay circuit open')
    if (tracker.isHalfOpen(relay, op, at)) {
      try {
        await probeRelay(relay)
        tracker.recordSuccess(relay, op, 0)
      } catch (err) {
        tracker.recordProbeFailure(relay, op, err)
        throw err
      }
    }
  }

  async function postEvent(relay, body) {
    await fetchJson(
      `${relay}/api/v1/events`,
      {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body,
      },
      { retries: 0, timeoutMs: RELAY_REQUEST_TIMEOUT_MS },
    )
  }

  async function attemptPublish(relay, body) {
    await prepareRelay(relay, 'write')
    const started = perfNow()
    try {
      await measureAsync('relay.publish', () => postEvent(relay, body))
    } catch (err) {
      if (isRelayFailure(err)) tracker.recordFailure(relay, 'write', err)
      throw err
    }
    tracker.recordSuccess(relay, 'write', perfNow() - started)
  }

  async function attemptFetchEvent(relay, id) {
    await prepareRelay(relay, 'read')
    const started = perfNow()
    try {
      const ev = await measureAsync('relay.fetchEvent', () =>
        fetchJson(
          `${relay}/api/v1/events/${encodeURIComponent(id)}`,
          undefined,
          { retries: 0, timeoutMs: RELAY_REQUEST_TIMEOUT_MS },
        ),
      )
      if (ev?.id !== id) throw new Error('Event response mismatch')
      tracker.recordSuccess(relay, 'read', perfNow() - started)
      return ev
    } catch (err) {
      if (isRelayFailure(err)) tracker.recordFailure(relay, 'read', err)
      throw err
    }
  }

  async function requestEvents(relay, filter, etagCache) {
    await prepareRelay(relay, 'read')
    const params = buildEventParams(filter)
    const url = `${relay}/api/v1/events?${params}`
    const headers = {}
    const cached = etagCache?.get(url)
    if (cached) headers['if-none-match'] = cached
    const started = perfNow()
    let response
    try {
      response = await fetchJsonConditional(
        url,
        Object.keys(headers).length ? { headers } : {},
        { retries: 0, timeoutMs: RELAY_REQUEST_TIMEOUT_MS },
      )
    } catch (err) {
      if (isRelayFailure(err)) tracker.recordFailure(relay, 'read', err)
      throw err
    }
    const elapsed = perfNow() - started
    tracker.recordSuccess(relay, 'read', elapsed)
    onLatency?.(elapsed, relay)
    if (etagCache) {
      const etag = response.etag || cached || ''
      if (etag) etagCache.set(url, etag)
      else etagCache.delete(url)
    }
    if (response.notModified) {
      return { relay, events: [], notModified: true }
    }
    recordCount('relay.eventsReturned', response.data?.events?.length || 0)
    return {
      relay,
      events: Array.isArray(response.data?.events) ? response.data.events : [],
      notModified: false,
    }
  }

  async function flushOutbox() {
    if (flushing) return flushing
    flushing = (async () => {
      try {
        outbox.prune(now())
        const entries = outbox.entries()
        for (const entry of entries) {
          const relays = candidates().filter((relay) => !tracker.isOpen(relay, 'write', now()))
          const targets = outbox.beginDelivery(entry, relays)
          if (!targets.length) continue
          await Promise.all(
            targets.map(async (relay) => {
              try {
                await attemptPublish(relay, entry.body)
                outbox.markDelivered(entry, relay)
              } catch {
                outbox.clearInFlight(entry, relay)
              }
            }),
          )
        }
        outbox.prune(now())
      } finally {
        flushing = null
      }
    })()
    return flushing
  }

  return {
    activeRelay: () => tracker.activeRelay(candidates(), 'read'),
    reset() {
      tracker.reset()
      flushing = null
      for (const entry of outbox.entries()) outbox.delete(entry)
    },
    candidates,
    relayHealth: () => ({ active: tracker.activeRelay(candidates(), 'read'), stats: tracker.snapshot() }),
    queryEvents(filter, options = {}) {
      const started = perfNow()
      const relays = candidates()
      if (!relays.length) return Promise.reject(new Error('No relay configured'))
      const ordered = tracker.ordered(relays, 'read')
      return Promise.all(
        relays.map(async (relay) => {
          try {
            return { relay, result: await requestEvents(relay, filter, options.etagCache) }
          } catch (err) {
            return { relay, error: err }
          }
        }),
      ).then((settled) => {
        const byRelay = new Map(settled.map((item) => [item.relay, item]))
        const events = []
        const seen = new Set()
        const okRelays = []
        let allNotModified = true
        let lastError = null
        for (const relay of ordered) {
          const item = byRelay.get(relay)
          if (!item) continue
          if (item.error) {
            lastError = item.error
            continue
          }
          const result = item.result
          okRelays.push(relay)
          if (!result.notModified) allNotModified = false
          for (const ev of result.events) {
            if (ev?.id) {
              if (seen.has(ev.id)) continue
              seen.add(ev.id)
            }
            events.push({ ...ev, sourceRelay: relay })
          }
        }
        if (!okRelays.length) throw lastError || new Error('All relays are unavailable')
        recordPerf('poll.query', perfNow() - started)
        return {
          events,
          relay: okRelays[0],
          relays: okRelays,
          notModified: allNotModified && events.length === 0,
        }
      })
    },
    async publishEvent(ev) {
      const body = JSON.stringify(ev)
      if (ENCODER.encode(body).byteLength > MAX_EVENT_BYTES) {
        throw new Error(`Event envelope exceeds Rabta ${MAX_EVENT_BYTES}-byte limit`)
      }
      const relays = candidates()
      if (!relays.length) throw new Error('No relay configured')
      const expiresAt =
        Number(ev?.expires_at) > 0 ? Number(ev.expires_at) * 1000 : now() + DEFAULT_OUTBOX_TTL_MS
      const entry = outbox.add(ev, body, expiresAt, ENCODER.encode(body).byteLength)
      const targets = outbox.beginDelivery(
        entry,
        relays.filter((relay) => !tracker.isOpen(relay, 'write', now())),
      )
      let okCount = 0
      let lastError = null
      await Promise.all(
        targets.map(async (relay) => {
          try {
            await attemptPublish(relay, body)
            outbox.markDelivered(entry, relay)
            okCount++
          } catch (err) {
            outbox.clearInFlight(entry, relay)
            lastError = err
          }
        }),
      )
      outbox.prune(now())
      if (okCount === 0) {
        const err = lastError || new Error('All relays are unavailable')
        err.queued = true
        throw err
      }
    },
    async fetchEvent(id, preferredRelay = '') {
      const relays = candidates()
      if (!relays.length) throw new Error('No relay configured')
      const preferred = normalizeRelayUrl(preferredRelay)
      const ordered = [
        ...(preferred && relays.includes(preferred) ? [preferred] : []),
        ...relays.filter((relay) => relay !== preferred),
      ]
      let lastError = null
      if (preferred && ordered[0] === preferred) {
        try {
          const ev = await attemptFetchEvent(preferred, id)
          if (ev?.id === id) return ev
        } catch (err) {
          lastError = err
        }
      }
      const rest = ordered.filter((relay) => relay !== preferred)
      if (!rest.length) throw lastError || new Error(`Event ${id} not found`)
      const settled = await Promise.allSettled(rest.map((relay) => attemptFetchEvent(relay, id)))
      for (const result of settled) {
        if (result.status === 'fulfilled' && result.value?.id === id) return result.value
        if (result.status === 'rejected') lastError = result.reason
      }
      throw lastError || new Error(`Event ${id} not found`)
    },
    flushOutbox,
  }
}
