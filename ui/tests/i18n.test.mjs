import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import {
  DEFAULT_LOCALE,
  LOCALE_STORAGE_KEY,
  SUPPORTED_LOCALES,
  applyDocumentLocale,
  isRTL,
  localeMeta,
  normalizeLocale,
  resolveLocale,
} from '../src/i18n/locales.js'

function flatten(object, prefix = '', out = {}) {
  for (const [key, value] of Object.entries(object || {})) {
    const path = prefix ? `${prefix}.${key}` : key
    if (value && typeof value === 'object' && !Array.isArray(value)) flatten(value, path, out)
    else out[path] = value
  }
  return out
}

test('ships the nine required locales with the right direction', () => {
  assert.deepEqual(
    SUPPORTED_LOCALES.map((locale) => locale.code),
    ['en', 'zh', 'zh-TW', 'es', 'de', 'fr', 'ja', 'ru', 'ar'],
  )
  assert.equal(LOCALE_STORAGE_KEY, 'yantr-locale')
  assert.equal(DEFAULT_LOCALE, 'en')
  assert.equal(isRTL('ar'), true)
  assert.equal(isRTL('en'), false)
  assert.equal(isRTL('ja'), false)
  for (const locale of SUPPORTED_LOCALES) {
    assert.ok(locale.native.length > 0, `${locale.code} needs a native name`)
    assert.ok(locale.english.length > 0, `${locale.code} needs an English name`)
    assert.ok(locale.flag.length > 0, `${locale.code} needs a flag`)
  }
})

test('normalizes browser tags and resolves language preference order', () => {
  assert.equal(normalizeLocale('zh-CN'), 'zh')
  assert.equal(normalizeLocale('zh-TW'), 'zh-TW')
  assert.equal(normalizeLocale('zh-Hant'), 'zh-TW')
  assert.equal(normalizeLocale('zh-HK'), 'zh-TW')
  assert.equal(normalizeLocale('pt-BR'), '')
  assert.equal(normalizeLocale('AR_EG'), 'ar')
  assert.equal(normalizeLocale(''), '')

  // Stored choice wins over browser preferences.
  assert.equal(resolveLocale({ stored: 'de', languages: ['ja-JP', 'es'] }), 'de')
  // Otherwise the first supported browser language wins.
  assert.equal(resolveLocale({ languages: ['pt-BR', 'zh-CN', 'en'] }), 'zh')
  assert.equal(resolveLocale({ languages: ['fr-CA'], language: 'fr-CA' }), 'fr')
  assert.equal(resolveLocale({ languages: ['ar-EG'] }), 'ar')
  // Unsupported or missing preferences fall back to English.
  assert.equal(resolveLocale({ languages: ['pt-BR', 'sv'] }), 'en')
  assert.equal(resolveLocale({}), 'en')
  assert.equal(resolveLocale({ stored: 'xx', language: 'ru-RU' }), 'ru')
})

test('locale metadata and document direction follow the selected locale', () => {
  assert.equal(localeMeta('ar-EG').code, 'ar')
  assert.equal(localeMeta('xx').code, 'en')
  assert.equal(isRTL('ar-EG'), true)
  const previous = globalThis.document
  const root = { lang: '', dir: '', dataset: {} }
  globalThis.document = { documentElement: root }
  try {
    applyDocumentLocale('ar')
    assert.equal(root.lang, 'ar')
    assert.equal(root.dir, 'rtl')
    assert.equal(root.dataset.locale, 'ar')
    applyDocumentLocale('ja-JP')
    assert.equal(root.lang, 'ja')
    assert.equal(root.dir, 'ltr')
    assert.equal(root.dataset.locale, 'ja')
  } finally {
    if (previous === undefined) delete globalThis.document
    else globalThis.document = previous
  }
})

test('all locale JSON files have the same key set as English', () => {
  const dir = new URL('../src/i18n/locales/', import.meta.url).pathname
  const files = readdirSync(dir).filter((file) => file.endsWith('.json')).sort()
  assert.deepEqual(
    files,
    ['ar.json', 'de.json', 'en.json', 'es.json', 'fr.json', 'ja.json', 'ru.json', 'zh-TW.json', 'zh.json'],
  )
  const trees = Object.fromEntries(
    files.map((file) => [file.replace('.json', ''), flatten(JSON.parse(readFileSync(join(dir, file), 'utf8')))]),
  )
  const enKeys = Object.keys(trees.en).sort()
  assert.ok(enKeys.length > 100, `expected a substantial catalog, got ${enKeys.length} keys`)
  for (const [code, tree] of Object.entries(trees)) {
    if (code === 'en') continue
    assert.deepEqual(Object.keys(tree).sort(), enKeys, `${code} key set differs from en`)
    for (const key of enKeys) {
      assert.equal(typeof tree[key], 'string', `${code}.${key} should be a string`)
      assert.ok(tree[key].length > 0, `${code}.${key} is empty`)
      // Placeholder names must survive translation.
      const placeholders = (value) => [...String(value).matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort()
      assert.deepEqual(
        placeholders(tree[key]),
        placeholders(trees.en[key]),
        `${code}.${key} placeholders differ from en`,
      )
      // Plural messages separate singular and plural forms with " | "; the
      // number of segments must stay the same so plural selection works.
      assert.equal(
        tree[key].split(' | ').length,
        trees.en[key].split(' | ').length,
        `${code}.${key} plural segment count differs from en`,
      )
    }
    assert.notEqual(tree['language.description'], trees.en['language.description'], `${code} has untranslated copy`)
  }
})

test('source t() calls only reference keys that exist in the English catalog', () => {
  const srcDir = new URL('../src/', import.meta.url).pathname
  const files = []
  const walk = (dir) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const path = join(dir, entry.name)
      if (entry.isDirectory()) walk(path)
      else if (/\.(vue|js)$/.test(entry.name)) files.push(path)
    }
  }
  walk(srcDir)
  const en = flatten(JSON.parse(readFileSync(join(srcDir, 'i18n/locales/en.json'), 'utf8')))
  const keys = Object.keys(en)
  // Matches t('key'), $t("key") and template-literal t(`key.${part}`).
  const call = /(?<![\w.$])(?:\$t|t)\s*\(\s*(['"`])((?:\\.|(?!\1)[\s\S])*?)\1/g
  const missing = []
  const dynamicPrefixes = new Set()
  for (const file of files) {
    const source = readFileSync(file, 'utf8')
    for (const match of source.matchAll(call)) {
      const [, quote, key] = match
      if (quote === '`' && key.includes('${')) {
        const prefix = key.slice(0, key.indexOf('${'))
        dynamicPrefixes.add(prefix)
        if (!prefix || !keys.some((candidate) => candidate.startsWith(prefix))) {
          missing.push(`${file}: dynamic prefix ${JSON.stringify(prefix)}`)
        }
        continue
      }
      if (!Object.hasOwn(en, key)) missing.push(`${file}: ${key}`)
    }
  }
  assert.ok(dynamicPrefixes.size > 0, 'expected dynamic t() call sites to be checked')
  assert.deepEqual(missing, [], `missing translation keys:\n${missing.join('\n')}`)
})
