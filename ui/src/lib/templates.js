// Templates live under public/templates as runtime assets: index.json holds
// catalog metadata loaded on boot, while individual compose YAML files are
// fetched lazily when opened or copied so startup stays at 1 HTTP request.
import { ref } from 'vue'

export const templates = ref([])
export const templatesError = ref('')

let pending = null
const contentCache = new Map()
const contentPending = new Map()

async function fetchText(url) {
  const res = await fetch(url)
  if (!res.ok) throw new Error(`${url}: HTTP ${res.status}`)
  return res.text()
}

function templateURL(path) {
  const base = (import.meta.env.BASE_URL || '/').replace(/\/?$/, '/')
  return `${base}templates/${path}`
}

export function loadTemplates(force = false) {
  if (pending && !force) return pending
  pending = (async () => {
    try {
      const index = JSON.parse(await fetchText(templateURL('index.json')))
      templates.value = index.map((entry) => ({
        ...entry,
        file: entry.file || `${entry.slug}.yml`,
      }))
      templatesError.value = ''
    } catch (err) {
      templates.value = []
      templatesError.value = err?.message || String(err)
    }
    return templates.value
  })()
  return pending
}

export function templateBySlug(slug) {
  return templates.value.find((entry) => entry.slug === slug) || null
}

export async function loadTemplateContent(slugOrEntry) {
  const entry = typeof slugOrEntry === 'string' ? templateBySlug(slugOrEntry) : slugOrEntry
  const slug = entry?.slug || (typeof slugOrEntry === 'string' ? slugOrEntry : '')
  if (!slug) throw new Error('Missing template slug')
  if (contentCache.has(slug)) return contentCache.get(slug)
  if (contentPending.has(slug)) return contentPending.get(slug)
  const file = entry?.file || `${slug}.yml`
  const req = fetchText(templateURL(file))
    .then((text) => {
      contentCache.set(slug, text)
      return text
    })
    .finally(() => {
      contentPending.delete(slug)
    })
  contentPending.set(slug, req)
  return req
}
