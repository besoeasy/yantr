import { watch } from 'vue'
import { createI18n } from 'vue-i18n'
import en from './locales/en.json'
import {
  LOCALE_STORAGE_KEY,
  applyDocumentLocale,
  localeMeta,
  normalizeLocale,
  resolveLocale,
} from './locales.js'
import { kvGet, kvSet } from '../lib/idb.js'
import { setI18nBridge } from './translate.js'

// Only English ships in the main bundle; the other catalogs load on demand so
// the panel stays small for everyone who never switches language.
const LOADERS = {
  zh: () => import('./locales/zh.json'),
  'zh-TW': () => import('./locales/zh-TW.json'),
  es: () => import('./locales/es.json'),
  de: () => import('./locales/de.json'),
  fr: () => import('./locales/fr.json'),
  ja: () => import('./locales/ja.json'),
  ru: () => import('./locales/ru.json'),
  ar: () => import('./locales/ar.json'),
}

const loaded = new Set(['en'])

const i18n = createI18n({
  legacy: false,
  globalInjection: true,
  locale: 'en',
  fallbackLocale: 'en',
  messages: { en },
})

applyDocumentLocale('en')
watch(i18n.global.locale, (next) => applyDocumentLocale(next))

setI18nBridge({
  t: (key, params, plural) => i18n.global.t(key, params, plural),
  locale: () => i18n.global.locale.value,
})

export async function loadLocaleMessages(code) {
  const next = normalizeLocale(code)
  if (!next || loaded.has(next)) return next || 'en'
  const loader = LOADERS[next]
  if (!loader) return 'en'
  try {
    const mod = await loader()
    i18n.global.setLocaleMessage(next, mod.default || mod)
    loaded.add(next)
  } catch {
    return 'en'
  }
  return next
}

export async function initI18n() {
  const stored = await kvGet(LOCALE_STORAGE_KEY)
  const nav = typeof navigator !== 'undefined' ? navigator : {}
  const target = resolveLocale({
    stored: stored || '',
    languages: Array.isArray(nav.languages) ? nav.languages : [],
    language: nav.language || '',
  })
  if (target !== 'en') await loadLocaleMessages(target)
  i18n.global.locale.value = target
  applyDocumentLocale(target)
  return target
}

let switchToken = 0

export async function setLocale(code) {
  const next = normalizeLocale(code)
  if (!next) return
  const token = ++switchToken
  if (next !== 'en') await loadLocaleMessages(next)
  if (token !== switchToken) return
  i18n.global.locale.value = next
  try {
    await kvSet(LOCALE_STORAGE_KEY, next)
  } catch {
    // Storage may be unavailable: the choice still applies for this page.
  }
}

export function useLocaleMeta() {
  return localeMeta(i18n.global.locale.value)
}

export default i18n
