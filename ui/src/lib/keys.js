// Ed25519 identity for the panel, stored locally in the browser.
// The public key is what nodes trust as their admin; the private key never leaves this origin.
import { argon2idAsync } from '@noble/hashes/argon2.js'

const STORAGE_KEY = 'yantr-identity'

export function toHex(bytes) {
  return [...new Uint8Array(bytes)].map((b) => b.toString(16).padStart(2, '0')).join('')
}

export function fromHex(hex) {
  const clean = hex.trim().toLowerCase().replace(/[^0-9a-f]/g, '')
  if (clean.length % 2 !== 0) throw new Error('Invalid hex')
  const out = new Uint8Array(clean.length / 2)
  for (let i = 0; i < out.length; i++) out[i] = parseInt(clean.slice(i * 2, i * 2 + 2), 16)
  return out
}

export function b64(bytes) {
  let s = ''
  for (const b of new Uint8Array(bytes)) s += String.fromCharCode(b)
  return btoa(s)
}

export function unb64(str) {
  const s = atob(str.trim())
  const out = new Uint8Array(s.length)
  for (let i = 0; i < s.length; i++) out[i] = s.charCodeAt(i)
  return out
}

export function fingerprint(publicHex) {
  const hex = publicHex.trim().toLowerCase()
  return hex.slice(0, 8).match(/.{1,4}/g)?.join(' ') ?? ''
}

// Formats a node's display name from its Network identity (hostname override,
// falling back to node_name/hostname) plus the last 4 hex chars of its public key.
export function nodeDisplayName({ hostnameOverride = '', nodeName = '', hostname = '', publicKey = '' } = {}) {
  const base = String(hostnameOverride || nodeName || hostname || '').trim() || 'node'
  const key = String(publicKey || '').trim().toLowerCase().replace(/^ed25519:/, '')
  if (key.length < 4) return base
  const suffix = key.slice(-4)
  return base.toLowerCase().endsWith(`-${suffix}`) ? base : `${base}-${suffix}`
}

export async function generateIdentity() {
  const pair = await crypto.subtle.generateKey({ name: 'Ed25519' }, true, ['sign', 'verify'])
  const publicHex = toHex(await crypto.subtle.exportKey('raw', pair.publicKey))
  const privateB64 = b64(await crypto.subtle.exportKey('pkcs8', pair.privateKey))
  return { publicHex, privateB64 }
}

// Accept either a bare base64 private key or the full text of a downloaded
// yantr backup file.
export function parsePrivateKeyInput(input) {
  const raw = String(input || '').trim()
  if (!raw) throw new Error('Private key is empty')
  const marker = raw.match(/private key \(base64\):\s*\r?\n\s*([A-Za-z0-9+/=]+)/i)
  if (marker) return marker[1].trim()
  const lines = raw
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)
  const candidates = lines.filter((line) => /^[A-Za-z0-9+/=]{40,}$/.test(line))
  if (candidates.length) return candidates[candidates.length - 1]
  return raw.replace(/\s+/g, '')
}

export async function restoreIdentity(input, password = '') {
  let plainInput = input
  if (isEncryptedBackup(input)) {
    plainInput = await decryptBackup(input, password)
  }
  const privateB64 = parsePrivateKeyInput(plainInput)
  const privateKey = await crypto.subtle.importKey(
    'pkcs8',
    unb64(privateB64),
    { name: 'Ed25519' },
    true,
    ['sign'],
  )
  const jwk = await crypto.subtle.exportKey('jwk', privateKey)
  const b64url = jwk.x.replace(/-/g, '+').replace(/_/g, '/')
  const padded = b64url + '='.repeat((4 - (b64url.length % 4)) % 4)
  const publicKey = await crypto.subtle.importKey(
    'raw',
    unb64(padded),
    { name: 'Ed25519' },
    true,
    ['verify'],
  )
  const publicHex = toHex(await crypto.subtle.exportKey('raw', publicKey))
  return { publicHex, privateB64: privateB64.trim() }
}

export function loadIdentity() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw)
    return parsed?.publicHex && parsed?.privateB64 ? parsed : null
  } catch {
    return null
  }
}

export function saveIdentity(identity) {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(identity))
}

export function clearIdentity() {
  localStorage.removeItem(STORAGE_KEY)
}

// ── Password-protected backup export ───────────────────────────────────────
const ENCRYPTED_HEADER = 'yantr encrypted backup v2'
const ARGON2_M_KIB = 19456 // 19 MiB (OWASP-recommended Argon2id baseline)
const ARGON2_T = 2
const ARGON2_P = 1
const ARGON2_MIN_M = 8192
const ARGON2_MAX_M = 65536
const ARGON2_MIN_T = 1
const ARGON2_MAX_T = 10
const ARGON2_MIN_P = 1
const ARGON2_MAX_P = 4

export function isEncryptedBackup(input) {
  return String(input || '').trim().toLowerCase().startsWith(ENCRYPTED_HEADER)
}

function boundedInt(raw, min, max, label) {
  const value = Number(raw)
  if (!Number.isInteger(value) || value < min || value > max) {
    throw new Error(`Invalid backup parameter: ${label} must be between ${min} and ${max}.`)
  }
  return value
}

function parseEncryptedBackup(input) {
  const raw = String(input || '')
  if (!isEncryptedBackup(raw)) throw new Error('This is not an encrypted yantr backup.')
  const field = (name) => {
    const match = raw.match(new RegExp(`^${name}:\\s*(.+)$`, 'im'))
    return match?.[1]?.trim() || ''
  }
  const kdf = field('kdf').toLowerCase()
  if (kdf !== 'argon2id') throw new Error('Unsupported backup KDF.')
  const m = boundedInt(field('m'), ARGON2_MIN_M, ARGON2_MAX_M, 'm')
  const t = boundedInt(field('t'), ARGON2_MIN_T, ARGON2_MAX_T, 't')
  const p = boundedInt(field('p'), ARGON2_MIN_P, ARGON2_MAX_P, 'p')
  const salt = field('salt')
  const iv = field('iv')
  const ciphertext = field('ciphertext')
  if (!salt || !iv || !ciphertext) {
    throw new Error('This encrypted backup file is incomplete.')
  }
  return { m, t, p, salt, iv, ciphertext }
}

async function deriveBackupKey(password, salt, { m, t, p }) {
  const rawKey = await argon2idAsync(new TextEncoder().encode(password), salt, {
    m,
    t,
    p,
    dkLen: 32,
    maxmem: ARGON2_MAX_M * 1024,
  })
  return crypto.subtle.importKey('raw', rawKey, { name: 'AES-GCM', length: 256 }, false, [
    'encrypt',
    'decrypt',
  ])
}

export async function encryptBackup(privateB64, password, publicHex = '') {
  const pass = String(password || '')
  if (pass.length < 8) throw new Error('Use a password of at least 8 characters.')
  if (!String(privateB64 || '').trim()) throw new Error('No private key to back up.')
  const salt = crypto.getRandomValues(new Uint8Array(16))
  const iv = crypto.getRandomValues(new Uint8Array(12))
  const key = await deriveBackupKey(pass, salt, { m: ARGON2_M_KIB, t: ARGON2_T, p: ARGON2_P })
  const ciphertext = await crypto.subtle.encrypt(
    { name: 'AES-GCM', iv },
    key,
    new TextEncoder().encode(String(privateB64).trim()),
  )
  const lines = [
    ENCRYPTED_HEADER,
    `generated: ${new Date().toISOString()}`,
  ]
  if (publicHex) {
    lines.push(`public key: ${publicHex}`, `fingerprint: ${fingerprint(publicHex)}`)
  }
  lines.push(
    'kdf: argon2id',
    `m: ${ARGON2_M_KIB}`,
    `t: ${ARGON2_T}`,
    `p: ${ARGON2_P}`,
    `salt: ${b64(salt)}`,
    `iv: ${b64(iv)}`,
    `ciphertext: ${b64(new Uint8Array(ciphertext))}`,
    '',
    'This backup is encrypted with your password.',
    'Restore it in yantr by choosing this file and entering the same password.',
    '',
  )
  return lines.join('\n')
}

export async function decryptBackup(input, password = '') {
  const pass = String(password || '')
  if (!pass) throw new Error('This backup is encrypted. Enter its password to restore.')
  const parsed = parseEncryptedBackup(input)
  const saltBytes = unb64(parsed.salt)
  const ivBytes = unb64(parsed.iv)
  if (saltBytes.length < 16 || ivBytes.length !== 12) {
    throw new Error('This encrypted backup file is invalid.')
  }
  try {
    const key = await deriveBackupKey(pass, saltBytes, parsed)
    const plain = await crypto.subtle.decrypt(
      { name: 'AES-GCM', iv: ivBytes },
      key,
      unb64(parsed.ciphertext),
    )
    return new TextDecoder().decode(plain)
  } catch {
    throw new Error('Wrong password or corrupted backup file.')
  }
}
