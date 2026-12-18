// The hosted relay is the effective default until the user configures one;
// nodes and the panel must agree on the same relay list.
export const DEFAULT_RELAY = 'https://rabta.space'

// effectiveRelay picks the relay to use. saved is localStorage's value, or
// null when nothing was ever configured: only that case falls back (an
// explicitly cleared relay stays empty so the UI can warn).
export function effectiveRelay(saved, envRelay) {
  if (saved !== null) return saved
  return String(envRelay || '').trim() || DEFAULT_RELAY
}
