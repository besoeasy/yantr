// Helpers for the node Storage tab (images and volumes): use partitioning,
// summaries and labels. Kept pure so they are testable under node --test.
import { formatBytes } from './machineMetrics.js'

export function isResourceUsed(item) {
  return !!item?.in_use
}

export function resourceCounts(items) {
  const list = Array.isArray(items) ? items : []
  let used = 0
  for (const item of list) {
    if (isResourceUsed(item)) used++
  }
  return { all: list.length, used, unused: list.length - used }
}

export function filterByUse(items, filter) {
  const list = Array.isArray(items) ? items : []
  if (filter === 'used') return list.filter(isResourceUsed)
  if (filter === 'unused') return list.filter((item) => !isResourceUsed(item))
  return list
}

export function filterResources(items, filter, query = '', options = {}) {
  let list = filterByUse(items, filter)
  if (options?.danglingOnly) list = list.filter(isDanglingImage)
  const q = String(query ?? '').trim().toLowerCase()
  if (!q) return list
  return list.filter((item) => {
    const fields = [
      ...(Array.isArray(item?.tags) ? item.tags : []),
      item?.name,
      item?.id,
      item?.short_id,
      ...(Array.isArray(item?.used_by) ? item.used_by : []),
    ]
    return fields.some((value) => String(value || '').toLowerCase().includes(q))
  })
}

export function isResourceRemovable(item, kind = 'images') {
  if (kind === 'volumes') return !item?.in_use && !item?.is_browsing
  return !item?.in_use
}

export function resourceKey(item, kind = 'images') {
  return String((kind === 'images' ? item?.id : item?.name) ?? '')
}

function createdMs(item, kind) {
  if (kind === 'images') {
    const n = Number(item?.created) || 0
    return n < 1e12 ? n * 1000 : n
  }
  const t = Date.parse(item?.created_at || '')
  return Number.isNaN(t) ? 0 : t
}

export function resourceSortValue(item, kind, key) {
  switch (key) {
    case 'name':
      return kind === 'images' ? imagePrimaryName(item) : String(item?.name || '')
    case 'size':
      return Number(item?.size_bytes) || 0
    case 'state':
      return isResourceUsed(item) ? 1 : 0
    case 'created':
      return createdMs(item, kind)
    default:
      return 0
  }
}

export function sortResources(items, kind, key, direction = 'asc') {
  const list = Array.isArray(items) ? items.slice() : []
  if (!key) return list
  const sign = direction === 'desc' ? -1 : 1
  return list.sort((a, b) => {
    const av = resourceSortValue(a, kind, key)
    const bv = resourceSortValue(b, kind, key)
    let cmp
    if (typeof av === 'string' || typeof bv === 'string') {
      cmp = String(av).localeCompare(String(bv), undefined, {
        numeric: true,
        sensitivity: 'base',
      })
    } else {
      cmp = av - bv
    }
    if (cmp === 0) {
      return resourceKey(a, kind).localeCompare(resourceKey(b, kind), undefined, {
        numeric: true,
      })
    }
    return cmp * sign
  })
}

export function summarizeResources(items) {
  const list = Array.isArray(items) ? items : []
  let totalBytes = 0
  let unusedBytes = 0
  let unusedCount = 0
  for (const item of list) {
    const size = Number(item?.size_bytes) || 0
    totalBytes += size
    if (!isResourceUsed(item)) {
      unusedCount++
      unusedBytes += size
    }
  }
  return {
    count: list.length,
    usedCount: list.length - unusedCount,
    unusedCount,
    totalBytes,
    unusedBytes,
  }
}

export function imagePrimaryName(image) {
  const tags = Array.isArray(image?.tags) ? image.tags.filter(Boolean) : []
  if (tags.length) return tags[0]
  return image?.short_id || image?.id || 'untagged'
}

export function extraImageTags(image) {
  const tags = Array.isArray(image?.tags) ? image.tags.filter(Boolean) : []
  return tags.slice(1).join(', ')
}

export function imageTagsLabel(image) {
  const tags = Array.isArray(image?.tags) ? image.tags.filter(Boolean) : []
  return tags.length ? tags.join(', ') : imagePrimaryName(image)
}

export function isDanglingImage(image) {
  if (typeof image?.dangling === 'boolean') return image.dangling
  const tags = Array.isArray(image?.tags) ? image.tags.filter(Boolean) : []
  return tags.length === 0
}

export function imageSubtitle(image) {
  const extra = extraImageTags(image)
  if (extra) return `also tagged ${extra}`
  const id = String(image?.short_id || image?.id || '').replace(/^sha256:/, '')
  if (!id) return ''
  return isDanglingImage(image) ? `dangling · sha256:${id}` : `sha256:${id}`
}

export function imageInUseLabel(image) {
  const names = Array.isArray(image?.used_by) ? image.used_by.filter(Boolean) : []
  if (names.length) return names.join(', ')
  return image?.in_use ? 'In use' : 'Unused'
}

export function purgeNotice(result, noun) {
  const removed = Number(result?.count ?? result?.removed?.length ?? 0)
  const freed = Number(result?.freed_bytes) || 0
  const failures = Array.isArray(result?.errors) ? result.errors : []
  const plural = removed === 1 ? noun : `${noun}s`
  let text = removed
    ? `Removed ${removed} unused ${plural}${freed > 0 ? ` (${formatBytes(freed)} freed)` : ''}`
    : `No unused ${noun}s removed`
  if (failures.length) {
    const first = failures[0]
    const detail = first?.name
      ? `${first.name}: ${first?.error || 'failed'}`
      : first?.error || 'failed'
    text += ` · ${failures.length} failed (${detail})`
  }
  return text
}
