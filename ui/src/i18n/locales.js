// Supported interface locales, browser-language matching and direction
// helpers. Kept free of JSON imports so node tests can import it directly.

export const LOCALE_STORAGE_KEY = 'yantr-locale'
export const DEFAULT_LOCALE = 'en'

export const SUPPORTED_LOCALES = [
  { code: 'en', native: 'English', english: 'English', flag: '🇺🇸', dir: 'ltr' },
  { code: 'zh', native: '中文', english: 'Chinese', flag: '🇨🇳', dir: 'ltr' },
  { code: 'es', native: 'Español', english: 'Spanish', flag: '🇪🇸', dir: 'ltr' },
  { code: 'de', native: 'Deutsch', english: 'German', flag: '🇩🇪', dir: 'ltr' },
  { code: 'fr', native: 'Français', english: 'French', flag: '🇫🇷', dir: 'ltr' },
  { code: 'ja', native: '日本語', english: 'Japanese', flag: '🇯🇵', dir: 'ltr' },
  { code: 'ru', native: 'Русский', english: 'Russian', flag: '🇷🇺', dir: 'ltr' },
  { code: 'ar', native: 'العربية', english: 'Arabic', flag: '🇸🇦', dir: 'rtl' },
]

const LOCALE_CODES = new Set(SUPPORTED_LOCALES.map((locale) => locale.code))

// Maps a BCP 47 tag like "zh-CN", "pt-BR" or "ar" to a supported locale code,
// returning '' when the language is not one of the eight we ship.
export function normalizeLocale(tag) {
  if (!tag) return ''
  const base = String(tag).trim().toLowerCase().split(/[-_]/)[0]
  return LOCALE_CODES.has(base) ? base : ''
}

// Stored user choice wins; otherwise walk the browser's preference list in
// order, then the single browser language, then English.
export function resolveLocale({ stored = '', languages = [], language = '' } = {}) {
  const saved = normalizeLocale(stored)
  if (saved) return saved
  const list = Array.isArray(languages) ? [...languages] : [languages]
  if (language) list.push(language)
  for (const candidate of list) {
    const matched = normalizeLocale(candidate)
    if (matched) return matched
  }
  return DEFAULT_LOCALE
}

export function initialLocale() {
  let stored = ''
  try {
    stored = localStorage.getItem(LOCALE_STORAGE_KEY) || ''
  } catch {
    stored = ''
  }
  const nav = typeof navigator !== 'undefined' ? navigator : {}
  return resolveLocale({
    stored,
    languages: Array.isArray(nav.languages) ? nav.languages : [],
    language: nav.language || '',
  })
}

export function localeMeta(code) {
  return SUPPORTED_LOCALES.find((locale) => locale.code === normalizeLocale(code)) || SUPPORTED_LOCALES[0]
}

export function isRTL(code) {
  return localeMeta(code).dir === 'rtl'
}

export function applyDocumentLocale(code) {
  if (typeof document === 'undefined') return
  const meta = localeMeta(code)
  const root = document.documentElement
  root.lang = meta.code
  root.dir = meta.dir
  root.dataset.locale = meta.code
}
