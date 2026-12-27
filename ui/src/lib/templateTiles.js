// Monogram tile identity for catalog apps: the tile color follows the
// app's first category tag, falling back to a neutral tile. Shared by the
// catalog and the template detail page so an app looks the same in both.

const TAG_TILES = {
  Media: 't-media',
  Photos: 't-photos',
  Files: 't-files',
  Finance: 't-finance',
  AI: 't-ai',
  Monitoring: 't-mon',
  Development: 't-git',
  Git: 't-git',
  Network: 't-net',
  Tools: 't-tools',
  Notes: 't-notes',
  Productivity: 't-notes',
  Bitcoin: 't-mon',
  Converter: 't-tools',
  Database: 't-files',
}

export function tileClassForTags(tags) {
  const first = Array.isArray(tags) ? tags[0] : null
  return TAG_TILES[first] || 't-default'
}

export function monogramFor(name) {
  return String(name || '?').trim().charAt(0).toUpperCase() || '?'
}
