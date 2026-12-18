<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Archive, LoaderCircle, RefreshCw, Search, ShieldCheck, Trash2, Upload } from '@lucide/vue'
import { hostFor } from '../lib/stackPorts.js'
import {
  filterResources,
  isDanglingImage,
  isResourceRemovable,
  resourceCounts,
  resourceKey,
  sortResources,
  summarizeResources,
} from '../lib/storage.js'
import { runCommand, state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import { useVolumeActions } from '../composables/useVolumeActions.js'
import { useVolumeBackups } from '../composables/useVolumeBackups.js'
import StorageBrowsersGrid from '../components/StorageBrowsersGrid.vue'
import StorageCleanupModal from '../components/StorageCleanupModal.vue'
import StorageImagesTable from '../components/StorageImagesTable.vue'
import StorageSummaryPanel from '../components/StorageSummaryPanel.vue'
import StorageVolumesTable from '../components/StorageVolumesTable.vue'
import VolumeBackupModals from '../components/VolumeBackupModals.vue'
import VolumeBrowseModal from '../components/VolumeBrowseModal.vue'

const props = defineProps({
  machineId: { type: String, default: '' },
})

const { t } = useI18n()
const route = useRoute()
const targetId = computed(() => props.machineId || route.params.id)

const machine = computed(() => state.machines.find((m) => m.id === targetId.value) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const host = computed(() => hostFor(snapshot.value))
const sessions = computed(() => snapshot.value?.browsers || [])

const volumes = ref([])
const loading = ref(false)
const loadError = ref('')
const images = ref([])
const imagesLoading = ref(false)
const imagesError = ref('')
const resourceTab = ref('images')
const resourceFilter = ref('all')
const query = ref('')
const sortKey = ref('')
const sortDir = ref('asc')
const danglingOnly = ref(false)
const selectedKeys = ref(new Set())

const { busy, error: opError, notice: opNotice, act, refresh } = useMachineOps(
  () => machine.value,
  { autoRefresh: false },
)

const sessionByVolume = computed(() => {
  const out = {}
  for (const b of sessions.value) out[b.volume] = b
  return out
})

const scheduleByVolume = computed(() => {
  const out = {}
  for (const s of snapshot.value?.backup_schedules || []) {
    if (s?.enabled) out[s.volume] = s
  }
  return out
})

const imageSummary = computed(() => summarizeResources(images.value))
const volumeSummary = computed(() => summarizeResources(volumes.value))
const activeItems = computed(() =>
  resourceTab.value === 'images' ? images.value : resourceTab.value === 'volumes' ? volumes.value : [],
)
const activeKind = computed(() => (resourceTab.value === 'images' ? 'images' : 'volumes'))
const activeCounts = computed(() => resourceCounts(activeItems.value))
const filteredResources = computed(() =>
  filterResources(activeItems.value, resourceFilter.value, query.value, {
    danglingOnly: resourceTab.value === 'images' && danglingOnly.value,
  }),
)
const sortedResources = computed(() =>
  sortResources(filteredResources.value, activeKind.value, sortKey.value, sortDir.value),
)
const danglingCount = computed(() => images.value.filter(isDanglingImage).length)
const selectableResources = computed(() =>
  filteredResources.value.filter((item) => isResourceRemovable(item, activeKind.value)),
)
const selectedItems = computed(() =>
  activeItems.value.filter(
    (item) =>
      isResourceRemovable(item, activeKind.value) &&
      selectedKeys.value.has(resourceKey(item, activeKind.value)),
  ),
)
const selectedCount = computed(() => selectedItems.value.length)
const allFilteredSelected = computed(
  () =>
    selectableResources.value.length > 0 &&
    selectableResources.value.every((item) =>
      selectedKeys.value.has(resourceKey(item, activeKind.value)),
    ),
)
const someFilteredSelected = computed(
  () =>
    !allFilteredSelected.value &&
    selectableResources.value.some((item) =>
      selectedKeys.value.has(resourceKey(item, activeKind.value)),
    ),
)
const purgeTargets = computed(() =>
  selectedCount.value ? selectedItems.value : activeItems.value.filter((item) => !item.in_use),
)
const purgeCount = computed(() => purgeTargets.value.length)
const activePurgeCmd = computed(() =>
  resourceTab.value === 'images' ? 'images.purge' : resourceTab.value === 'volumes' ? 'volumes.purge' : '',
)
const activeLoading = computed(() =>
  resourceTab.value === 'images' ? imagesLoading.value : resourceTab.value === 'volumes' ? loading.value : busy.value === 'refresh',
)
const searchPlaceholder = computed(() =>
  resourceTab.value === 'images' ? t('volumes.filterImagesPlaceholder') : t('volumes.filterVolumesPlaceholder'),
)
const purgeTitle = computed(() => {
  if (resourceTab.value === 'browsers') return t('volumes.purgeBrowsersTitle')
  const isImages = resourceTab.value === 'images'
  if (selectedCount.value) {
    return t(isImages ? 'volumes.removeSelectedImages' : 'volumes.removeSelectedVolumes', { count: selectedCount.value }, selectedCount.value)
  }
  if (!purgeCount.value) return t(isImages ? 'volumes.purgeNoneImages' : 'volumes.purgeNoneVolumes')
  return t(isImages ? 'volumes.removeUnusedImages' : 'volumes.removeUnusedVolumes', { count: purgeCount.value }, purgeCount.value)
})
const footNote = computed(() =>
  resourceTab.value === 'images'
    ? t('volumes.footNoteImages')
    : resourceTab.value === 'volumes'
      ? t('volumes.footNoteVolumes')
      : t('volumes.footNoteBrowsers'),
)

function itemKey(item) {
  return resourceKey(item, activeKind.value)
}
function clearSelection() {
  selectedKeys.value = new Set()
}
function pruneSelection() {
  const valid = new Set(activeItems.value.filter((i) => isResourceRemovable(i, activeKind.value)).map(itemKey))
  selectedKeys.value = new Set([...selectedKeys.value].filter((key) => valid.has(key)))
}
function setResourceTab(tab) {
  if (resourceTab.value === tab) return
  resourceTab.value = tab
  resourceFilter.value = 'all'
  query.value = ''
  sortKey.value = ''
  sortDir.value = 'asc'
  danglingOnly.value = false
  clearSelection()
}
function toggleSort(key) {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    return
  }
  sortKey.value = key
  sortDir.value = key === 'size' || key === 'created' ? 'desc' : 'asc'
}
function toggleSelect(item) {
  if (!isResourceRemovable(item, activeKind.value)) return
  const next = new Set(selectedKeys.value)
  const key = itemKey(item)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  selectedKeys.value = next
}
function toggleSelectAll() {
  const next = new Set(selectedKeys.value)
  if (allFilteredSelected.value) selectableResources.value.forEach((i) => next.delete(itemKey(i)))
  else selectableResources.value.forEach((i) => next.add(itemKey(i)))
  selectedKeys.value = next
}

async function loadVolumes() {
  if (!machine.value || loading.value) return
  loading.value = true
  loadError.value = ''
  try {
    const res = await runCommand(machine.value, 'volumes.list', undefined, { timeoutMs: 2 * 60 * 1000 })
    volumes.value = Array.isArray(res) ? res : []
    pruneSelection()
  } catch (err) {
    loadError.value = err?.message || String(err)
  } finally {
    loading.value = false
  }
}

async function loadImages() {
  if (!machine.value || imagesLoading.value) return
  imagesLoading.value = true
  imagesError.value = ''
  try {
    const res = await runCommand(machine.value, 'images.list', undefined, { timeoutMs: 2 * 60 * 1000 })
    images.value = Array.isArray(res) ? res : []
    if (danglingOnly.value && !images.value.some(isDanglingImage)) danglingOnly.value = false
    pruneSelection()
  } catch (err) {
    imagesError.value = err?.message || String(err)
  } finally {
    imagesLoading.value = false
  }
}

async function loadStorage() {
  await Promise.all([loadVolumes(), loadImages()])
}

async function refreshActive() {
  if (resourceTab.value === 'images') await loadImages()
  else if (resourceTab.value === 'volumes') await loadVolumes()
  else await refresh()
}

const vb = useVolumeBackups({ machine, opError, opNotice, loadStorage, t })
const va = useVolumeActions({
  machine,
  host,
  busy,
  act,
  opNotice,
  resourceTab,
  selectedCount,
  purgeTargets,
  clearSelection,
  loadStorage,
  t,
})

watch([resourceFilter, query, danglingOnly], clearSelection)
watch(
  targetId,
  (id) => {
    if (!id) return
    volumes.value = []
    images.value = []
    resourceTab.value = 'images'
    resourceFilter.value = 'all'
    query.value = ''
    sortKey.value = ''
    sortDir.value = 'asc'
    danglingOnly.value = false
    clearSelection()
    va.closeDialog()
    vb.resetBackupModals()
    loadStorage()
  },
  { immediate: true },
)

function onKeydown(event) {
  if (event.key !== 'Escape') return
  if (vb.backupsOpen.value) vb.closeBackups()
  else if (vb.scheduleOpen.value) vb.closeSchedule()
  else if (vb.backupOpen.value) vb.closeBackup()
  else if (vb.importOpen.value) vb.closeImport()
  else if (va.cleanupOpen.value) va.closeCleanup()
  else if (va.dialogOpen.value) va.closeDialog()
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <div class="node-tab vol-tab">
    <p v-if="!snapshot" class="empty-inline">{{ t('volumes.noLiveState') }}</p>
    <template v-else>
      <p v-if="opError" class="banner error-banner">{{ opError }}</p>
      <p v-if="opNotice" class="banner notice-banner">{{ opNotice }}</p>

      <StorageSummaryPanel
        :image-summary="imageSummary"
        :volume-summary="volumeSummary"
        :browser-count="sessions.length"
      />

      <section class="mv-card storage-card" :aria-label="t('volumes.storageResourcesAria')">
        <div class="storage-card-top">
          <div class="storage-subtabs" role="tablist" :aria-label="t('volumes.resourceTypeAria')">
            <button type="button" role="tab" :aria-selected="resourceTab === 'images'" :class="['storage-subtab', { active: resourceTab === 'images' }]" @click="setResourceTab('images')">
              {{ t('volumes.images') }} <span class="mv-seg-count">{{ images.length }}</span>
            </button>
            <button type="button" role="tab" :aria-selected="resourceTab === 'volumes'" :class="['storage-subtab', { active: resourceTab === 'volumes' }]" @click="setResourceTab('volumes')">
              {{ t('volumes.volumes') }} <span class="mv-seg-count">{{ volumes.length }}</span>
            </button>
            <button type="button" role="tab" :aria-selected="resourceTab === 'browsers'" :class="['storage-subtab', { active: resourceTab === 'browsers' }]" @click="setResourceTab('browsers')">
              {{ t('volumes.browsers') }} <span class="mv-seg-count">{{ sessions.length }}</span>
            </button>
          </div>
          <div class="storage-card-actions">
            <button type="button" class="ghost small" :disabled="activeLoading" @click="refreshActive">
              <RefreshCw :size="11" :class="{ spin: activeLoading }" />
              {{ activeLoading ? t('volumes.refreshing') : t('volumes.refresh') }}
            </button>
            <button v-if="resourceTab === 'volumes'" type="button" class="ghost small" :disabled="vb.backupsLoading.value" :title="t('volumes.browseBackupsTitle')" @click="vb.openBackups">
              <Archive :size="11" /> {{ t('volumes.backups') }}
            </button>
            <button v-if="resourceTab === 'volumes'" type="button" class="ghost small" :disabled="!!busy || vb.importing.value" :title="t('volumes.importTitle')" @click="vb.openImport">
              <Upload :size="11" /> {{ t('volumes.import') }}
            </button>
            <button type="button" class="ghost small danger" :disabled="!purgeCount || !!busy" :title="purgeTitle" @click="va.requestPurge">
              <LoaderCircle v-if="activePurgeCmd && busy === activePurgeCmd" :size="11" class="spin" />
              <Trash2 v-else :size="11" />
              <template v-if="resourceTab === 'browsers'">{{ t('volumes.purgeUnused') }}</template>
              <template v-else-if="selectedCount">{{ t('volumes.purgeSelectedCount', { count: selectedCount }) }}</template>
              <template v-else>{{ t('volumes.purgeUnusedCount', { count: purgeCount }) }}</template>
            </button>
          </div>
        </div>

        <div v-if="resourceTab !== 'browsers'" class="storage-filters">
          <div class="mv-seg mv-seg-mini" role="tablist" :aria-label="t('volumes.useFilterAria', { kind: resourceTab === 'images' ? t('volumes.imageNoun') : t('volumes.volumeNoun') })">
            <button type="button" role="tab" :aria-selected="resourceFilter === 'all'" :class="{ active: resourceFilter === 'all' }" @click="resourceFilter = 'all'">
              {{ t('volumes.filterAll') }} <span class="mv-seg-count">{{ activeCounts.all }}</span>
            </button>
            <button type="button" role="tab" :aria-selected="resourceFilter === 'used'" :class="{ active: resourceFilter === 'used' }" @click="resourceFilter = 'used'">
              {{ t('volumes.filterInUse') }} <span class="mv-seg-count">{{ activeCounts.used }}</span>
            </button>
            <button type="button" role="tab" :aria-selected="resourceFilter === 'unused'" :class="{ active: resourceFilter === 'unused' }" @click="resourceFilter = 'unused'">
              {{ t('volumes.filterUnused') }} <span class="mv-seg-count">{{ activeCounts.unused }}</span>
            </button>
          </div>
          <div class="storage-filters-right">
            <button v-if="resourceTab === 'images'" type="button" class="chip storage-chip" :class="{ active: danglingOnly }" :aria-pressed="danglingOnly" :disabled="!danglingCount" :title="t('volumes.showDanglingTitle')" @click="danglingOnly = !danglingOnly">
              {{ t('volumes.dangling') }} <span class="mv-seg-count">{{ danglingCount }}</span>
            </button>
            <label class="storage-search">
              <Search :size="11" />
              <input v-model="query" type="search" :placeholder="searchPlaceholder" :aria-label="searchPlaceholder" />
            </label>
          </div>
        </div>

        <StorageImagesTable
          v-if="resourceTab === 'images'"
          :images="images"
          :filtered="filteredResources"
          :sorted="sortedResources"
          :loading="imagesLoading"
          :error="imagesError"
          :busy="busy"
          :sort-key="sortKey"
          :sort-dir="sortDir"
          :selectable-count="selectableResources.length"
          :all-selected="allFilteredSelected"
          :some-selected="someFilteredSelected"
          :selected-keys="selectedKeys"
          @toggle-sort="toggleSort"
          @toggle-select="toggleSelect"
          @toggle-select-all="toggleSelectAll"
          @remove="va.requestRemoveImage"
        />
        <StorageVolumesTable
          v-else-if="resourceTab === 'volumes'"
          :volumes="volumes"
          :filtered="filteredResources"
          :sorted="sortedResources"
          :loading="loading"
          :error="loadError"
          :host="host"
          :session-by-volume="sessionByVolume"
          :schedule-by-volume="scheduleByVolume"
          :busy="busy"
          :starting="va.starting.value"
          :saving-schedule="vb.savingSchedule.value"
          :backing-up="vb.backingUp.value"
          :sort-key="sortKey"
          :sort-dir="sortDir"
          :selectable-count="selectableResources.length"
          :all-selected="allFilteredSelected"
          :some-selected="someFilteredSelected"
          :selected-keys="selectedKeys"
          @toggle-sort="toggleSort"
          @toggle-select="toggleSelect"
          @toggle-select-all="toggleSelectAll"
          @browse="va.openDialog"
          @stop-browse="va.stopBrowse"
          @schedule="(v) => vb.openSchedule(v, scheduleByVolume[v.name])"
          @export="vb.exportVolume"
          @remove="va.requestRemoveVolume"
        />
        <StorageBrowsersGrid v-else :sessions="sessions" :host="host" :busy="busy" @stop-browse="va.stopBrowse" />

        <div class="storage-card-foot">
          <ShieldCheck :size="11" />
          <span>{{ footNote }}</span>
        </div>
      </section>
    </template>

    <VolumeBrowseModal
      v-model:username="va.username.value"
      v-model:password="va.password.value"
      :open="va.dialogOpen.value"
      :volume="va.browseVolume.value"
      :starting="va.starting.value"
      :error="va.dialogError.value"
      @close="va.closeDialog"
      @submit="va.submitBrowse"
    />
    <StorageCleanupModal :open="va.cleanupOpen.value" :target="va.cleanupTarget.value" :busy="busy" @close="va.closeCleanup" @confirm="va.confirmCleanup" />
    <VolumeBackupModals
      v-model:schedule-interval="vb.scheduleInterval.value"
      v-model:schedule-retention="vb.scheduleRetention.value"
      v-model:import-name="vb.importName.value"
      v-model:import-path="vb.importPath.value"
      :backups-open="vb.backupsOpen.value"
      :backups="vb.backups.value"
      :backups-loading="vb.backupsLoading.value"
      :backups-error="vb.backupsError.value"
      :backup-deleting="vb.backupDeleting.value"
      :schedule-open="vb.scheduleOpen.value"
      :schedule-volume="vb.scheduleVolume.value"
      :schedule-current="scheduleByVolume[vb.scheduleVolume.value] || null"
      :schedule-backups="vb.scheduleBackups.value"
      :schedule-backups-loading="vb.scheduleBackupsLoading.value"
      :schedule-error="vb.scheduleError.value"
      :saving-schedule="vb.savingSchedule.value"
      :run-backup-busy="vb.runBackupBusy.value"
      :backup-open="vb.backupOpen.value"
      :backup-result="vb.backupResult.value"
      :backup-copied="vb.backupCopied.value"
      :import-open="vb.importOpen.value"
      :import-error="vb.importError.value"
      :importing="vb.importing.value"
      @close-backups="vb.closeBackups"
      @refresh-backups="vb.loadBackups"
      @restore-backup="vb.restoreFromBackup"
      @delete-backup="vb.deleteBackup"
      @close-schedule="vb.closeSchedule"
      @submit-schedule="vb.submitSchedule"
      @disable-schedule="vb.disableSchedule"
      @run-backup-now="vb.runBackupNow"
      @close-backup="vb.closeBackup"
      @copy-backup-path="vb.copyBackupPath"
      @close-import="vb.closeImport"
      @submit-import="vb.submitImport"
    />
  </div>
</template>
