// Yantr v2 secure session protocol: X25519 handshake with a Noise-style
// transcript, HKDF-SHA-256 key schedule, encrypted key confirmation and
// AES-256-GCM messages with per-direction counters + replay window.
// This must stay byte-compatible with daemon/secure/secure.go.
import { x25519 } from '@noble/curves/ed25519.js'
import { sha256 } from '@noble/hashes/sha2.js'
import { hkdf } from '@noble/hashes/hkdf.js'
import { gcm } from '@noble/ciphers/aes.js'

const encoder = new TextEncoder()
const decoder = new TextDecoder()
const VERSION = 2
const PAD_BUCKET = 512
const MAX_DECOMPRESSED = 4 * 1024 * 1024
const REPLAY_WINDOW = 128
const STATIC_KEY_LABEL = 'yantr/x25519-static/v2'
const HANDSHAKE_PREFIX = 'yantr/hs/v2'
const CONFIRM_PREFIX = 'yantr/v2/confirm|'
const MESSAGE_AAD_PREFIX = 'yantr/msg/v2'
const staticIdentityCache = new Map()
const aesKeyCache = new WeakMap()
const COMPRESS_THRESHOLD = 1024
const UNCOMPRESSED_FLAG = 0x80000000

function toHex(bytes) {
  let out = ''
  for (const b of bytes) out += b.toString(16).padStart(2, '0')
  return out
}

function fromHex(hex) {
  const clean = String(hex || '').trim().toLowerCase()
  if (!/^[0-9a-f]*$/.test(clean) || clean.length % 2 !== 0) {
    throw new Error('Invalid hex')
  }
  const out = new Uint8Array(clean.length / 2)
  for (let i = 0; i < out.length; i++) out[i] = parseInt(clean.slice(i * 2, i * 2 + 2), 16)
  return out
}

function b64(bytes) {
  let s = ''
  for (const b of new Uint8Array(bytes)) s += String.fromCharCode(b)
  return btoa(s)
}

function unb64(str) {
  const raw = atob(String(str || '').trim())
  const out = new Uint8Array(raw.length)
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i)
  return out
}

function randomBytes(n) {
  const out = new Uint8Array(n)
  crypto.getRandomValues(out)
  return out
}

function randomHex(n) {
  return toHex(randomBytes(n))
}

function normalizeHex32(value, field) {
  const clean = String(value || '').trim().toLowerCase()
  const bytes = fromHex(clean)
  if (bytes.length !== 32) throw new Error(`Invalid ${field}`)
  return clean
}

function concatBytes(...parts) {
  let length = 0
  for (const part of parts) length += part.length
  const out = new Uint8Array(length)
  let offset = 0
  for (const part of parts) {
    out.set(part, offset)
    offset += part.length
  }
  return out
}

function ed25519SeedFromIdentity(identity) {
  if (!identity?.privateB64) throw new Error('Missing panel private key')
  const pkcs8 = unb64(identity.privateB64)
  if (pkcs8.length < 32) throw new Error('Invalid panel private key')
  return pkcs8.slice(pkcs8.length - 32)
}

// Derives the panel's static X25519 encryption keypair from its Ed25519 seed.
export function staticIdentity(identity) {
  const cacheKey = identity?.privateB64 || ''
  if (cacheKey && staticIdentityCache.has(cacheKey)) return staticIdentityCache.get(cacheKey)
  const seed = ed25519SeedFromIdentity(identity)
  const xSeed = sha256(concatBytes(encoder.encode(STATIC_KEY_LABEL), seed))
  const xPub = x25519.getPublicKey(xSeed)
  const out = {
    edPubHex: normalizeHex32(identity.publicHex, 'identity public key'),
    xPriv: xSeed,
    xPub,
    xPubHex: toHex(xPub),
  }
  if (cacheKey) staticIdentityCache.set(cacheKey, out)
  return out
}

function hkdfKey(ikm, salt, info, length) {
  return hkdf(sha256, ikm, salt, encoder.encode(info), length)
}

function transcriptString(init, resp) {
  return [
    HANDSHAKE_PREFIX,
    init.sid,
    init.from,
    resp.from,
    init.eph,
    init.enc,
    init.nonce,
    String(init.ts),
    resp.eph,
    resp.enc,
    resp.nonce,
    String(resp.ts),
  ].join('|')
}

function deriveHandshakeKeys(init, resp, ownEphPriv, ownXPriv, isInitiator) {
  const aEph = fromHex(normalizeHex32(init.eph, 'initiator ephemeral key'))
  const aEnc = fromHex(normalizeHex32(init.enc, 'initiator encryption key'))
  const bEph = fromHex(normalizeHex32(resp.eph, 'responder ephemeral key'))
  const bEnc = fromHex(normalizeHex32(resp.enc, 'responder encryption key'))
  const dh = (priv, pub) => x25519.getSharedSecret(priv, pub)
  let ee
  let es
  let se
  let ss
  if (isInitiator) {
    ee = dh(ownEphPriv, bEph)
    es = dh(ownEphPriv, bEnc)
    se = dh(ownXPriv, bEph)
    ss = dh(ownXPriv, bEnc)
  } else {
    ee = dh(ownEphPriv, aEph)
    es = dh(ownXPriv, aEph)
    se = dh(ownEphPriv, aEnc)
    ss = dh(ownXPriv, aEnc)
  }
  const ikm = concatBytes(ee, es, se, ss)
  const transcript = transcriptString(init, resp)
  const transcriptH = sha256(encoder.encode(transcript))
  const salt = transcriptH
  return {
    confirmKey: hkdfKey(ikm, salt, 'yantr/v2/hs-confirm-key', 32),
    confirmNonce: hkdfKey(ikm, salt, 'yantr/v2/hs-confirm-nonce', 12),
    keyA2B: hkdfKey(ikm, salt, 'yantr/v2/key/a2b', 32),
    keyB2A: hkdfKey(ikm, salt, 'yantr/v2/key/b2a', 32),
    nonceA2B: hkdfKey(ikm, salt, 'yantr/v2/nonce/a2b', 4),
    nonceB2A: hkdfKey(ikm, salt, 'yantr/v2/nonce/b2a', 4),
    transcript,
    transcriptH,
  }
}

function sealConfirm(keys) {
  const plain = CONFIRM_PREFIX + toHex(keys.transcriptH)
  const aad = encoder.encode(keys.transcript)
  const ct = gcm(keys.confirmKey, keys.confirmNonce, aad).encrypt(encoder.encode(plain))
  return b64(ct)
}

function verifyConfirm(keys, encoded) {
  const raw = unb64(encoded)
  const aad = encoder.encode(keys.transcript)
  const plain = decoder.decode(gcm(keys.confirmKey, keys.confirmNonce, aad).decrypt(raw))
  const want = CONFIRM_PREFIX + toHex(keys.transcriptH)
  if (plain !== want) throw new Error('Handshake confirmation mismatch')
}

function newSession(keys, sid, peer, isInitiator, nowMs) {
  const session = {
    sid: String(sid).toLowerCase(),
    peer: String(peer).toLowerCase(),
    createdAtMs: nowMs,
    sendCtr: 0,
    recvMax: -1,
    recvSeen: new Set(),
    hasRecv: false,
  }
  if (isInitiator) {
    session.sendKey = keys.keyA2B
    session.recvKey = keys.keyB2A
    session.sendBase = keys.nonceA2B
    session.recvBase = keys.nonceB2A
    session.sendDir = 'a2b'
    session.recvDir = 'b2a'
  } else {
    session.sendKey = keys.keyB2A
    session.recvKey = keys.keyA2B
    session.sendBase = keys.nonceB2A
    session.recvBase = keys.nonceA2B
    session.sendDir = 'b2a'
    session.recvDir = 'a2b'
  }
  return session
}

function validateInit(frame) {
  if (!frame || frame.v !== VERSION || frame.kind !== 'hs_init') {
    throw new Error('Invalid handshake init')
  }
  const from = normalizeHex32(frame.from, 'handshake sender')
  const to = normalizeHex32(frame.to, 'handshake recipient')
  const sid = String(frame.sid || '').toLowerCase()
  if (!/^[0-9a-f]{32}$/.test(sid)) throw new Error('Invalid handshake session id')
  normalizeHex32(frame.eph, 'handshake ephemeral key')
  normalizeHex32(frame.enc, 'handshake encryption key')
  if (!/^[0-9a-f]{32}$/.test(String(frame.nonce || '').toLowerCase())) {
    throw new Error('Invalid handshake nonce')
  }
  return { ...frame, sid, from, to, nonce: String(frame.nonce).toLowerCase() }
}

function validateResp(frame) {
  if (!frame || frame.v !== VERSION || frame.kind !== 'hs_resp') {
    throw new Error('Invalid handshake response')
  }
  const from = normalizeHex32(frame.from, 'handshake sender')
  const to = normalizeHex32(frame.to, 'handshake recipient')
  const sid = String(frame.sid || '').toLowerCase()
  if (!/^[0-9a-f]{32}$/.test(sid)) throw new Error('Invalid handshake session id')
  normalizeHex32(frame.eph, 'handshake ephemeral key')
  normalizeHex32(frame.enc, 'handshake encryption key')
  if (!/^[0-9a-f]{32}$/.test(String(frame.nonce || '').toLowerCase())) {
    throw new Error('Invalid handshake nonce')
  }
  if (typeof frame.confirm !== 'string' || !frame.confirm) {
    throw new Error('Missing handshake confirmation')
  }
  return { ...frame, sid, from, to, nonce: String(frame.nonce).toLowerCase() }
}

export function createHandshakeInit(identity, peerPubHex, nowSec) {
  const self = staticIdentity(identity)
  const peer = normalizeHex32(peerPubHex, 'peer public key')
  if (peer === self.edPubHex) throw new Error('Cannot handshake with self')
  const sid = randomHex(16)
  const ephPriv = randomBytes(32)
  const nonce = randomHex(16)
  const ts = Math.floor(nowSec)
  const frame = {
    v: VERSION,
    kind: 'hs_init',
    sid,
    from: self.edPubHex,
    to: peer,
    eph: toHex(x25519.getPublicKey(ephPriv)),
    enc: self.xPubHex,
    nonce,
    ts,
  }
  return { frame, pending: { frame, peer, ephPriv, ts } }
}

export function acceptHandshake(identity, initFrame, nowSec) {
  const self = staticIdentity(identity)
  const init = validateInit(initFrame)
  if (init.to !== self.edPubHex) throw new Error('Handshake recipient mismatch')
  if (init.from === self.edPubHex) throw new Error('Handshake from self')
  const ephPriv = randomBytes(32)
  const resp = {
    v: VERSION,
    kind: 'hs_resp',
    sid: init.sid,
    from: self.edPubHex,
    to: init.from,
    eph: toHex(x25519.getPublicKey(ephPriv)),
    enc: self.xPubHex,
    nonce: randomHex(16),
    ts: Math.floor(nowSec),
  }
  const keys = deriveHandshakeKeys(init, resp, ephPriv, self.xPriv, false)
  resp.confirm = sealConfirm(keys)
  const session = newSession(keys, init.sid, init.from, false, Date.now())
  return { frame: resp, session }
}

export function finishHandshake(identity, pending, respFrame) {
  if (!pending?.frame) throw new Error('No pending handshake')
  const self = staticIdentity(identity)
  const resp = validateResp(respFrame)
  const init = validateInit(pending.frame)
  if (resp.sid !== init.sid) throw new Error('Handshake session mismatch')
  if (resp.from !== pending.peer) throw new Error('Handshake responder mismatch')
  if (resp.to !== self.edPubHex) throw new Error('Handshake recipient mismatch')
  const keys = deriveHandshakeKeys(init, resp, pending.ephPriv, self.xPriv, true)
  verifyConfirm(keys, resp.confirm)
  return newSession(keys, init.sid, pending.peer, true, Date.now())
}

export function sessionExpired(session, nowMs, maxAgeMs) {
  return !!session && maxAgeMs > 0 && nowMs - session.createdAtMs > maxAgeMs
}

export function frameKind(data) {
  return data && typeof data === 'object' && typeof data.kind === 'string' ? data.kind : ''
}

export function messageSid(data) {
  return frameKind(data) === 'msg' && typeof data.sid === 'string'
    ? data.sid.toLowerCase()
    : ''
}

function makeNonce(base, ctr) {
  const nonce = new Uint8Array(12)
  nonce.set(base, 0)
  new DataView(nonce.buffer).setBigUint64(4, BigInt(ctr), false)
  return nonce
}

function aadString(sid, dir, ctr, collection) {
  return encoder.encode(`${MESSAGE_AAD_PREFIX}|${sid}|${dir}|${ctr}|${collection}`)
}

function padFramed(payload, compressed) {
  const total = 4 + payload.length
  let size = total < PAD_BUCKET ? PAD_BUCKET : Math.ceil(total / PAD_BUCKET) * PAD_BUCKET
  const out = new Uint8Array(size)
  const length = (payload.length + (compressed ? 0 : UNCOMPRESSED_FLAG)) >>> 0
  new DataView(out.buffer).setUint32(0, length, false)
  out.set(payload, 4)
  return out
}

function unpadFramed(framed) {
  if (framed.length < 4) throw new Error('Invalid frame')
  const raw = new DataView(framed.buffer, framed.byteOffset, framed.byteLength).getUint32(0, false)
  const compressed = (raw & UNCOMPRESSED_FLAG) === 0
  const length = raw & ~UNCOMPRESSED_FLAG
  if (4 + length > framed.length) throw new Error('Invalid frame length')
  return { payload: framed.subarray(4, 4 + length), compressed }
}

async function runStream(bytes, stream, maxBytes = Infinity) {
  const writer = stream.writable.getWriter()
  const writePromise = writer.write(bytes).then(() => writer.close())
  const reader = stream.readable.getReader()
  const chunks = []
  let total = 0
  try {
    for (;;) {
      const { value, done } = await reader.read()
      if (done) break
      total += value.byteLength
      if (total > maxBytes) {
        await reader.cancel().catch(() => {})
        throw new Error('Decompressed payload exceeds limit')
      }
      chunks.push(value)
    }
    await writePromise
  } catch (err) {
    await writePromise.catch(() => {})
    throw err
  }
  const out = new Uint8Array(total)
  let offset = 0
  for (const chunk of chunks) {
    out.set(chunk, offset)
    offset += chunk.byteLength
  }
  return out
}

async function compressRaw(bytes) {
  return runStream(bytes, new CompressionStream('deflate-raw'))
}

async function decompressRaw(bytes) {
  return runStream(bytes, new DecompressionStream('deflate-raw'), MAX_DECOMPRESSED)
}

export async function inflateRaw(bytes, maxBytes = MAX_DECOMPRESSED) {
  return runStream(bytes, new DecompressionStream('deflate-raw'), maxBytes)
}

function subtleAvailable() {
  return typeof globalThis.crypto?.subtle?.importKey === 'function'
}

function aesKeysFor(session) {
  let entry = aesKeyCache.get(session)
  if (!entry) {
    entry = { send: null, recv: null }
    aesKeyCache.set(session, entry)
  }
  return entry
}

function hasNativeAes(session) {
  return session._nativeAes !== false
}

function sessionAesKey(session, direction) {
  const entry = aesKeysFor(session)
  if (entry[direction]) return entry[direction]
  if (!subtleAvailable()) return null
  const raw = direction === 'send' ? session.sendKey : session.recvKey
  const usages = direction === 'send' ? ['encrypt'] : ['decrypt']
  const promise = globalThis.crypto.subtle
    .importKey('raw', raw, { name: 'AES-GCM' }, false, usages)
    .catch(() => {
      session._nativeAes = false
      return null
    })
  entry[direction] = promise
  return promise
}

async function sealMessage(session, nonce, aad, framed) {
  if (hasNativeAes(session)) {
    const key = await sessionAesKey(session, 'send')
    if (key) {
      try {
        const out = await globalThis.crypto.subtle.encrypt(
          { name: 'AES-GCM', iv: nonce, additionalData: aad, tagLength: 128 },
          key,
          framed,
        )
        return new Uint8Array(out)
      } catch {
        session._nativeAes = false
      }
    }
  }
  return gcm(session.sendKey, nonce, aad).encrypt(framed)
}

async function openMessage(session, nonce, aad, ciphertext) {
  if (hasNativeAes(session)) {
    const key = await sessionAesKey(session, 'recv')
    if (key) {
      try {
        const out = await globalThis.crypto.subtle.decrypt(
          { name: 'AES-GCM', iv: nonce, additionalData: aad, tagLength: 128 },
          key,
          ciphertext,
        )
        return new Uint8Array(out)
      } catch {
        // Fall through to noble: a bad tag must still throw "Decryption failed".
        try {
          return gcm(session.recvKey, nonce, aad).decrypt(ciphertext)
        } catch {
          throw new Error('Decryption failed')
        }
      }
    }
  }
  try {
    return gcm(session.recvKey, nonce, aad).decrypt(ciphertext)
  } catch {
    throw new Error('Decryption failed')
  }
}

export async function sessionEncrypt(session, collection, plaintext, options = {}) {
  if (!session) throw new Error('No secure session')
  const bytes = plaintext instanceof Uint8Array ? plaintext : encoder.encode(String(plaintext))
  let payload = bytes
  let compressed = false
  if (options.noCompress !== true && bytes.length >= COMPRESS_THRESHOLD) {
    try {
      const z = await compressRaw(bytes)
      if (z.length < bytes.length) {
        payload = z
        compressed = true
      }
    } catch {
      // Compression failure falls back to the raw payload.
    }
  }
  const framed = padFramed(payload, compressed)
  const ctr = session.sendCtr
  session.sendCtr += 1
  const nonce = makeNonce(session.sendBase, ctr)
  const aad = aadString(session.sid, session.sendDir, ctr, collection)
  const ciphertext = await sealMessage(session, nonce, aad, framed)
  return {
    v: VERSION,
    kind: 'msg',
    sid: session.sid,
    ctr,
    ciphertext: b64(ciphertext),
  }
}

export async function sessionDecrypt(session, collection, data) {
  if (!session) throw new Error('No secure session')
  if (frameKind(data) !== 'msg') throw new Error('Not an encrypted message')
  if (String(data.sid || '').toLowerCase() !== session.sid) throw new Error('Session mismatch')
  const ctr = Number(data.ctr)
  if (!Number.isInteger(ctr) || ctr < 0) throw new Error('Invalid counter')
  if (typeof data.ciphertext !== 'string' || !data.ciphertext) {
    throw new Error('Missing ciphertext')
  }
  const ciphertext = unb64(data.ciphertext)
  const nonce = makeNonce(session.recvBase, ctr)
  const aad = aadString(session.sid, session.recvDir, ctr, collection)
  const framed = await openMessage(session, nonce, aad, ciphertext)
  acceptCounter(session, ctr)
  const { payload, compressed } = unpadFramed(framed)
  if (!compressed) return new Uint8Array(payload)
  return decompressRaw(payload)
}

function acceptCounter(session, ctr) {
  if (!session.hasRecv) {
    session.hasRecv = true
    session.recvMax = ctr
    session.recvSeen.add(ctr)
    return
  }
  if (ctr > session.recvMax) {
    session.recvMax = ctr
    session.recvSeen.add(ctr)
    if (session.recvMax >= REPLAY_WINDOW) {
      const cut = session.recvMax - REPLAY_WINDOW
      for (const seen of session.recvSeen) {
        if (seen < cut) session.recvSeen.delete(seen)
      }
    }
    return
  }
  if (session.recvMax - ctr >= REPLAY_WINDOW || session.recvSeen.has(ctr)) {
    throw new Error('Replayed message')
  }
  session.recvSeen.add(ctr)
}

export const __secureTestHelpers = {
  deriveKeys: (identity, init, resp, ephPriv, isInitiator) => {
    const self = staticIdentity(identity)
    const keys = deriveHandshakeKeys(init, resp, ephPriv, self.xPriv, isInitiator)
    return {
      confirm: sealConfirm(keys),
      keyA2B: toHex(keys.keyA2B),
      keyB2A: toHex(keys.keyB2A),
      nonceA2B: toHex(keys.nonceA2B),
      nonceB2A: toHex(keys.nonceB2A),
    }
  },
  toHex,
  fromHex,
  b64,
  unb64,
  randomHex,
}
