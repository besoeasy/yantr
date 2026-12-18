// App-colored stack tiles: match the stack against the bundled template
// catalog when possible, then derive a stable hue from its name or id so
// custom stacks keep a recognizable color across reloads.
const PALETTE = [158, 199, 262, 32, 342, 187, 221, 14]

function normalize(value) {
  return String(value || '').trim().toLowerCase()
}

export function stackAppearance(stack, catalog = []) {
  const name = normalize(stack?.metadata?.name || stack?.id)
  const id = normalize(stack?.id)
  const template =
    catalog.find((entry) => {
      const slug = normalize(entry?.slug)
      const tplName = normalize(entry?.name)
      if (!slug && !tplName) return false
      return (
        (slug && (id === slug || id.startsWith(`${slug}-`) || name === slug)) ||
        (tplName && name === tplName)
      )
    }) || null
  const key = normalize(template?.slug) || name || id || 'stack'
  let hash = 7
  for (const char of key) hash = (hash * 31 + char.codePointAt(0)) >>> 0
  return {
    hue: PALETTE[hash % PALETTE.length],
    icon: template?.icon || '',
    matched: !!template,
  }
}
