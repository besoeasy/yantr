// Bridge between the Vue i18n instance and plain JS helpers (time, expiry,
// access). Node tests import those helpers without the app or JSON catalogs,
// so the bridge stays optional and every helper keeps its English fallback.

let translateFn = null
let localeFn = null

export function setI18nBridge(handlers = {}) {
  const next = handlers || {}
  translateFn = typeof next.t === 'function' ? next.t : null
  localeFn = typeof next.locale === 'function' ? next.locale : null
}

export function hasI18nBridge() {
  return !!translateFn
}

export function translate(key, params = {}, plural = 1) {
  if (!translateFn) return ''
  try {
    const value = translateFn(key, params, plural)
    return typeof value === 'string' ? value : ''
  } catch {
    return ''
  }
}

export function activeLocale() {
  if (!localeFn) return 'en'
  try {
    return localeFn() || 'en'
  } catch {
    return 'en'
  }
}
