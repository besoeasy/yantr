<script setup>
import { useI18n } from 'vue-i18n'
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  CalendarClock,
  Download,
  ExternalLink,
  FolderOpen,
  LoaderCircle,
  Trash2,
} from '@lucide/vue'
import { formatBytes } from '../lib/machineMetrics.js'
import { isResourceRemovable } from '../lib/storage.js'
import { browserUrl } from '../lib/volumes.js'
import { scheduleSummaryText } from '../lib/volumeErrors.js'

const { t, locale } = useI18n()

const props = defineProps({
  volumes: { type: Array, default: () => [] },
  filtered: { type: Array, default: () => [] },
  sorted: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  error: { type: String, default: '' },
  host: { type: String, default: '' },
  sessionByVolume: { type: Object, default: () => ({}) },
  scheduleByVolume: { type: Object, default: () => ({}) },
  busy: { type: String, default: '' },
  starting: { type: Boolean, default: false },
  savingSchedule: { type: Boolean, default: false },
  backingUp: { type: String, default: '' },
  sortKey: { type: String, default: '' },
  sortDir: { type: String, default: 'asc' },
  selectableCount: { type: Number, default: 0 },
  allSelected: { type: Boolean, default: false },
  someSelected: { type: Boolean, default: false },
  selectedKeys: { type: Object, required: true },
})

const emit = defineEmits([
  'toggle-sort',
  'toggle-select',
  'toggle-select-all',
  'browse',
  'stop-browse',
  'schedule',
  'export',
  'remove',
])

function volumeStateText(v) {
  const names = Array.isArray(v?.used_by) ? v.used_by.filter(Boolean) : []
  if (names.length) return names.join(', ')
  return v?.in_use ? t('volumes.stateInUse') : t('volumes.stateUnused')
}

function formatCreated(raw) {
  if (!raw) return '—'
  const date = new Date(raw)
  return Number.isNaN(date.getTime()) ? raw : date.toLocaleDateString(locale.value)
}

function sessionFor(name) {
  return props.sessionByVolume[name] || null
}

function scheduleFor(name) {
  return props.scheduleByVolume[name] || null
}

function isSelected(v) {
  return props.selectedKeys.has(v.name)
}
</script>

<template>
  <p v-if="error" class="banner error-banner storage-banner">{{ error }}</p>
  <div v-else-if="loading && !volumes.length" class="empty-inline storage-empty">
    {{ t('volumes.loadingVolumes') }}
  </div>
  <div v-else-if="!volumes.length" class="empty-inline storage-empty">
    {{ t('volumes.noVolumes') }}
  </div>
  <div v-else-if="!filtered.length" class="empty-inline storage-empty">
    {{ t('volumes.noVolumesMatch') }}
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
              :aria-label="t('volumes.selectAllVolumes')"
              @change="emit('toggle-select-all')"
            />
          </th>
          <th v-for="col in [
            { key: 'name', label: t('volumes.colVolume'), num: false },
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
        <tr v-for="v in sorted" :key="v.name" :class="{ 'is-selected': isSelected(v) }">
          <td class="storage-check-col">
            <input
              v-if="isResourceRemovable(v, 'volumes')"
              type="checkbox"
              class="storage-check"
              :checked="isSelected(v)"
              :aria-label="t('volumes.selectVolumeAria', { name: v.name })"
              @change="emit('toggle-select', v)"
            />
            <span v-else class="storage-check-spacer" aria-hidden="true"></span>
          </td>
          <td class="storage-res-cell" :title="v.name">
            <div class="storage-res-name">{{ v.name }}</div>
            <div v-if="v.driver || scheduleFor(v.name)" class="storage-res-sub">
              <template v-if="v.driver">{{ t('volumes.driverLabel', { driver: v.driver }) }}</template>
              <template v-if="v.driver && scheduleFor(v.name)"> · </template>
              <template v-if="scheduleFor(v.name)">
                {{ scheduleSummaryText(t, scheduleFor(v.name)) }}
              </template>
            </div>
          </td>
          <td class="mv-num">{{ v.size_known ? formatBytes(v.size_bytes) : '—' }}</td>
          <td>
            <span
              :class="['storage-state', v.in_use ? 'is-used' : 'is-unused']"
              :title="volumeStateText(v)"
            >
              <i />
              {{ volumeStateText(v) }}
            </span>
          </td>
          <td class="vol-created">{{ formatCreated(v.created_at) }}</td>
          <td class="mv-num">
            <div class="vol-row-actions">
              <template v-if="sessionFor(v.name)">
                <a
                  class="primary small"
                  :href="browserUrl(host, sessionFor(v.name).port)"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  <ExternalLink :size="11" />
                  {{ t('volumes.open') }}
                </a>
                <button
                  type="button"
                  class="ghost small danger"
                  :disabled="busy === 'volume.browse.stop'"
                  @click="emit('stop-browse', v.name)"
                >
                  <LoaderCircle
                    v-if="busy === 'volume.browse.stop'"
                    :size="11"
                    class="spin"
                  />
                  {{ t('volumes.stop') }}
                </button>
              </template>
              <button
                v-else
                type="button"
                class="ghost small"
                :disabled="starting"
                @click="emit('browse', v.name)"
              >
                <FolderOpen :size="11" />
                {{ t('volumes.browse') }}
              </button>
              <button
                type="button"
                class="ghost small"
                :disabled="savingSchedule"
                :title="
                  scheduleFor(v.name)
                    ? t('volumes.scheduledTitle', { summary: scheduleSummaryText(t, scheduleFor(v.name)) })
                    : t('volumes.scheduleTitle')
                "
                @click="emit('schedule', v)"
              >
                <CalendarClock :size="11" />
                {{ t('volumes.schedule') }}
              </button>
              <button
                type="button"
                class="ghost small"
                :disabled="!!busy || !!backingUp"
                :title="t('volumes.exportTitle')"
                @click="emit('export', v)"
              >
                <LoaderCircle v-if="backingUp === v.name" :size="11" class="spin" />
                <Download v-else :size="11" />
                {{ backingUp === v.name ? t('volumes.exporting') : t('volumes.backup') }}
              </button>
              <button
                v-if="!v.in_use && !v.is_browsing"
                type="button"
                class="ghost small danger"
                :disabled="!!busy"
                :title="t('volumes.removeVolumeTitle')"
                @click="emit('remove', v)"
              >
                <Trash2 :size="11" />
                {{ t('volumes.remove') }}
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
