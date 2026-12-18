// Helpers for the live logs modal: safe download names, line filtering,
// severity filtering and match highlighting. Kept pure so they are testable
// under node --test.

// Builds a safe download filename for container logs.
export function logDownloadName(title) {
  const base = String(title || 'container')
    .trim()
    .replace(/[^A-Za-z0-9._-]+/g, '-')
    .replace(/^-+|-+$/g, '')
  const safe = base || 'container'
  return /\.log$/i.test(safe) ? safe : `${safe}.log`
}

export function splitLogLines(text) {
  const normalized = String(text ?? '').replace(/\r\n/g, '\n').replace(/\r/g, '\n')
  if (!normalized) return []
  const lines = normalized.split('\n')
  if (lines.length && lines[lines.length - 1] === '') lines.pop()
  return lines
}

const ERROR_RE = /(^|[^a-z])(error|err|fatal|panic|exception|failed|failure|critical|crit)([^a-z]|$)/i
const WARN_RE = /(^|[^a-z])(warn|warning)([^a-z]|$)/i

export function isErrorLogLine(line) {
  return ERROR_RE.test(String(line ?? ''))
}

export function isWarningLogLine(line) {
  const text = String(line ?? '')
  return !isErrorLogLine(text) && WARN_RE.test(text)
}

// Filters log lines by severity (all | error | warning) and a case-insensitive
// substring query. Counts in the result always describe all original lines.
export function filterLogLines(text, query, severity = 'all') {
  const lines = splitLogLines(text)
  let errorCount = 0
  let warningCount = 0
  for (const line of lines) {
    if (isErrorLogLine(line)) errorCount++
    else if (isWarningLogLine(line)) warningCount++
  }
  const needle = String(query ?? '').trim().toLowerCase()
  const level = severity === 'error' || severity === 'warning' ? severity : 'all'
  const matched = lines.filter((line) => {
    if (level === 'error' && !isErrorLogLine(line)) return false
    if (level === 'warning' && !isWarningLogLine(line)) return false
    return !needle || line.toLowerCase().includes(needle)
  })
  return {
    lines: matched,
    total: lines.length,
    matched: matched.length,
    query: needle,
    severity: level,
    errorCount,
    warningCount,
  }
}

// Splits one line into plain and matched segments for highlighting without
// using HTML injection.
export function logLineSegments(line, query) {
  const text = String(line ?? '')
  const needle = String(query ?? '').trim().toLowerCase()
  if (!needle || !text) return [{ text, match: false }]
  const lower = text.toLowerCase()
  const out = []
  let index = 0
  while (index <= text.length) {
    const pos = lower.indexOf(needle, index)
    if (pos === -1) break
    if (pos > index) out.push({ text: text.slice(index, pos), match: false })
    out.push({ text: text.slice(pos, pos + needle.length), match: true })
    index = pos + needle.length
  }
  if (index < text.length) out.push({ text: text.slice(index), match: false })
  return out.length ? out : [{ text, match: false }]
}

// Returns the currently visible log lines as text, so copy/download can match
// the active severity and text filters.
export function filteredLogText(text, query, severity = 'all') {
  return filterLogLines(text, query, severity).lines.join('\n')
}

const LOG_PREFS_KEY = 'yantr.logs.prefs'
const LOG_SEVERITIES = ['all', 'error', 'warning']

// Reads remembered wrap/severity preferences from a Web Storage-like object.
export function readLogPrefs(storage) {
  const defaults = { wrap: true, severity: 'all' }
  try {
    const raw = storage?.getItem?.(LOG_PREFS_KEY)
    if (!raw) return defaults
    const parsed = JSON.parse(raw)
    return {
      wrap: typeof parsed?.wrap === 'boolean' ? parsed.wrap : defaults.wrap,
      severity: LOG_SEVERITIES.includes(parsed?.severity) ? parsed.severity : defaults.severity,
    }
  } catch {
    return defaults
  }
}

export function writeLogPrefs(storage, prefs) {
  try {
    const wrap = typeof prefs?.wrap === 'boolean' ? prefs.wrap : true
    const severity = LOG_SEVERITIES.includes(prefs?.severity) ? prefs.severity : 'all'
    storage?.setItem?.(LOG_PREFS_KEY, JSON.stringify({ wrap, severity }))
  } catch {
    // Storage can be unavailable (private mode, quota); preferences are optional.
  }
}
