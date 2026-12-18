import { formatBytes } from './machineMetrics.js'

const LIB_ERROR_KEYS = {
  'Provide both a username and password, or leave both blank.': 'volumes.authBothRequired',
  "Username may only contain letters, digits, '_', '.', '-' (max 64).":
    'volumes.authUsernameInvalid',
  'Password is too long (max 128 characters).': 'volumes.authPasswordLong',
  'Password may not contain spaces or any of : @ , |': 'volumes.authPasswordChars',
}

export function libErrorText(t, message) {
  if (!message) return ''
  const key = LIB_ERROR_KEYS[message]
  return key ? t(key) : message
}

export function purgeNoticeText(t, result, kind) {
  const removed = Number(result?.count ?? result?.removed?.length ?? 0)
  const freed = Number(result?.freed_bytes) || 0
  const plural = kind === 'image' ? 'Images' : 'Volumes'
  let text = removed
    ? freed > 0
      ? t(
          `volumes.purgeRemovedFreed${plural}`,
          { count: removed, freed: formatBytes(freed) },
          removed,
        )
      : t(`volumes.purgeRemoved${plural}`, { count: removed }, removed)
    : t(kind === 'image' ? 'volumes.purgeNothingImages' : 'volumes.purgeNothingVolumes')
  const failures = Array.isArray(result?.errors) ? result.errors : []
  if (failures.length) {
    const first = failures[0]
    const detail = first?.name
      ? `${first.name}: ${first?.error || t('volumes.failed')}`
      : first?.error || t('volumes.failed')
    text += ` · ${t('volumes.purgeFailedSuffix', { count: failures.length, detail })}`
  }
  return text
}
