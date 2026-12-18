// Pure line and env diff helpers for the stack files editor's change preview.
// Kept dependency-free and testable under node --test.

function splitLines(text) {
  const normalized = String(text ?? '').replace(/\r\n/g, '\n').replace(/\r/g, '\n')
  if (normalized === '') return []
  return normalized.split('\n')
}

// Returns line entries { type: 'same' | 'add' | 'remove', text, oldLine, newLine }.
// Uses an LCS table for accurate ordering, with a bounded fallback for very
// large files so a huge paste cannot allocate an enormous matrix.
export function diffLines(oldText, newText) {
  const a = splitLines(oldText)
  const b = splitLines(newText)
  const out = []

  let start = 0
  while (start < a.length && start < b.length && a[start] === b[start]) start++
  let endA = a.length
  let endB = b.length
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1]) {
    endA--
    endB--
  }

  let oldNo = 1
  let newNo = 1
  for (let i = 0; i < start; i++) {
    out.push({ type: 'same', text: a[i], oldLine: oldNo++, newLine: newNo++ })
  }

  const midA = a.slice(start, endA)
  const midB = b.slice(start, endB)
  const n = midA.length
  const m = midB.length
  if (n * m > 4_000_000) {
    for (const text of midA) out.push({ type: 'remove', text, oldLine: oldNo++, newLine: null })
    for (const text of midB) out.push({ type: 'add', text, oldLine: null, newLine: newNo++ })
  } else if (n || m) {
    const dp = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1))
    for (let i = n - 1; i >= 0; i--) {
      for (let j = m - 1; j >= 0; j--) {
        dp[i][j] =
          midA[i] === midB[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1])
      }
    }
    let i = 0
    let j = 0
    while (i < n && j < m) {
      if (midA[i] === midB[j]) {
        out.push({ type: 'same', text: midA[i], oldLine: oldNo++, newLine: newNo++ })
        i++
        j++
      } else if (dp[i + 1][j] >= dp[i][j + 1]) {
        out.push({ type: 'remove', text: midA[i], oldLine: oldNo++, newLine: null })
        i++
      } else {
        out.push({ type: 'add', text: midB[j], oldLine: null, newLine: newNo++ })
        j++
      }
    }
    while (i < n) out.push({ type: 'remove', text: midA[i++], oldLine: oldNo++, newLine: null })
    while (j < m) out.push({ type: 'add', text: midB[j++], oldLine: null, newLine: newNo++ })
  }

  for (let i = endA; i < a.length; i++) {
    out.push({ type: 'same', text: a[i], oldLine: oldNo++, newLine: newNo++ })
  }
  return out
}

export function diffEnv(oldEnv, newEnv) {
  const before = oldEnv && typeof oldEnv === 'object' ? oldEnv : {}
  const after = newEnv && typeof newEnv === 'object' ? newEnv : {}
  const keys = [...new Set([...Object.keys(before), ...Object.keys(after)])].sort()
  const rows = []
  for (const key of keys) {
    const had = Object.prototype.hasOwnProperty.call(before, key)
    const has = Object.prototype.hasOwnProperty.call(after, key)
    const oldValue = had ? String(before[key] ?? '') : ''
    const newValue = has ? String(after[key] ?? '') : ''
    if (had && !has) {
      rows.push({ key, before: oldValue, after: '', status: 'removed' })
    } else if (!had && has) {
      rows.push({ key, before: '', after: newValue, status: 'added' })
    } else if (oldValue !== newValue) {
      rows.push({ key, before: oldValue, after: newValue, status: 'changed' })
    }
  }
  return rows
}

// Converts editor env rows into a plain key/value map. Invalid/blank keys are
// ignored here; saveEnv reports those errors separately.
export function envRowsToMap(rows) {
  const out = {}
  if (!Array.isArray(rows)) return out
  for (const row of rows) {
    const key = String(row?.key ?? '').trim()
    if (!key) continue
    out[key] = String(row?.value ?? '')
  }
  return out
}

export function previewStackDiff({ baseCompose = '', baseEnv = {}, compose = '', env = {} } = {}) {
  const composeRows = diffLines(baseCompose, compose)
  const envRows = diffEnv(baseEnv, env)
  const composeAdded = composeRows.filter((row) => row.type === 'add').length
  const composeRemoved = composeRows.filter((row) => row.type === 'remove').length
  return {
    compose: composeRows,
    env: envRows,
    composeAdded,
    composeRemoved,
    hasChanges: composeAdded > 0 || composeRemoved > 0 || envRows.length > 0,
  }
}

export function diffSummary(diff) {
  const parts = []
  if (diff.composeAdded || diff.composeRemoved) {
    parts.push(`compose +${diff.composeAdded} -${diff.composeRemoved}`)
  }
  if (diff.env.length) {
    parts.push(`${diff.env.length} env change${diff.env.length === 1 ? '' : 's'}`)
  }
  return parts.join(' · ') || 'No changes'
}

// Keeps changed lines plus a small window of surrounding context, with
// { type: 'gap' } separators where unchanged lines were omitted.
export function compactDiff(rows, context = 3) {
  const list = Array.isArray(rows) ? rows : []
  const keep = new Set()
  list.forEach((row, index) => {
    if (row.type === 'same' || row.type === 'gap') return
    const from = Math.max(0, index - context)
    const to = Math.min(list.length - 1, index + context)
    for (let i = from; i <= to; i++) keep.add(i)
  })
  const out = []
  let last = -2
  for (let i = 0; i < list.length; i++) {
    if (!keep.has(i)) continue
    if (i > last + 1) out.push({ type: 'gap' })
    out.push(list[i])
    last = i
  }
  if (out.length && last < list.length - 1) out.push({ type: 'gap' })
  return out
}
