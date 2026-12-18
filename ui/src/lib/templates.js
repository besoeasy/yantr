// Templates live under public/templates as runtime assets: index.json holds
// the catalog metadata and each app's compose YAML sits next to it. main.js
// loads them before the first render, so the rest of the UI can keep reading
// the catalog synchronously.
import { ref } from 'vue'

export const templates = ref([])
export const templatesError = ref('')

let pending = null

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
      const entries = await Promise.all(
        index.map(async (entry) => {
          const file = entry.file || `${entry.slug}.yml`
          return { ...entry, file, content: await fetchText(templateURL(file)) }
        }),
      )
      templates.value = entries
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
  return templates.value.find((t) => t.slug === slug) || null
}
