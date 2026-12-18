// Helpers for the node Volumes tab: optional browse credentials, links and
// labels. Kept pure so they are testable under node --test.
import { activeLocale } from '../i18n/translate.js'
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

const VOLUME_NAME_RE = /^[A-Za-z0-9][A-Za-z0-9_.-]{0,254}$/

export function validateVolumeBackup({ volume, path } = {}) {
  const name = String(volume ?? '').trim()
  const file = String(path ?? '').trim()
  if (!name) return { ok: false, error: 'Volume name is required.' }
  if (!VOLUME_NAME_RE.test(name)) {
    return {
      ok: false,
      error: "Volume name must start with a letter or digit and use only letters, digits, '_', '.', '-'.",
    }
  }
  if (!file) return { ok: false, error: 'Backup file path is required.' }
  return { ok: true, error: '' }
}

export function validateBackupSchedule({ interval_hours, retention } = {}) {
  const hours = Number(interval_hours)
  const keep = Number(retention)
  if (!Number.isInteger(hours) || hours < 1 || hours > 24 * 30) {
    return { ok: false, error: 'Interval must be a whole number of hours between 1 and 720.' }
  }
  if (!Number.isInteger(keep) || keep < 1 || keep > 100) {
    return { ok: false, error: 'Retention must be a whole number between 1 and 100 backups.' }
  }
  return { ok: true, error: '' }
}

export function backupScheduleSummary(schedule) {
  if (!schedule || !schedule.enabled) return ''
  const hours = Number(schedule.interval_hours) || 0
  const keep = Number(schedule.retention) || 0
  return `Every ${hours}h · keep ${keep}`
}

// Summarises what a retention setting would keep/prune for a volume's
// existing local backup archives.
export function backupRetentionPreview(backups, retention) {
  const existing = Array.isArray(backups) ? backups.length : 0
  const keepLimit = Math.max(1, Math.floor(Number(retention) || 1))
  const keep = Math.min(existing, keepLimit)
  return { existing, keep, prune: existing - keep }
}

export function formatScheduleTime(ts) {
  const n = Number(ts)
  if (!n) return ''
  const date = new Date(n < 1e12 ? n * 1000 : n)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleString(activeLocale())
}
