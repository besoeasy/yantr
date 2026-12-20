<script setup>
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { ArrowDown, ArrowUp, ArrowUpDown, Trash2 } from '@lucide/vue'
import { formatBytes } from '../lib/machineMetrics.js'
import { containerPath } from '../lib/stacks.js'
import {
  imagePrimaryName,
  imageTagsLabel,
  isDanglingImage,
  isResourceRemovable,
} from '../lib/storage.js'

const { t, locale } = useI18n()

const props = defineProps({
  images: { type: Array, default: () => [] },
  filtered: { type: Array, default: () => [] },
  sorted: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  busy: { type: String, default: '' },
  machineId: { type: String, default: '' },
  containerIds: { type: Object, default: () => ({}) },
  sortKey: { type: String, default: '' },
  sortDir: { type: String, default: 'asc' },
  selectableCount: { type: Number, default: 0 },
  allSelected: { type: Boolean, default: false },
  someSelected: { type: Boolean, default: false },
  selectedKeys: { type: Object, required: true },
})

const emit = defineEmits(['toggle-sort', 'toggle-select', 'toggle-select-all', 'remove'])

function imageStateText(img) {
  const names = Array.isArray(img?.used_by) ? img.used_by.filter(Boolean) : []
  if (names.length) return names.join(', ')
  return img?.in_use ? t('volumes.stateInUse') : t('volumes.stateUnused')
}

function usedByEntries(img) {
  const names = Array.isArray(img?.used_by) ? img.used_by.filter(Boolean) : []
  return names.map((name) => {
    const id = props.machineId ? props.containerIds[name] || props.containerIds[name.replace(/^\//, '')] || '' : ''
    return { name, to: id ? containerPath(props.machineId, id) : '' }
  })
}

function imageSubtitleText(img) {
  const tags = Array.isArray(img?.tags) ? img.tags.filter(Boolean) : []
  const extra = tags.slice(1).join(', ')
  if (extra) return t('volumes.imageAlsoTagged', { tags: extra })
  const id = String(img?.short_id || img?.id || '').replace(/^sha256:/, '')
  if (!id) return ''
  return isDanglingImage(img)
    ? t('volumes.imageDanglingSubtitle', { id })
    : `sha256:${id}`
}

function formatImageCreated(ts) {
  if (!ts) return '—'
  const ms = Number(ts) < 1e12 ? Number(ts) * 1000 : Number(ts)
  const date = new Date(ms)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleDateString(locale.value)
}

function isSelected(img) {
  return props.selectedKeys.has(img.id)
}
</script>

<template>
  <p v-if="error" class="banner error-banner storage-banner">{{ error }}</p>
  <div v-else-if="loading && !images.length" class="empty-inline storage-empty">
    {{ t('volumes.loadingImages') }}
  </div>
  <div v-else-if="!images.length" class="empty-inline storage-empty">
    {{ t('volumes.noImages') }}
  </div>
  <div v-else-if="!filtered.length" class="empty-inline storage-empty">
    {{ t('volumes.noImagesMatch') }}
  </div>
  <div v-else class="mv-table-wrap storage-table-wrap">
    <table class="mv-table storage-table">
      <thead>
        <tr>
          <th class="storage-check-col">
            <input
              type="checkbox"
              class="storage-check"
              :checked="allSelected"
              :indeterminate.prop="someSelected"
              :disabled="!selectableCount"
              :aria-label="t('volumes.selectAllImages')"
              @change="emit('toggle-select-all')"
            />
          </th>
          <th v-for="col in [
            { key: 'name', label: t('volumes.colImage'), num: false },
            { key: 'size', label: t('volumes.colSize'), num: true },
            { key: 'state', label: t('volumes.colState'), num: false },
            { key: 'created', label: t('volumes.colCreated'), num: false },
          ]" :key="col.key" :class="{ 'mv-num': col.num }">
            <button
              type="button"
              class="storage-sort"
              :class="{ active: sortKey === col.key }"
              @click="emit('toggle-sort', col.key)"
            >
              {{ col.label }}
              <ArrowUp v-if="sortKey === col.key && sortDir === 'asc'" :size="10" />
              <ArrowDown v-else-if="sortKey === col.key && sortDir === 'desc'" :size="10" />
              <ArrowUpDown v-else :size="10" class="storage-sort-idle" />
            </button>
          </th>
          <th class="mv-num">{{ t('volumes.colActions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="img in sorted" :key="img.id" :class="{ 'is-selected': isSelected(img) }">
          <td class="storage-check-col">
            <input
              v-if="isResourceRemovable(img, 'images')"
              type="checkbox"
              class="storage-check"
              :checked="isSelected(img)"
              :aria-label="t('volumes.selectImageAria', { name: imagePrimaryName(img) })"
              @change="emit('toggle-select', img)"
            />
            <span v-else class="storage-check-spacer" aria-hidden="true"></span>
          </td>
          <td class="storage-res-cell" :title="imageTagsLabel(img)">
            <div class="storage-res-name">
              {{ imagePrimaryName(img) }}
              <span v-if="isDanglingImage(img)" class="storage-dangling">{{ t('volumes.danglingBadge') }}</span>
            </div>
            <div v-if="imageSubtitleText(img)" class="storage-res-sub">
              {{ imageSubtitleText(img) }}
            </div>
          </td>
          <td class="mv-num">{{ formatBytes(img.size_bytes) }}</td>
          <td>
            <span
              :class="['storage-state', img.in_use ? 'is-used' : 'is-unused']"
              :title="imageStateText(img)"
            >
              <i />
              <template v-if="usedByEntries(img).length">
                <template v-for="(entry, i) in usedByEntries(img)" :key="entry.name">
                  <template v-if="i > 0">, </template>
                  <RouterLink v-if="entry.to" :to="entry.to" class="storage-container-link">{{ entry.name }}</RouterLink>
                  <template v-else>{{ entry.name }}</template>
                </template>
              </template>
              <template v-else>{{ imageStateText(img) }}</template>
            </span>
          </td>
          <td class="vol-created">{{ formatImageCreated(img.created) }}</td>
          <td class="mv-num">
            <div class="vol-row-actions">
              <button
                v-if="!img.in_use"
                type="button"
                class="ghost small danger"
                :disabled="!!busy"
                :title="t('volumes.removeImageTitle')"
                @click="emit('remove', img)"
              >
                <Trash2 :size="11" />
                {{ t('volumes.remove') }}
              </button>
              <span v-else class="storage-no-action">—</span>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
