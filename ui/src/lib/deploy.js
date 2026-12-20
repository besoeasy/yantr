import { nodePath, nodesPath, stackPath } from './routes.js'
import { kvDelete, kvGet, kvSet } from './idb.js'
import { MAX_PERSISTED_AGE_MS } from './persistence.js'

// Helpers shared by the step-based deploy flow.

const CHARSETS = {
  alnum: 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789',
  hex: '0123456789abcdef',
  numeric: '0123456789',
  alpha: 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz',
  base64url: 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_',
  // Excludes $, #, @, :, ?, =, &, %, /, quotes, whitespace and brackets so
  // generated values stay safe in compose interpolation, .env files and DB URLs.
  alnum_symbols: 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789!^*()-_+.,~',
}

function randomInt(max) {
  if (globalThis.crypto?.getRandomValues) {
    const buf = new Uint32Array(1)
    // Rejection sampling keeps the distribution uniform across the alphabet.
    const limit = Math.floor(0x100000000 / max) * max
    let value
    do {
      globalThis.crypto.getRandomValues(buf)
      value = buf[0]
    } while (value >= limit)
    return value % max
  }
  return Math.floor(Math.random() * max)
}

function secretCharset(rule) {
  return CHARSETS[rule?.charset] || CHARSETS.alnum
}

function secretLength(rule) {
  return Math.max(1, Math.min(256, Number.parseInt(rule?.length, 10) || 20))
}

// Rough strength of a generated secret, in bits of entropy.
export function secretEntropyBits(rule) {
  const bits = secretLength(rule) * Math.log2(secretCharset(rule).length)
  return Math.round(bits)
}

// Bucket the entropy so the UI can badge a secret as strong, fair or weak.
export function secretStrength(rule) {
  const bits = secretEntropyBits(rule)
  if (bits >= 100) return 'strong'
  if (bits >= 70) return 'fair'
  return 'weak'
}

export function generateSecret(rule) {
  const chars = secretCharset(rule)
  const length = secretLength(rule)
  let value = ''
  for (let i = 0; i < length; i++) value += chars[randomInt(chars.length)]
  return value
}

// Generate one value per variable, avoiding collisions between them. Tiny
// alphabets can exhaust the space, so give up after a few tries and accept a
// repeat rather than looping forever.
export function generateEnv(generators) {
  const env = {}
  const seen = new Set()
  for (const [name, rule] of Object.entries(generators || {})) {
    let value = generateSecret(rule)
    for (let attempt = 0; attempt < 8 && seen.has(value); attempt++) value = generateSecret(rule)
    seen.add(value)
    env[name] = value
  }
  return env
}

export function envToText(env) {
  return Object.entries(env)
    .map(([key, value]) => `${key}=${value}`)
    .join('\n')
}

// Replace only the keys we generated, keeping custom lines, comments and the
// position of existing entries; new keys are appended at the end.
export function mergeEnvText(text, env) {
  const generated = new Map(Object.entries(env || {}))
  const replaced = new Set()
  const lines = String(text ?? '').split('\n').map((line) => {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) return line
    const idx = trimmed.indexOf('=')
    if (idx <= 0) return line
    const key = trimmed.slice(0, idx).trim()
    if (!generated.has(key) || replaced.has(key)) return line
    replaced.add(key)
    return `${key}=${generated.get(key)}`
  })
  while (lines.length && !lines[lines.length - 1].trim()) lines.pop()
  const missing = [...generated].filter(([key]) => !replaced.has(key))
  if (missing.length) {
    if (lines.length) lines.push('')
    for (const [key, value] of missing) lines.push(`${key}=${value}`)
  }
  return lines.join('\n')
}

// Append empty KEY= placeholder lines for required manual variables that are
// not yet present in text, keeping existing entries and comments untouched.
export function ensureEnvPlaceholders(text, names) {
  const required = [...new Set((names || []).map((n) => String(n || '').trim()).filter(Boolean))]
  if (!required.length) return String(text ?? '')
  const existing = new Set()
  const lines = String(text ?? '').split('\n')
  for (const line of lines) {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    const idx = trimmed.indexOf('=')
    if (idx > 0) existing.add(trimmed.slice(0, idx).trim())
  }
  const missing = required.filter((name) => !existing.has(name))
  if (!missing.length) return String(text ?? '')
  while (lines.length && !lines[lines.length - 1].trim()) lines.pop()
  if (lines.length) lines.push('')
  for (const name of missing) lines.push(`${name}=`)
  return lines.join('\n')
}

// Drafts keep generated secrets stable while the user navigates away from the
// deploy form and back. Storage is optional so private windows degrade to a
// fresh generation instead of an error.
export function envDraftKey(machineId, slug) {
  return `yantr.env.${machineId || 'local'}.${slug || 'blank'}`
}

export async function loadEnvDraft(key, now = Date.now()) {
  return (await kvGet(key, now)) || ''
}

export async function saveEnvDraft(key, text, now = Date.now()) {
  const value = String(text ?? '')
  if (value.trim()) await kvSet(key, value, { now, ttlMs: MAX_PERSISTED_AGE_MS })
  else await kvDelete(key)
}

const ENV_KEY_RE = /^[A-Za-z_][A-Za-z0-9_]*$/

function finishEnvIssues(issues) {
  issues.sort((a, b) => (a.line || 0) - (b.line || 0))
  const errors = issues.filter((i) => i.severity === 'error').length
  const warnings = issues.length - errors
  return { issues, errors, warnings, ok: errors === 0 }
}

// Lint KEY=VALUE rows ({key, value}) from the environment form. A row that is
// completely empty is ignored so placeholder rows never error.
export function lintEnvEntries(entries, options = {}) {
  const issues = []
  const seen = new Map()
  ;(entries || []).forEach((entry, index) => {
    const rawKey = String(entry?.key ?? '')
    const value = String(entry?.value ?? '')
    const line = entry?.line ?? index + 1
    if (!rawKey.trim() && !value.trim()) return
    const key = rawKey.trim()
    if (!key) {
      issues.push({ severity: 'error', line, key, message: 'Value has no variable name.' })
      return
    }
    if (rawKey !== key) {
      issues.push({ severity: 'warning', line, key, message: `Key “${key}” has surrounding whitespace.` })
    }
    if (!ENV_KEY_RE.test(key)) {
      issues.push({ severity: 'error', line, key, message: `“${key}” is not a valid variable name.` })
    } else if (key !== key.toUpperCase()) {
      issues.push({ severity: 'warning', line, key, message: `Variable names are usually uppercase: ${key.toUpperCase()}.` })
    }
    if (seen.has(key)) {
      issues.push({ severity: 'error', line, key, message: `Duplicate variable “${key}” (first at line ${seen.get(key).line}).` })
    } else {
      seen.set(key, { line, value })
    }
  })
  const generatorKeys = new Set(Object.keys(options.generators || {}))
  for (const name of generatorKeys) {
    const hit = seen.get(name)
    if (!hit) {
      issues.push({ severity: 'warning', line: 0, key: name, message: `Generated variable ${name} is not set.` })
    } else if (!hit.value.trim()) {
      issues.push({ severity: 'warning', line: hit.line, key: name, message: `${name} is empty; fill it before deploying.` })
    }
  }
  for (const name of new Set(options.required || [])) {
    if (generatorKeys.has(name)) continue
    const hit = seen.get(name)
    if (!hit) {
      issues.push({ severity: 'warning', line: 0, key: name, message: `Required variable ${name} is not set.` })
    } else if (!hit.value.trim()) {
      issues.push({ severity: 'warning', line: hit.line, key: name, message: `${name} is empty; fill it before deploying.` })
    }
  }
  return finishEnvIssues(issues)
}

// Lint a .env textarea (one KEY=VALUE per line, # comments allowed).
export function lintEnvText(text, options = {}) {
  const entries = []
  const issues = []
  const lines = String(text ?? '').split('\n')
  lines.forEach((raw, index) => {
    const trimmed = raw.trim()
    if (!trimmed || trimmed.startsWith('#')) return
    const eq = trimmed.indexOf('=')
    if (eq <= 0) {
      issues.push({ severity: 'error', line: index + 1, key: '', message: 'Expected KEY=VALUE on this line.' })
      return
    }
    entries.push({ key: trimmed.slice(0, eq), value: trimmed.slice(eq + 1), line: index + 1 })
  })
  const result = lintEnvEntries(entries, options)
  result.issues.push(...issues)
  return finishEnvIssues(result.issues)
}

// Best-effort KEY=VALUE map for previews: malformed lines are skipped instead
// of failing the whole environment like parseEnv does before a deploy.
export function peekEnv(text) {
  const env = {}
  for (const line of String(text ?? '').split('\n')) {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    const idx = trimmed.indexOf('=')
    if (idx <= 0) continue
    env[trimmed.slice(0, idx).trim()] = trimmed.slice(idx + 1)
  }
  return env
}

export function parseEnv(text) {
  const env = {}
  for (const line of String(text ?? '').split('\n')) {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    const idx = trimmed.indexOf('=')
    if (idx <= 0) throw new Error(`Invalid env line: ${trimmed}`)
    env[trimmed.slice(0, idx).trim()] = trimmed.slice(idx + 1)
  }
  return env
}

// After a successful stack.deploy, land on the stack's own page so the new
// ports and services are immediately visible. Fall back to the machine page if
// the node did not return an id.
export function deployDestination(machineId, info) {
  if (!machineId) return nodesPath()
  if (info?.id) return `${stackPath(machineId, info.id)}?deployed=1`
  return nodePath(machineId)
}
