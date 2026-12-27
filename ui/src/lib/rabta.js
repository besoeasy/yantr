// Panel-side Rabta event signing, key helpers and TTL/command metadata.
// Matches daemon/rabta byte for byte.
import { ed25519 } from '@noble/curves/ed25519.js'
import { sha256 } from '@noble/hashes/sha2.js'
import { bytesToHex, hexToBytes } from '@noble/hashes/utils.js'

const encoder = new TextEncoder()
export const MAX_EVENT_BYTES = 100_000
const verifyKeyCache = new Map()
const MAX_VERIFY_KEYS = 256

// Short per-purpose TTLs keep Rabta's pressure-eviction score
// (reclaimable_bytes * remaining_hours) low while staying safely above the
// relay's >60s minimum TTL.
export const CMD_TTL_SECONDS = 4 * 60
export const STACK_CMD_TTL_SECONDS = 24 * 60

export function commandTTLSeconds(cmd) {
  return String(cmd || '').startsWith('stack.') ? STACK_CMD_TTL_SECONDS : CMD_TTL_SECONDS
}

const READ_ONLY_COMMANDS = new Set([
  'ping',
  'state.get',
  'history.get',
  'containers.list',
  'container.logs',
  'container.stats',
  'container.inspect',
  'stack.list',
  'stack.validate',
  'stack.get',
  'volumes.list',
  'images.list',
  'system.info',
  'ports.suggest',
  'ports.used',
])

export function isReadOnlyCommand(cmd) {
  return READ_ONLY_COMMANDS.has(String(cmd || ''))
}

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

// eventDigestMatches recomputes the canonical event ID without checking the
// signature. Cache hits use it to prove a relay returned the same signed event
// that was verified before the plaintext was stored.
export function eventDigestMatches(ev) {
  try {
    if (!ev?.id || !ev?.owner) return false
    const { id } = digestEvent(ev)
    return id === String(ev.id).toLowerCase()
  } catch {
    return false
  }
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

function cryptoKeyForVerify(ownerHex) {
  const cached = verifyKeyCache.get(ownerHex)
  if (cached) return cached
  if (!globalThis.crypto?.subtle?.importKey) return null
  const promise = globalThis.crypto.subtle
    .importKey('raw', hexToBytes(ownerHex), { name: 'Ed25519' }, false, ['verify'])
    .catch(() => null)
  if (verifyKeyCache.size >= MAX_VERIFY_KEYS) {
    verifyKeyCache.delete(verifyKeyCache.keys().next().value)
  }
  verifyKeyCache.set(ownerHex, promise)
  return promise
}

// Async verification uses native WebCrypto Ed25519 when the context is
// secure, and transparently falls back to noble in plain-HTTP LAN contexts.
export async function verifyEventAsync(ev, expectedOwner = '') {
  let parsed
  try {
    if (!ev?.id || !ev?.sig || !ev?.owner) return false
    const { norm, digest, id } = digestEvent(ev)
    if (id !== String(ev.id).toLowerCase()) return false
    const owner = normalizeHex(ev.owner)
    if (expectedOwner && owner !== normalizeHex(expectedOwner)) return false
    const sig = hexToBytes(String(ev.sig).toLowerCase())
    if (sig.length !== 64) return false
    parsed = { owner, digest, sig }
  } catch {
    return false
  }
  const keyPromise = cryptoKeyForVerify(parsed.owner)
  if (keyPromise) {
    const key = await keyPromise
    if (key) {
      try {
        return await globalThis.crypto.subtle.verify(
          { name: 'Ed25519' },
          key,
          parsed.sig,
          parsed.digest,
        )
      } catch {
        // Fall through to noble below.
      }
    }
  }
  try {
    return ed25519.verify(parsed.sig, parsed.digest, hexToBytes(parsed.owner))
  } catch {
    return false
  }
}
