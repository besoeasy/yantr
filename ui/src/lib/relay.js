// The hosted relays are the effective default until the user configures a
// list. The panel owns the authoritative list and nodes follow it.
export const DEFAULT_RELAYS = ['https://rabta.space', 'https://rabta.yantr.org']
export const DEFAULT_RELAY = DEFAULT_RELAYS.join(',')

// effectiveRelay picks the relay list to use. saved is localStorage's value,
// or null when nothing was ever configured: only that case falls back (an
// explicitly cleared list stays empty so the UI can warn).
export function effectiveRelay(saved) {
  if (saved != null) return saved
  return DEFAULT_RELAY
}

export function buildInstallCommand(publicKey, rawRelays) {
  const relays = String(rawRelays || '')
    .split(/[\s,]+/)
    .map((item) => item.trim().replace(/\/+$/, ''))
    .filter(Boolean)
  const env = relays.length ? ` BOOTSTRAP_NODES="${relays.join(',')}"` : ''
  return `curl -fsSL https://raw.githubusercontent.com/besoeasy/yantr/main/install.sh | PUBLIC_KEY=${publicKey}${env} bash`
}
