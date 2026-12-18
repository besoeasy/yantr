// Panel-side Rabta envelope: event signing, ECDH + AES-GCM payloads and relay
// queries. Matches core/envelope and core/rabta byte for byte.
import { ed25519, x25519 } from '@noble/curves/ed25519.js'
import { sha256, sha512 } from '@noble/hashes/sha2.js'
import { gcm } from '@noble/ciphers/aes.js'
import { bytesToHex, hexToBytes } from '@noble/hashes/utils.js'
import { fetchJson, fetchJsonConditional } from './http.js'

const encoder = new TextEncoder()
const decoder = new TextDecoder()
const PAD_BUCKET = 512

export const EVENT_TTL_SECONDS = 6 * 60 * 60

export function normalizeHex(hex) {
  const clean = String(hex || '')
    .trim()
    .toLowerCase()
    .replace(/^ed25519:/, '')
  if (!/^[0-9a-f]{64}$/.test(clean)) throw new Error('Key must be 64 hex characters')
  return clean
}

export function ownerHex(owner) {
  return normalizeHex(owner)
}

export function parseRelays(raw) {
  return String(raw || '')
    .split(/[\s,]+/)
    .map((r) => r.trim().replace(/\/+$/, ''))
    .filter(Boolean)
}

function toBase64(bytes) {
  let s = ''
  for (const b of new Uint8Array(bytes)) s += String.fromCharCode(b)
  return btoa(s)
}

function fromBase64(str) {
  const bin = atob(String(str).trim())
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

// WebCrypto exports Ed25519 PKCS#8 as a 16-byte header followed by the 32-byte
// seed. Verify it against the stored public key so a mismatched identity fails
// loudly instead of encrypting to a key the node cannot read.
export function deriveSeed(identity) {
  if (!identity?.privateB64 || !identity?.publicHex) throw new Error('Missing panel identity')
  const pkcs8 = fromBase64(identity.privateB64)
  if (pkcs8.length < 32) throw new Error('Invalid private key')
  const seed = pkcs8.slice(pkcs8.length - 32)
  const pub = bytesToHex(ed25519.getPublicKey(seed))
  if (pub !== normalizeHex(identity.publicHex)) {
    throw new Error('Private key does not match the panel public key')
  }
  return seed
}

function edPrivToX(seed) {
  const h = sha512(seed)
  const x = new Uint8Array(h.subarray(0, 32))
  x[0] &= 248
  x[31] &= 127
  x[31] |= 64
  return x
}

function edPubToX(pub) {
  const point = ed25519.Point.fromHex(bytesToHex(pub))
  const y = point.y
  const Fp = ed25519.Point.Fp
  const u = Fp.mul(Fp.add(1n, y), Fp.inv(Fp.sub(1n, y)))
  return Fp.toBytes(u)
}

export function sharedSecret(seed, peerPub) {
  const peer = peerPub instanceof Uint8Array ? peerPub : hexToBytes(normalizeHex(peerPub))
  if (peer.length !== 32) throw new Error('Invalid peer public key')
  return sha256(x25519.getSharedSecret(edPrivToX(seed), edPubToX(peer)))
}

function padPlaintext(bytes) {
  let size = bytes.length + 1
  if (size < PAD_BUCKET) size = PAD_BUCKET
  else size = Math.ceil(size / PAD_BUCKET) * PAD_BUCKET
  const out = new Uint8Array(size)
  out.set(bytes)
  out.fill(0x20, bytes.length)
  return out
}

export function encryptEnvelope(shared, plaintext) {
  const bytes = plaintext instanceof Uint8Array ? plaintext : encoder.encode(String(plaintext))
  const nonce = crypto.getRandomValues(new Uint8Array(12))
  const ciphertext = gcm(shared, nonce).encrypt(padPlaintext(bytes))
  return { v: 1, nonce: toBase64(nonce), ciphertext: toBase64(ciphertext) }
}

export function decryptEnvelope(shared, payload) {
  if (!payload || payload.v !== 1) throw new Error('Unsupported ciphertext version')
  const nonce = fromBase64(payload.nonce)
  const ciphertext = fromBase64(payload.ciphertext)
  return gcm(shared, nonce).decrypt(ciphertext)
}

export function canonicalJSON(value) {
  if (value === null || value === undefined) return 'null'
  const t = typeof value
  if (t === 'string') return JSON.stringify(value)
  if (t === 'number') {
    if (!Number.isFinite(value)) throw new Error('Non-finite number')
    if (!Number.isInteger(value)) throw new Error('Rabta data must not contain floats')
    return String(value)
  }
  if (t === 'boolean') return value ? 'true' : 'false'
  if (Array.isArray(value)) return `[${value.map(canonicalJSON).join(',')}]`
  if (t === 'object') {
    const keys = Object.keys(value)
      .filter((k) => value[k] !== undefined)
      .sort()
    return `{${keys.map((k) => `${JSON.stringify(k)}:${canonicalJSON(value[k])}`).join(',')}}`
  }
  throw new Error(`Cannot canonicalize ${t}`)
}

function eventFields(ev) {
  return {
    blobs: ev.blobs || [],
    collection: String(ev.collection || '').trim().toLowerCase(),
    created_at: ev.created_at,
    data: ev.data || {},
    expires_at: ev.expires_at,
    labels: ev.labels || [],
    owner: String(ev.owner || '').trim().toLowerCase(),
  }
}

export function digestEvent(ev) {
  const norm = eventFields(ev)
  const digest = sha256(encoder.encode(canonicalJSON(norm)))
  return { norm, digest, id: bytesToHex(digest) }
}

export function signEvent(seed, ev) {
  const pub = bytesToHex(ed25519.getPublicKey(seed))
  const normalized = {
    ...ev,
    owner: ev.owner || `ed25519:${pub}`,
    blobs: ev.blobs || [],
    labels: ev.labels || [],
    data: ev.data || {},
  }
  const { norm, digest, id } = digestEvent(normalized)
  return { ...norm, id, sig: bytesToHex(ed25519.sign(digest, seed)) }
}

export function verifyEvent(ev, expectedOwner = '') {
  try {
    if (!ev?.id || !ev?.sig || !ev?.owner) return false
    const { norm, digest, id } = digestEvent(ev)
    if (id !== String(ev.id).toLowerCase()) return false
    const owner = normalizeHex(ev.owner)
    if (expectedOwner && owner !== normalizeHex(expectedOwner)) return false
    const sig = hexToBytes(String(ev.sig).toLowerCase())
    if (sig.length !== 64) return false
    return ed25519.verify(sig, digest, hexToBytes(owner))
  } catch {
    return false
  }
}

export async function publishEvent(relays, ev) {
  const list = parseRelays(relays)
  if (!list.length) throw new Error('No relay configured')
  const body = JSON.stringify(ev)
  const errors = []
  let delivered = 0
  // Fan out so a node that failed over or still follows an older relay list
  // receives the command; receivers deduplicate by event id.
  await Promise.all(
    list.map(async (relay) => {
      try {
        await fetchJson(`${relay}/api/v1/events`, {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body,
        })
        delivered++
      } catch (err) {
        errors.push(`${relay}: ${err?.message || err}`)
      }
    }),
  )
  if (!delivered) throw new Error(errors.join('; ') || 'Relay publish failed')
  return ev.id
}

function eventParams(filter = {}, cursor = '') {
  const params = new URLSearchParams()
  if (filter.collection) params.set('collection', filter.collection)
  if (filter.owner) {
    params.set('owner', filter.owner.startsWith('ed25519:') ? filter.owner : `ed25519:${normalizeHex(filter.owner)}`)
  }
  if (filter.labels?.length) params.set('labels', filter.labels.join(','))
  params.set('limit', String(Math.min(100, Math.max(1, Number(filter.limit) || 100))))
  if (filter.since) params.set('since', String(filter.since))
  if (filter.until) params.set('until', String(filter.until))
  const c = cursor || filter.cursor || ''
  if (c) params.set('cursor', c)
  return params
}

function reportLatency(callback, ms, relay) {
  if (typeof callback !== 'function') return
  try {
    callback(ms, relay)
  } catch {
    // Telemetry must never break polling.
  }
}

function nowMs() {
  return globalThis.performance?.now?.() ?? Date.now()
}

export async function queryEvents(relays, filter, options = {}) {
  const params = eventParams(filter)

  const seen = new Set()
  const merged = []
  const errors = []
  const list = parseRelays(relays)
  const etagCache = options.etagCache instanceof Map ? options.etagCache : null
  const results = await Promise.allSettled(
    list.map(async (relay) => {
      const startedAt = nowMs()
      const url = `${relay}/api/v1/events?${params}`
      const headers = {}
      const cachedEtag = etagCache?.get(url)
      if (cachedEtag) headers['if-none-match'] = cachedEtag
      const response = await fetchJsonConditional(
        url,
        Object.keys(headers).length ? { headers } : {},
      )
      reportLatency(options.onLatency, nowMs() - startedAt, relay)
      if (etagCache) {
        const etag = response.etag || cachedEtag || ''
        if (etag) etagCache.set(url, etag)
        else etagCache.delete(url)
      }
      return response.notModified ? { events: [] } : response.data
    }),
  )
  for (const result of results) {
    if (result.status === 'rejected') {
      errors.push(result.reason?.message || String(result.reason))
      continue
    }
    for (const ev of result.value?.events || []) {
      if (!ev.id || seen.has(ev.id)) continue
      seen.add(ev.id)
      merged.push(ev)
    }
  }
  if (list.length && results.every((r) => r.status === 'rejected')) {
    throw new Error(errors.join('; ') || 'Relay query failed')
  }
  return merged
}

// Follows each relay's next_cursor (bounded by maxPages) and merges the
// deduplicated result. Used to rebuild the last hour of encrypted state events
// for charts and the activity timeline.
export async function queryAllEvents(relays, filter = {}, options = {}) {
  const list = parseRelays(relays)
  if (!list.length) return []
  const maxPages = Math.max(1, Math.min(25, Number(options.maxPages) || 12))
  const seen = new Set()
  const merged = []
  const errors = []

  const perRelay = await Promise.allSettled(
    list.map(async (relay) => {
      let cursor = filter.cursor || ''
      const seenCursors = new Set()
      const local = []
      for (let page = 0; page < maxPages; page++) {
        const params = eventParams(filter, cursor)
        const data = await fetchJson(`${relay}/api/v1/events?${params}`)
        const events = Array.isArray(data?.events) ? data.events : []
        for (const ev of events) local.push(ev)
        const next = data?.next_cursor ? String(data.next_cursor) : ''
        if (!events.length || !next || next === cursor || seenCursors.has(next)) break
        seenCursors.add(next)
        cursor = next
      }
      return local
    }),
  )
  for (const result of perRelay) {
    if (result.status === 'rejected') {
      errors.push(result.reason?.message || String(result.reason))
      continue
    }
    for (const ev of result.value || []) {
      if (!ev?.id || seen.has(ev.id)) continue
      seen.add(ev.id)
      merged.push(ev)
    }
  }
  if (list.length && perRelay.every((r) => r.status === 'rejected')) {
    throw new Error(errors.join('; ') || 'Relay query failed')
  }
  return merged
}
