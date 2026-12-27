// Templates live under public/templates as runtime assets: index.json lists
// the template slugs (<slug>.yml), and each YAML file's x-yantr block is the
// single source of truth for catalog metadata. Raw YAML is cached on load so
// opening a template on the deploy screen requires no extra fetch.
import { ref } from 'vue'
import { parse } from 'yaml'

export const templates = ref([])
export const templatesError = ref('')

const FETCH_CONCURRENCY = 12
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

function entryFromYaml(slug, content) {
  const file = `${slug}.yml`
  const doc = parse(content) || {}
  const meta = doc['x-yantr'] || {}
  return {
    slug,
    file,
    name: meta.name || slug,
    tags: Array.isArray(meta.tags) ? meta.tags.filter((tag) => typeof tag === 'string' && tag.trim()) : [],
    short_description: meta.short_description || '',
    description: meta.description || '',
    usecases: Array.isArray(meta.usecases) ? meta.usecases.filter(Boolean) : [],
    website: meta.website || '',
    notes: Array.isArray(meta.notes) ? meta.notes.filter(Boolean) : [],
    envGenerators: meta.env_generators && typeof meta.env_generators === 'object' ? meta.env_generators : {},
    ports: Array.isArray(meta.ports)
      ? meta.ports.map((p) => `${String(p.protocol || 'HTTP').toUpperCase()} :${p.port}`)
      : [],
    services:
      doc.services && typeof doc.services === 'object'
        ? Object.entries(doc.services).map(([name, svc]) => ({
            name,
            image: String(svc?.image || ''),
          }))
        : [],
    content,
  }
}

async function mapLimit(items, limit, fn) {
  const results = new Array(items.length)
  let next = 0
  const workers = Array.from({ length: Math.min(limit, items.length) }, async () => {
    while (next < items.length) {
      const idx = next++
      results[idx] = await fn(items[idx])
    }
  })
  await Promise.all(workers)
  return results
}

export function loadTemplates(force = false) {
  if (pending && !force) return pending
  pending = (async () => {
    try {
      const slugs = JSON.parse(await fetchText(templateURL('index.json')))
      if (!Array.isArray(slugs)) throw new Error('templates/index.json must be an array of template slugs')
      const loaded = await mapLimit(slugs, FETCH_CONCURRENCY, async (slug) => {
        const file = `${slug}.yml`
        try {
          const content = !force && contentCache.has(file)
            ? contentCache.get(file)
            : await fetchText(templateURL(file))
          contentCache.set(file, content)
          return entryFromYaml(slug, content)
        } catch {
          return null
        }
      })
      templates.value = loaded.filter(Boolean)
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
  const file = entry?.file || `${slug}.yml`
  if (contentCache.has(file)) return contentCache.get(file)
  if (contentPending.has(file)) return contentPending.get(file)
  const req = fetchText(templateURL(file))
    .then((text) => {
      contentCache.set(file, text)
      return text
    })
    .finally(() => {
      contentPending.delete(file)
    })
  contentPending.set(file, req)
  return req
}
