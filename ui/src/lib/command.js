// Tokenizes a shell command so the UI can dim URLs and accent env assignments.
// Pure so node --test can cover it; concatenating part.text always returns input.
const TOKEN_RE = /(https?:\/\/[^\s"']+)|([A-Z][A-Z0-9_]*)=("[^"]*"|\S+)/g

export function highlightCommand(command) {
  const input = String(command || '')
  const parts = []
  let cursor = 0
  for (const match of input.matchAll(TOKEN_RE)) {
    const index = match.index ?? 0
    if (index > cursor) parts.push({ kind: 'plain', text: input.slice(cursor, index) })
    if (match[1]) {
      parts.push({ kind: 'url', text: match[1] })
    } else {
      parts.push({ kind: 'env', text: match[2] })
      parts.push({ kind: 'op', text: '=' })
      parts.push({ kind: 'val', text: match[3] })
    }
    cursor = index + match[0].length
  }
  if (cursor < input.length) parts.push({ kind: 'plain', text: input.slice(cursor) })
  return parts
}
