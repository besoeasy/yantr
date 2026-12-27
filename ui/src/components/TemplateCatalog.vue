<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  Check,
  FileCode2,
  LayoutGrid,
  Play,
  Search,
  Shuffle,
  Table2,
  X,
} from '@lucide/vue'
import { templates, templatesError } from '../lib/templates.js'

const { t } = useI18n()

const props = defineProps({
  installedIds: { type: Object, default: () => new Set() },
  showCustom: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
})
const emit = defineEmits(['select', 'custom'])

function selectItem(item) {
  if (props.disabled) return
  emit('select', item)
}

function selectCustom() {
  if (props.disabled) return
  emit('custom')
}

const filter = ref('')
const activeTag = ref('')
const installedOnly = ref(false)
const viewMode = ref('table')
const sortKey = ref('name')
const sortDir = ref('asc')
const searchInput = ref(null)
const shuffleRank = ref(new Map())
const selectedSlug = ref('')

function shuffleTemplates(list) {
  const slugs = list.map((item) => item.slug)
  for (let i = slugs.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1))
    ;[slugs[i], slugs[j]] = [slugs[j], slugs[i]]
  }
  shuffleRank.value = new Map(slugs.map((slug, idx) => [slug, idx]))
}

function surpriseMe() {
  shuffleTemplates(templates.value)
  sortKey.value = ''
  sortDir.value = 'asc'
}

function previewItem(item) {
  if (item?.slug) selectedSlug.value = item.slug
}

const TAG_TILES = {
  Media: 't-media',
  Photos: 't-photos',
  Files: 't-files',
  Finance: 't-finance',
  AI: 't-ai',
  Monitoring: 't-mon',
  Development: 't-git',
  Git: 't-git',
  Network: 't-net',
  Tools: 't-tools',
  Notes: 't-notes',
  Productivity: 't-notes',
  Bitcoin: 't-mon',
  Converter: 't-tools',
  Database: 't-files',
}

function tileClass(item) {
  return TAG_TILES[templateTags(item)[0]] || 't-default'
}

function monogram(item) {
  return String(item?.name || '?').trim().charAt(0).toUpperCase() || '?'
}

function templateTags(item) {
  return Array.isArray(item.tags) ? item.tags : []
}

function templateBlurb(item) {
  return item.short_description || item.description || ''
}

function isInstalled(item) {
  const slug = String(item.slug || '').toLowerCase()
  const name = String(item.name || '').toLowerCase()
  if (!props.installedIds?.size) return false
  if (props.installedIds.has(slug) || props.installedIds.has(name)) return true
  for (const id of props.installedIds) {
    if (slug && id.startsWith(`${slug}-`)) return true
  }
  return false
}

const tagCounts = computed(() => {
  const counts = new Map()
  for (const item of templates.value) {
    for (const tag of templateTags(item)) {
      counts.set(tag, (counts.get(tag) || 0) + 1)
    }
  }
  return [...counts.entries()]
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
    .map(([name, count]) => ({ name, count }))
})

const installedCount = computed(() => templates.value.filter((item) => isInstalled(item)).length)

const filtered = computed(() => {
  const q = filter.value.trim().toLowerCase()
  const tag = activeTag.value
  return templates.value.filter((item) => {
    if (tag && !templateTags(item).includes(tag)) return false
    if (installedOnly.value && !isInstalled(item)) return false
    if (!q) return true
    const hay = [
      item.name,
      item.short_description,
      item.description,
      item.file,
      ...templateTags(item),
      ...(Array.isArray(item.usecases) ? item.usecases : []),
    ]
      .filter(Boolean)
      .join(' ')
      .toLowerCase()
    return hay.includes(q)
  })
})

const sorted = computed(() => {
  const list = filtered.value
  const key = sortKey.value
  if (!key) {
    const ranks = shuffleRank.value
    return [...list].sort(
      (a, b) => (ranks.get(a.slug) ?? Number.MAX_SAFE_INTEGER) - (ranks.get(b.slug) ?? Number.MAX_SAFE_INTEGER),
    )
  }
  const dir = sortDir.value === 'desc' ? -1 : 1
  return [...list].sort((a, b) => {
    const av = key === 'tag' ? templateTags(a)[0] || '' : a.name || ''
    const bv = key === 'tag' ? templateTags(b)[0] || '' : b.name || ''
    const cmp = av.localeCompare(bv, undefined, { sensitivity: 'base' })
    if (cmp !== 0) return cmp * dir
    return (a.name || '').localeCompare(b.name || '', undefined, { sensitivity: 'base' })
  })
})

function toggleSort(key) {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    return
  }
  sortKey.value = key
  sortDir.value = 'asc'
}

function ariaSort(key) {
  if (sortKey.value !== key) return 'none'
  return sortDir.value === 'asc' ? 'ascending' : 'descending'
}

const selectedItem = computed(
  () => sorted.value.find((item) => item.slug === selectedSlug.value) || sorted.value[0] || null,
)

function isSelected(item) {
  return Boolean(item?.slug && selectedItem.value?.slug === item.slug)
}

function clearFilters() {
  filter.value = ''
  activeTag.value = ''
  installedOnly.value = false
}

function onKeydown(event) {
  if (
    event.key === '/' &&
    !event.metaKey &&
    !event.ctrlKey &&
    !event.altKey &&
    !/input|textarea|select/i.test(document.activeElement?.tagName || '')
  ) {
    event.preventDefault()
    searchInput.value?.focus()
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <div :class="['catalog-shell', { 'catalog-disabled': disabled }]">
    <div class="catalog-toolbar">
      <label class="search catalog-search">
        <Search :size="13" />
        <input
          ref="searchInput"
          v-model="filter"
          type="search"
          :placeholder="t('templates.auto.ea73467c')"
          :aria-label="t('templates.auto.08b9a69c')"
        />
        <button
          v-if="filter"
          type="button"
          class="mv-search-clear"
          :aria-label="t('app.close')"
          @click="filter = ''"
        >
          <X :size="11" />
        </button>
        <kbd v-else class="catalog-kbd">/</kbd>
      </label>

      <div class="catalog-toolbar-right">
        <button
          type="button"
          class="ghost small catalog-installed-toggle"
          :aria-pressed="installedOnly"
          :disabled="disabled"
          @click="installedOnly = !installedOnly"
        >
          <Check :size="12" />
          {{ t('templates.installedOnly') }}
        </button>
        <button
          type="button"
          class="ghost small"
          :title="t('templates.surprise')"
          :aria-label="t('templates.surprise')"
          @click="surpriseMe"
        >
          <Shuffle :size="12" />
        </button>
        <div class="mv-seg mv-seg-mini catalog-view-toggle" role="group" :aria-label="t('templates.auto.184f7757')">
          <button
            type="button"
            :class="{ active: viewMode === 'table' }"
            :aria-pressed="viewMode === 'table'"
            :aria-label="t('templates.viewTable')"
            :title="t('templates.viewTable')"
            @click="viewMode = 'table'"
          >
            <Table2 :size="12" />
          </button>
          <button
            type="button"
            :class="{ active: viewMode === 'grid' }"
            :aria-pressed="viewMode === 'grid'"
            :aria-label="t('templates.viewGrid')"
            :title="t('templates.viewGrid')"
            @click="viewMode = 'grid'"
          >
            <LayoutGrid :size="12" />
          </button>
        </div>

        <button
          v-if="showCustom"
          type="button"
          class="ghost small catalog-custom-btn"
          :disabled="disabled"
          @click="selectCustom"
        >
          <FileCode2 :size="12" />
          {{ t('deploy.auto.064c239c') }}
        </button>
      </div>
    </div>

    <p class="catalog-count muted">
      {{ t('templates.resultsCount', { count: sorted.length, total: templates.length }) }}
    </p>

    <div class="catalog-body">
      <nav class="catalog-rail" :aria-label="t('templates.auto.184f7757')">
        <button
          type="button"
          class="catalog-rail-btn"
          :aria-pressed="!activeTag && !installedOnly"
          @click="activeTag = ''; installedOnly = false"
        >
          <span>{{ t('volumes.filterAll') }}</span>
          <span class="mv-seg-count">{{ templates.length }}</span>
        </button>
        <button
          v-for="tag in tagCounts"
          :key="tag.name"
          type="button"
          class="catalog-rail-btn"
          :aria-pressed="activeTag === tag.name"
          @click="activeTag = activeTag === tag.name ? '' : tag.name"
        >
          <span>{{ tag.name }}</span>
          <span class="mv-seg-count">{{ tag.count }}</span>
        </button>
        <div class="catalog-rail-sep" aria-hidden="true" />
        <button
          type="button"
          class="catalog-rail-btn"
          :aria-pressed="installedOnly"
          @click="installedOnly = !installedOnly"
        >
          <span class="catalog-rail-installed-label">
            <Check :size="11" />
            {{ t('templates.installedOnly') }}
          </span>
          <span class="mv-seg-count">{{ installedCount }}</span>
        </button>
      </nav>

      <div class="catalog-main">

    <div v-if="sorted.length && viewMode === 'table'" class="mv-table-wrap catalog-table-wrap">
      <table class="mv-table catalog-table">
        <thead>
          <tr>
            <th :aria-sort="ariaSort('name')">
              <button
                type="button"
                class="storage-sort"
                :class="{ active: sortKey === 'name' }"
                @click="toggleSort('name')"
              >
                {{ t('templates.colApp') }}
                <ArrowUp v-if="sortKey === 'name' && sortDir === 'asc'" :size="10" />
                <ArrowDown v-else-if="sortKey === 'name' && sortDir === 'desc'" :size="10" />
                <ArrowUpDown v-else :size="10" class="storage-sort-idle" />
              </button>
            </th>
            <th :aria-sort="ariaSort('tag')">
              <button
                type="button"
                class="storage-sort"
                :class="{ active: sortKey === 'tag' }"
                @click="toggleSort('tag')"
              >
                {{ t('templates.colCategory') }}
                <ArrowUp v-if="sortKey === 'tag' && sortDir === 'asc'" :size="10" />
                <ArrowDown v-else-if="sortKey === 'tag' && sortDir === 'desc'" :size="10" />
                <ArrowUpDown v-else :size="10" class="storage-sort-idle" />
              </button>
            </th>
            <th class="catalog-col-desc">{{ t('templates.colDescription') }}</th>
            <th>{{ t('templates.colPorts') }}</th>
            <th class="mv-num">{{ t('templates.colActions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="item in sorted"
            :key="item.slug"
            :class="['catalog-row', { disabled, sel: isSelected(item) }]"
            :aria-selected="isSelected(item)"
            tabindex="0"
            @click="previewItem(item)"
            @keydown.enter.self="previewItem(item)"
            @keydown.space.self.prevent="previewItem(item)"
          >
            <td class="catalog-cell-app">
              <div class="catalog-cell-title">
                <span :class="['tpl-tile', tileClass(item)]" style="width:28px;height:28px" aria-hidden="true">{{ monogram(item) }}</span>
                <strong>{{ item.name }}</strong>
                <span
                  v-if="isInstalled(item)"
                  class="pill ok"
                  :title="t('templates.installed')"
                  :aria-label="t('templates.installed')"
                >
                  <Check :size="9" />
                  {{ t('templates.installed') }}
                </span>
              </div>
              <p class="catalog-cell-sub muted">{{ templateBlurb(item) }}</p>
            </td>
            <td class="catalog-cell-cat">
              <span v-if="templateTags(item)[0]" class="pill">{{ templateTags(item)[0] }}</span>
              <span v-else class="muted">—</span>
            </td>
            <td class="catalog-col-desc catalog-cell-desc" :title="templateBlurb(item)">
              <span class="muted">{{ templateBlurb(item) }}</span>
            </td>
            <td class="catalog-cell-ports">
              <span v-if="item.ports?.length" class="mono muted">{{ item.ports[0] }}</span>
              <span v-else class="muted">—</span>
            </td>
            <td class="mv-num catalog-cell-actions" @click.stop>
              <button
                type="button"
                class="primary small"
                :disabled="disabled"
                @click="selectItem(item)"
              >
                <Play :size="11" />
                {{ t('templates.deploy') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-else-if="sorted.length && viewMode === 'grid'" class="catalog-grid">
      <article
        v-for="item in sorted"
        :key="item.slug"
        :class="['app-card', { disabled, sel: isSelected(item) }]"
        @click="previewItem(item)"
      >
        <div class="app-card-top">
          <span style="display:flex;align-items:center;gap:8px;min-width:0">
            <span :class="['tpl-tile', tileClass(item)]" style="width:34px;height:34px" aria-hidden="true">{{ monogram(item) }}</span>
            <h3>{{ item.name }}</h3>
          </span>
          <div class="app-card-badges">
            <span v-if="isInstalled(item)" class="pill ok" :title="t('templates.installed')" :aria-label="t('templates.installed')">
              <Check :size="10" />
              {{ t('templates.installed') }}
            </span>
            <span v-if="templateTags(item)[0]" class="pill">{{ templateTags(item)[0] }}</span>
          </div>
        </div>

        <div class="app-card-body">
          <p>{{ templateBlurb(item) }}</p>
        </div>

        <div class="app-card-foot" @click.stop>
          <div class="app-card-ports">
            <span v-for="port in (item.ports || []).slice(0, 2)" :key="port" class="chip">{{ port }}</span>
          </div>
          <button
            type="button"
            class="primary small"
            :disabled="disabled"
            @click="selectItem(item)"
          >
            <Play :size="11" />
            {{ t('templates.deploy') }}
          </button>
        </div>
      </article>
    </div>

    <p v-else-if="templatesError" class="muted empty-filter">
      {{ t('templates.auto.1dabe317') }} {{ templatesError }}
    </p>
    <div v-else class="card empty-card">
      <Search :size="18" />
      <p class="muted">{{ t('templates.auto.5cf5f281') }}{{ filter || activeTag }}”.</p>
      <button type="button" class="ghost small" @click="clearFilters">
        {{ t('machine.auto.41222671') }}
      </button>
    </div>
      </div>

      <aside class="catalog-preview">
        <template v-if="selectedItem">
          <span :class="['tpl-tile tpl-tile-lg', tileClass(selectedItem)]" aria-hidden="true">{{ monogram(selectedItem) }}</span>
          <div class="catalog-preview-head">
            <div class="catalog-preview-name">{{ selectedItem.name }}</div>
            <div class="catalog-preview-pills">
              <span v-if="templateTags(selectedItem)[0]" class="pill">{{ templateTags(selectedItem)[0] }}</span>
              <span v-if="isInstalled(selectedItem)" class="pill ok">
                <Check :size="9" />
                {{ t('templates.installed') }}
              </span>
            </div>
          </div>
          <p class="muted catalog-preview-desc">{{ templateBlurb(selectedItem) }}</p>
          <div v-if="selectedItem.ports?.length" class="catalog-preview-ports">
            <span v-for="port in selectedItem.ports" :key="port" class="chip mono">{{ port }}</span>
          </div>
          <ul v-if="selectedItem.notes?.length" class="catalog-preview-notes muted">
            <li v-for="(note, idx) in (selectedItem.notes || []).slice(0, 2)" :key="idx">{{ note }}</li>
          </ul>
          <a
            v-if="selectedItem.website"
            class="catalog-preview-site mono"
            :href="selectedItem.website"
            target="_blank"
            rel="noopener noreferrer"
          >{{ selectedItem.website }}</a>
          <button type="button" class="primary" :disabled="disabled" @click="selectItem(selectedItem)">
            <Play :size="11" />
            {{ t('templates.deploy') }}
          </button>
        </template>
        <p v-else class="muted">{{ t('templates.previewEmpty') }}</p>
      </aside>
    </div>
  </div>
</template>
