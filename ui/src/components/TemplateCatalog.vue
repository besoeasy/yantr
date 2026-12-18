<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Check,
  ChevronDown,
  Copy,
  FileCode2,
  LayoutGrid,
  List,
  Play,
  Search,
  X,
} from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { loadTemplateContent, templates, templatesError } from '../lib/templates.js'
import { templateIcon } from '../lib/templateIcons.js'

const { t } = useI18n()

const props = defineProps({
  actionLabel: { type: String, default: '' },
  installedIds: { type: Object, default: () => new Set() },
  showCustom: { type: Boolean, default: false },
})
const emit = defineEmits(['select', 'custom'])

const filter = ref('')
const activeTag = ref('')
const showAllTags = ref(false)
const viewMode = ref('grid')
const copied = ref('')
const copying = ref('')
const searchInput = ref(null)
let copyTimer = null

const TOP_TAG_LIMIT = 10

function templateTags(item) {
  if (Array.isArray(item.tags) && item.tags.length) return item.tags
  return item.tag ? [item.tag] : []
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

const visibleTags = computed(() =>
  showAllTags.value ? tagCounts.value : tagCounts.value.slice(0, TOP_TAG_LIMIT),
)

const filtered = computed(() => {
  const q = filter.value.trim().toLowerCase()
  const tag = activeTag.value
  return templates.value.filter((item) => {
    if (tag && !templateTags(item).includes(tag)) return false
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

function clearFilters() {
  filter.value = ''
  activeTag.value = ''
}

async function copyTemplate(item) {
  if (copying.value) return
  copying.value = item.slug
  try {
    const content = item.content || (await loadTemplateContent(item))
    if (await copyText(content)) {
      copied.value = item.slug
      clearTimeout(copyTimer)
      copyTimer = setTimeout(() => {
        if (copied.value === item.slug) copied.value = ''
      }, 1500)
    }
  } finally {
    copying.value = ''
  }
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
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  clearTimeout(copyTimer)
})
</script>

<template>
  <div class="catalog-shell">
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
        <div class="mv-seg mv-seg-mini catalog-view-toggle" role="group" :aria-label="t('templates.auto.184f7757')">
          <button
            type="button"
            :class="{ active: viewMode === 'grid' }"
            :aria-pressed="viewMode === 'grid'"
            @click="viewMode = 'grid'"
          >
            <LayoutGrid :size="12" />
          </button>
          <button
            type="button"
            :class="{ active: viewMode === 'list' }"
            :aria-pressed="viewMode === 'list'"
            @click="viewMode = 'list'"
          >
            <List :size="12" />
          </button>
        </div>

        <button
          v-if="showCustom"
          type="button"
          class="ghost small catalog-custom-btn"
          @click="emit('custom')"
        >
          <FileCode2 :size="12" />
          {{ t('deploy.auto.064c239c') }}
        </button>
      </div>
    </div>

    <div v-if="tagCounts.length" class="catalog-tags" role="tablist" :aria-label="t('templates.auto.184f7757')">
      <button
        type="button"
        role="tab"
        :aria-selected="!activeTag"
        :class="['catalog-tag', { active: !activeTag }]"
        @click="activeTag = ''"
      >
        {{ t('volumes.filterAll') }}
        <span class="mv-seg-count">{{ templates.length }}</span>
      </button>
      <button
        v-for="tag in visibleTags"
        :key="tag.name"
        type="button"
        role="tab"
        :aria-selected="activeTag === tag.name"
        :class="['catalog-tag', { active: activeTag === tag.name }]"
        @click="activeTag = activeTag === tag.name ? '' : tag.name"
      >
        {{ tag.name }}
        <span class="mv-seg-count">{{ tag.count }}</span>
      </button>
      <button
        v-if="tagCounts.length > TOP_TAG_LIMIT"
        type="button"
        class="catalog-tag catalog-tag-more"
        @click="showAllTags = !showAllTags"
      >
        <ChevronDown :size="11" :class="{ rotated: showAllTags }" />
        {{ showAllTags ? '−' : `+${tagCounts.length - TOP_TAG_LIMIT}` }}
      </button>
    </div>

    <div v-if="filtered.length && viewMode === 'grid'" class="catalog-grid">
      <article
        v-for="item in filtered"
        :key="item.slug"
        class="app-card"
        @click="emit('select', item)"
      >
        <div class="app-card-top">
          <div class="tile app-card-tile">
            <component :is="templateIcon(item.icon)" :size="17" />
          </div>
          <div class="app-card-badges">
            <span v-if="isInstalled(item)" class="pill ok">
              <Check :size="10" />
            </span>
            <span v-if="templateTags(item)[0]" class="pill">{{ templateTags(item)[0] }}</span>
          </div>
        </div>

        <div class="app-card-body">
          <h3>{{ item.name }}</h3>
          <p>{{ templateBlurb(item) }}</p>
        </div>

        <div class="app-card-foot" @click.stop>
          <div class="app-card-ports">
            <span v-for="port in (item.ports || []).slice(0, 2)" :key="port" class="chip">{{ port }}</span>
          </div>
          <div class="row-actions">
            <button
              type="button"
              class="icon-btn app-card-copy"
              :title="t('templates.copyFile', { file: item.file })"
              :aria-label="t('templates.copyFile', { file: item.file })"
              @click="copyTemplate(item)"
            >
              <Check v-if="copied === item.slug" :size="12" />
              <Copy v-else :size="12" />
            </button>
            <button type="button" class="primary small" @click="emit('select', item)">
              <Play :size="11" />
              {{ actionLabel || t('templates.deploy') }}
            </button>
          </div>
        </div>
      </article>
    </div>

    <div v-else-if="filtered.length && viewMode === 'list'" class="catalog-list">
      <div
        v-for="item in filtered"
        :key="item.slug"
        class="app-row"
        @click="emit('select', item)"
      >
        <div class="tile app-row-tile">
          <component :is="templateIcon(item.icon)" :size="15" />
        </div>
        <div class="app-row-main">
          <div class="app-row-title">
            <strong>{{ item.name }}</strong>
            <span v-if="templateTags(item)[0]" class="pill">{{ templateTags(item)[0] }}</span>
            <span v-if="isInstalled(item)" class="pill ok"><Check :size="9" /></span>
          </div>
          <p class="muted tiny">{{ templateBlurb(item) }}</p>
        </div>
        <div class="app-row-ports">
          <span v-for="port in (item.ports || []).slice(0, 2)" :key="port" class="chip">{{ port }}</span>
        </div>
        <div class="row-actions" @click.stop>
          <button
            type="button"
            class="icon-btn"
            :title="t('templates.copyFile', { file: item.file })"
            :aria-label="t('templates.copyFile', { file: item.file })"
            @click="copyTemplate(item)"
          >
            <Check v-if="copied === item.slug" :size="12" />
            <Copy v-else :size="12" />
          </button>
          <button type="button" class="primary small" @click="emit('select', item)">
            <Play :size="11" />
            {{ actionLabel || t('templates.deploy') }}
          </button>
        </div>
      </div>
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
</template>
