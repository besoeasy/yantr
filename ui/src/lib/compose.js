// Compose lint and format helpers. These run in the panel so the editor can
// point at the exact line before anything is sent to a node; the rules mirror
// daemon/compose/compose.go so local lint and the node's stack.validate agree.
import { isMap, isSeq, parseDocument } from 'yaml'

const ENV_NAME_RE = /^[A-Za-z_][A-Za-z0-9_]*$/
const CHARSETS = new Set(['alnum', 'hex', 'numeric', 'alpha', 'base64url', 'alnum_symbols'])
const PROTOCOLS = new Set(['HTTP', 'HTTPS', 'TCP', 'UDP'])
const TOP_LEVEL_KEYS = new Set([
  'name',
  'version',
  'services',
  'networks',
  'volumes',
  'configs',
  'secrets',
  'include',
  'models',
])

function positionAt(text, offset) {
  const end = Math.max(0, Math.min(offset, text.length))
  let line = 1
  let lineStart = 0
  for (let i = 0; i < end; i++) {
    if (text.charCodeAt(i) === 10) {
      line += 1
      lineStart = i + 1
    }
  }
  return { line, column: end - lineStart + 1 }
}

function nodePosition(text, node, fallback = { line: 1, column: 1 }) {
  const offset = Array.isArray(node?.range) ? node.range[0] : null
  return offset == null ? fallback : positionAt(text, offset)
}

// prettyErrors appends the offending snippet to the message; keep the first line.
function cleanMessage(message) {
  return String(message || '').split('\n')[0].replace(/ at line \d+, column \d+:?$/, '').trim()
}

function parse(source) {
  return parseDocument(source, { prettyErrors: true, strict: true, uniqueKeys: true })
}

function envKeysOf(service) {
  const env = service?.environment
  if (Array.isArray(env)) {
    return env.map((entry) => String(entry).split('=')[0].trim())
  }
  if (env && typeof env === 'object') return Object.keys(env)
  return []
}

// Every ${VAR} a service mentions anywhere in its definition, so generated
// secrets count as used even when they are mapped into another variable, e.g.
// POSTGRES_PASSWORD: ${DB_PASSWORD}. $$ escapes a literal dollar.
function envRefsOf(value, out = new Set()) {
  if (typeof value === 'string') {
    const text = value.replace(/\$\$/g, '')
    for (const match of text.matchAll(/\$\{([A-Za-z_][A-Za-z0-9_]*)/g)) out.add(match[1])
  } else if (Array.isArray(value)) {
    for (const item of value) envRefsOf(item, out)
  } else if (value && typeof value === 'object') {
    for (const item of Object.values(value)) envRefsOf(item, out)
  }
  return out
}

// Runtime variables injected automatically by daemon/agent/compose.go (podmanCLIEnv).
const AGENT_PROVIDED_ENV = new Set(['HOST_PODMAN_SOCKET', 'CONTAINER_HOST'])

// Collect ${VAR} interpolations that require a value (bare ${VAR}, ${VAR:?err},
// or ${VAR?err}). Expressions with defaults or alternates (${VAR:-...},
// ${VAR-...}, ${VAR:=...}, ${VAR:+...}, ${VAR+...}) are optional. $$ escapes a
// literal dollar sign, and nested braces inside defaults are skipped cleanly.
function collectRequiredEnvRefs(value, out) {
  if (typeof value === 'string') {
    const text = value.replace(/\$\$/g, '')
    for (let i = 0; i < text.length; i++) {
      if (text[i] !== '$' || text[i + 1] !== '{') continue
      let depth = 1
      let j = i + 2
      while (j < text.length && depth > 0) {
        if (text[j] === '{') depth += 1
        else if (text[j] === '}') depth -= 1
        j += 1
      }
      if (depth !== 0) break
      const expr = text.slice(i + 2, j - 1)
      const match = expr.match(/^([A-Za-z_][A-Za-z0-9_]*)(.*)$/s)
      if (match) {
        const [, name, rest] = match
        if (rest === '' || rest.startsWith('?') || rest.startsWith(':?')) {
          out.add(name)
        }
      }
      i = j - 1
    }
  } else if (Array.isArray(value)) {
    for (const item of value) collectRequiredEnvRefs(item, out)
  } else if (value && typeof value === 'object') {
    for (const item of Object.values(value)) collectRequiredEnvRefs(item, out)
  }
  return out
}

/**
 * Return required environment variable names referenced by services in a
 * compose file that have no default and are not auto-generated or injected by
 * the agent (e.g. HOST_PODMAN_SOCKET).
 */
export function requiredEnvVars(text, options = {}) {
  const source = String(text ?? '')
  if (!source.trim()) return []
  const doc = parse(source)
  if (doc.errors.length || !isMap(doc.contents)) return []
  const data = doc.toJS() || {}
  const services = data.services
  if (!services || typeof services !== 'object' || Array.isArray(services)) return []
  const excluded = new Set(AGENT_PROVIDED_ENV)
  for (const key of Object.keys(data['x-yantr']?.env_generators || {})) excluded.add(key)
  for (const key of Object.keys(options.generators || {})) excluded.add(key)
  const found = new Set()
  for (const service of Object.values(services)) {
    collectRequiredEnvRefs(service, found)
  }
  return [...found].filter((name) => !excluded.has(name))
}

/**
 * Lint a compose file. Returns { issues, errors, warnings, ok }, with issues
 * sorted by position and each carrying { severity, message, line, column }.
 */
export function lintCompose(text) {
  const source = String(text ?? '')
  const issues = []
  const add = (severity, message, position) => {
    issues.push({
      severity,
      message,
      line: position?.line || 1,
      column: position?.column || 1,
    })
  }

  if (!source.trim()) {
    add('error', 'Compose file is empty.', { line: 1, column: 1 })
    return finish(issues)
  }

  const doc = parse(source)
  for (const err of doc.errors) {
    const pos = err.linePos?.[0]
    add('error', cleanMessage(err.message), pos ? { line: pos.line, column: pos.col } : null)
  }
  for (const warn of doc.warnings || []) {
    const pos = warn.linePos?.[0]
    add('warning', cleanMessage(warn.message), pos ? { line: pos.line, column: pos.col } : null)
  }
  if (doc.errors.length) return finish(issues)

  if (!isMap(doc.contents)) {
    add('error', 'Compose file must be a mapping of top-level keys.', { line: 1, column: 1 })
    return finish(issues)
  }

  const data = doc.toJS() || {}
  const rootPos = { line: 1, column: 1 }
  const posOf = (key, fallback) => nodePosition(source, doc.get(key, true), fallback || rootPos)

  for (const key of Object.keys(data)) {
    if (!TOP_LEVEL_KEYS.has(key) && !key.startsWith('x-')) {
      add('warning', `Unknown top-level key “${key}”.`, posOf(key))
    }
  }

  const services = data.services
  const servicesNode = doc.get('services', true)
  if (!services || typeof services !== 'object' || Array.isArray(services)) {
    add('error', 'A services: block with at least one service is required.', nodePosition(source, servicesNode))
  } else if (!Object.keys(services).length) {
    add('error', 'services: must define at least one service.', nodePosition(source, servicesNode))
  } else {
    const serviceNames = new Set(Object.keys(services))
    for (const [name, service] of Object.entries(services)) {
      const servicePos = nodePosition(source, servicesNode?.items?.find((item) => String(item.key?.value ?? item.key) === name)?.key, posOf('services'))
      if (!service || typeof service !== 'object' || Array.isArray(service)) {
        add('error', `Service “${name}” must be a mapping.`, servicePos)
        continue
      }
      if (!service.image && !service.build && !service.extends) {
        add('warning', `Service “${name}” has no image, build or extends.`, servicePos)
      }
      if (service.image !== undefined && (typeof service.image !== 'string' || !service.image.trim())) {
        add('error', `Service “${name}”: image must be a non-empty string.`, servicePos)
      }
      if (service.ports !== undefined) {
        if (!Array.isArray(service.ports)) {
          add('error', `Service “${name}”: ports must be a list.`, servicePos)
        } else {
          for (const entry of service.ports) {
            const ok = typeof entry === 'string' || typeof entry === 'number' || (entry && typeof entry === 'object')
            if (!ok) add('error', `Service “${name}”: ports entries must be strings, numbers or mappings.`, servicePos)
          }
        }
      }
      const depends = service.depends_on
      const deps = Array.isArray(depends) ? depends : depends && typeof depends === 'object' ? Object.keys(depends) : []
      for (const dep of deps) {
        if (!serviceNames.has(String(dep))) {
          add('error', `Service “${name}” depends on unknown service “${dep}”.`, servicePos)
        }
      }
    }
  }

  // ── x-yantr block ──────────────────────────────────────────────────
  const meta = data['x-yantr']
  const metaPos = posOf('x-yantr')
  if (meta === undefined) {
    add('error', 'An x-yantr: block with at least a name is required.', posOf('services'))
  } else if (!meta || typeof meta !== 'object' || Array.isArray(meta)) {
    add('error', 'x-yantr: must be a mapping.', metaPos)
  } else {
    if (typeof meta.name !== 'string' || !meta.name.trim()) {
      add('error', 'x-yantr.name is required.', metaPos)
    }
    if (meta.tags !== undefined) {
      if (!Array.isArray(meta.tags) || meta.tags.length < 1 || meta.tags.length > 3) {
        add('error', 'x-yantr.tags must have 1-3 tags.', metaPos)
      } else {
        meta.tags.forEach((tag, index) => {
          if (typeof tag !== 'string' || !tag.trim()) {
            add('error', `x-yantr.tags[${index}]: must be a non-empty string.`, metaPos)
          }
        })
      }
    }
    if (meta.notes !== undefined && (!Array.isArray(meta.notes) || meta.notes.some((n) => typeof n !== 'string'))) {
      add('warning', 'x-yantr.notes must be a list of strings.', metaPos)
    }
    const serviceNames = new Set(services && typeof services === 'object' ? Object.keys(services) : [])
    const seenPorts = new Map()
    if (meta.ports !== undefined) {
      if (!Array.isArray(meta.ports)) {
        add('error', 'x-yantr.ports must be a list.', metaPos)
      } else {
        meta.ports.forEach((port, index) => {
          const where = `x-yantr.ports[${index}]`
          if (!port || typeof port !== 'object' || Array.isArray(port)) {
            add('error', `${where}: must be a mapping with port, protocol and service.`, metaPos)
            return
          }
          const protocol = String(port.protocol || 'HTTP').trim().toUpperCase()
          if (!PROTOCOLS.has(protocol)) {
            add('error', `${where}: unsupported protocol “${port.protocol}” (use HTTP, HTTPS, TCP or UDP).`, metaPos)
          }
          const num = Number(port.port)
          if (!Number.isInteger(num) || num < 1 || num > 65535) {
            add('error', `${where}: port ${port.port} is out of range (1–65535).`, metaPos)
          }
          if (!port.service || !String(port.service).trim()) {
            add('error', `${where}: service is required.`, metaPos)
          } else if (services && !serviceNames.has(String(port.service).trim())) {
            add('error', `${where}: unknown service “${port.service}”.`, metaPos)
          }
          if (port.show !== undefined && typeof port.show !== 'boolean') {
            add('warning', `${where}: show should be true or false.`, metaPos)
          }
          if (port.label !== undefined && typeof port.label !== 'string') {
            add('warning', `${where}: label should be a string.`, metaPos)
          }
          const key = `${protocol}/${num}`
          if (seenPorts.has(key)) {
            add('error', `${where}: duplicate port ${key} (also declared at index ${seenPorts.get(key)}).`, metaPos)
          } else {
            seenPorts.set(key, index)
          }
        })
      }
    }
    if (meta.env_generators !== undefined) {
      if (!meta.env_generators || typeof meta.env_generators !== 'object' || Array.isArray(meta.env_generators)) {
        add('error', 'x-yantr.env_generators must be a mapping of variable name to {length, charset}.', metaPos)
      } else {
        const usedEnv = new Set()
        if (services && typeof services === 'object') {
          for (const service of Object.values(services)) {
            for (const key of envKeysOf(service)) usedEnv.add(key)
            for (const key of envRefsOf(service)) usedEnv.add(key)
          }
        }
        for (const [key, gen] of Object.entries(meta.env_generators)) {
          const where = `x-yantr.env_generators.${key}`
          if (!ENV_NAME_RE.test(key)) {
            add('error', `${where}: “${key}” is not an environment variable name.`, metaPos)
          }
          if (!gen || typeof gen !== 'object') {
            add('error', `${where}: must be a mapping with length and charset.`, metaPos)
            continue
          }
          if (!Number.isInteger(Number(gen.length)) || Number(gen.length) < 1) {
            add('error', `${where}.length must be a positive integer.`, metaPos)
          }
          if (!CHARSETS.has(String(gen.charset))) {
            add('error', `${where}.charset: unsupported charset “${gen.charset}”.`, metaPos)
          }
          if (!usedEnv.has(key)) {
            add('warning', `${where}: no service environment references ${key}.`, metaPos)
          }
        }
      }
    }
  }

  return finish(issues)
}

function finish(issues) {
  issues.sort((a, b) => a.line - b.line || a.column - b.column)
  const errors = issues.filter((i) => i.severity === 'error').length
  const warnings = issues.length - errors
  return { issues, errors, warnings, ok: errors === 0 }
}

/**
 * Pretty-print a compose file with two-space indentation, leaving comments and
 * scalar styles alone. Invalid YAML is returned untouched with its issues.
 */
export function formatCompose(text) {
  const source = String(text ?? '')
  const issues = lintCompose(source)
  const doc = parse(source)
  // Formatting cannot help YAML that does not parse; leave it untouched.
  if (!source.trim() || doc.errors.length) {
    return { text: source, formatted: false, issues }
  }
  let out = doc.toString({ indent: 2, lineWidth: 0 })
  if (!out.endsWith('\n')) out += '\n'
  if (out === source) return { text: source, formatted: false, issues }
  const after = lintCompose(out)
  if (after.errors > issues.errors) return { text: source, formatted: false, issues }
  return { text: out, formatted: true, issues: after }
}

export function isComposeFormatted(text) {
  const source = String(text ?? '')
  return formatCompose(source).text === source
}
