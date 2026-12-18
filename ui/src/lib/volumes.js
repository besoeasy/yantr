// Helpers for the node Volumes tab: optional browse credentials, links and
// labels. Kept pure so they are testable under node --test.
import { appUrl } from './stackPorts.js'

const USERNAME_RE = /^[A-Za-z0-9_.-]{1,64}$/
const PASSWORD_BAD = /[\s:@,|]/

// Both blank means open access; otherwise both are required and restricted to
// characters that dufs's --auth rule syntax can carry safely.
export function validateBrowserAuth(username, password) {
  const user = String(username ?? '').trim()
  const pass = String(password ?? '')
  if (!user && !pass) return { ok: true, error: '' }
  if (!user || !pass) {
    return { ok: false, error: 'Provide both a username and password, or leave both blank.' }
  }
  if (!USERNAME_RE.test(user)) {
    return {
      ok: false,
      error: "Username may only contain letters, digits, '_', '.', '-' (max 64).",
    }
  }
  if (pass.length > 128) {
    return { ok: false, error: 'Password is too long (max 128 characters).' }
  }
  if (PASSWORD_BAD.test(pass)) {
    return { ok: false, error: 'Password may not contain spaces or any of : @ , |' }
  }
  return { ok: true, error: '' }
}

export function browserUrl(host, port) {
  let normalized = String(host ?? '').trim()
  if (normalized.includes(':') && !normalized.startsWith('[')) normalized = `[${normalized}]`
  return appUrl(normalized, port, 'http')
}

export function browserAuthLabel(browser) {
  if (!browser) return ''
  return browser.auth ? `Sign-in · ${browser.username || 'user'}` : 'No sign-in'
}

export function volumeInUseLabel(volume) {
  const names = Array.isArray(volume?.used_by) ? volume.used_by.filter(Boolean) : []
  if (names.length) return names.join(', ')
  return volume?.in_use ? 'In use' : 'Unused'
}
