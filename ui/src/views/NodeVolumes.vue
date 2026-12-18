<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  Archive,
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  CalendarClock,
  Check,
  Copy,
  Download,
  ExternalLink,
  FolderOpen,
  Images as ImagesIcon,
  LoaderCircle,
  Lock,
  RefreshCw,
  Search,
  ShieldCheck,
  Trash2,
  TriangleAlert,
  Unlock,
  Upload,
  X,
} from '@lucide/vue'
import { copyText } from '../lib/clipboard.js'
import { formatBytes } from '../lib/machineMetrics.js'
import { hostFor } from '../lib/stackPorts.js'
import {
  filterResources,
  imagePrimaryName,
  imageTagsLabel,
  isDanglingImage,
  isResourceRemovable,
  resourceCounts,
  resourceKey,
  sortResources,
  summarizeResources,
} from '../lib/storage.js'
import {
  backupRetentionPreview,
  browserUrl,
  formatScheduleTime,
  validateBackupSchedule,
  validateBrowserAuth,
  validateVolumeBackup,
} from '../lib/volumes.js'
import { refreshSnapshot, runCommand, state } from '../composables/useDashboard.js'
import { useMachineOps } from '../composables/useMachineOps.js'
import { useI18n } from 'vue-i18n'

const props = defineProps({
  machineId: { type: String, default: '' },
})

const { t, locale } = useI18n()
const route = useRoute()
const targetId = computed(() => props.machineId || route.params.id)

const machine = computed(() => state.machines.find((m) => m.id === targetId.value) || null)
const snapshot = computed(() =>
  machine.value ? state.snapshots[machine.value.publicKey] || null : null,
)
const host = computed(() => hostFor(snapshot.value))
const sessions = computed(() => snapshot.value?.browsers || [])

const LIB_ERROR_KEYS = {
  'Provide both a username and password, or leave both blank.': 'volumes.authBothRequired',
  "Username may only contain letters, digits, '_', '.', '-' (max 64).":
    'volumes.authUsernameInvalid',
  'Password is too long (max 128 characters).': 'volumes.authPasswordLong',
  'Password may not contain spaces or any of : @ , |': 'volumes.authPasswordChars',
  'Volume name is required.': 'volumes.backupVolumeRequired',
  "Volume name must start with a letter or digit and use only letters, digits, '_', '.', '-'.":
    'volumes.backupVolumeInvalid',
  'Backup file path is required.': 'volumes.backupPathRequired',
  'Interval must be a whole number of hours between 1 and 720.':
    'volumes.scheduleIntervalInvalid',
  'Retention must be a whole number between 1 and 100 backups.':
    'volumes.scheduleRetentionInvalid',
}

function libErrorText(message) {
  if (!message) return ''
  const key = LIB_ERROR_KEYS[message]
  return key ? t(key) : message
}

function imageStateText(img) {
  const names = Array.isArray(img?.used_by) ? img.used_by.filter(Boolean) : []
  if (names.length) return names.join(', ')
  return img?.in_use ? t('volumes.stateInUse') : t('volumes.stateUnused')
}

function volumeStateText(v) {
  const names = Array.isArray(v?.used_by) ? v.used_by.filter(Boolean) : []
  if (names.length) return names.join(', ')
  return v?.in_use ? t('volumes.stateInUse') : t('volumes.stateUnused')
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

function browserAuthText(b) {
  if (!b) return ''
  return b.auth
    ? t('volumes.signInUser', { user: b.username || t('volumes.userFallback') })
    : t('volumes.noSignIn')
}

function scheduleSummary(schedule) {
  if (!schedule || !schedule.enabled) return ''
  const hours = Number(schedule.interval_hours) || 0
  const keep = Number(schedule.retention) || 0
  return t('volumes.scheduleSummary', { hours, keep })
}

function purgeNoticeText(result, kind) {
  const removed = Number(result?.count ?? result?.removed?.length ?? 0)
  const freed = Number(result?.freed_bytes) || 0
  const plural = kind === 'image' ? 'Images' : 'Volumes'
  let text = removed
    ? freed > 0
      ? t(
          `volumes.purgeRemovedFreed${plural}`,
          { count: removed, freed: formatBytes(freed) },
          removed,
        )
      : t(`volumes.purgeRemoved${plural}`, { count: removed }, removed)
    : t(kind === 'image' ? 'volumes.purgeNothingImages' : 'volumes.purgeNothingVolumes')
  const failures = Array.isArray(result?.errors) ? result.errors : []
  if (failures.length) {
    const first = failures[0]
    const detail = first?.name
      ? `${first.name}: ${first?.error || t('volumes.failed')}`
      : first?.error || t('volumes.failed')
    text += ` · ${t('volumes.purgeFailedSuffix', { count: failures.length, detail })}`
  }
  return text
}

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
const copied = ref('')
let copyTimer = null

const cleanupOpen = ref(false)
const cleanupTarget = ref(null)

const backingUp = ref('')
const backupOpen = ref(false)
const backupResult = ref(null)
const backupCopied = ref(false)
let backupCopyTimer = null
const importOpen = ref(false)
const importName = ref('')
const importPath = ref('')
const importError = ref('')
const importing = ref(false)

const backupsOpen = ref(false)
const backups = ref([])
const backupsLoading = ref(false)
const backupsError = ref('')
const backupDeleting = ref('')

const scheduleOpen = ref(false)
const scheduleVolume = ref('')
const scheduleInterval = ref(24)
const scheduleRetention = ref(7)
const scheduleError = ref('')
const scheduleBackups = ref([])
const scheduleBackupsLoading = ref(false)
const runBackupBusy = ref(false)
const scheduleRetentionPreview = computed(() =>
  backupRetentionPreview(scheduleBackups.value, scheduleRetention.value),
)
const savingSchedule = ref(false)

const dialogOpen = ref(false)
const browseVolume = ref('')
const username = ref('')
const password = ref('')
const starting = ref(false)
const dialogError = ref('')

const {
  busy,
  error: opError,
  notice: opNotice,
  act,
  refresh,
} = useMachineOps(() => machine.value, { autoRefresh: !props.machineId })

const authCheck = computed(() => validateBrowserAuth(username.value, password.value))
const canSubmit = computed(
  () => !!browseVolume.value && !starting.value && authCheck.value.ok,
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
const unusedImages = computed(() => images.value.filter((img) => !img.in_use))
const volumeSummary = computed(() => summarizeResources(volumes.value))
const unusedVolumes = computed(() => volumes.value.filter((v) => !v.in_use))

const imageUnusedPercent = computed(() =>
  imageSummary.value.totalBytes > 0
    ? Math.min(100, (imageSummary.value.unusedBytes / imageSummary.value.totalBytes) * 100)
    : 0,
)
const volumeUnusedPercent = computed(() =>
  volumeSummary.value.totalBytes > 0
    ? Math.min(100, (volumeSummary.value.unusedBytes / volumeSummary.value.totalBytes) * 100)
    : 0,
)

const activeItems = computed(() => {
  if (resourceTab.value === 'images') return images.value
  if (resourceTab.value === 'volumes') return volumes.value
  return []
})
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
const activeUnused = computed(() => activeItems.value.filter((item) => !item.in_use))
const purgeTargets = computed(() =>
  selectedCount.value ? selectedItems.value : activeUnused.value,
)
const purgeCount = computed(() => purgeTargets.value.length)
const activePurgeCmd = computed(() =>
  resourceTab.value === 'images'
    ? 'images.purge'
    : resourceTab.value === 'volumes'
      ? 'volumes.purge'
      : '',
)
const activeLoading = computed(() => {
  if (resourceTab.value === 'images') return imagesLoading.value
  if (resourceTab.value === 'volumes') return loading.value
  return busy.value === 'refresh'
})
const searchPlaceholder = computed(() =>
  resourceTab.value === 'images'
    ? t('volumes.filterImagesPlaceholder')
    : t('volumes.filterVolumesPlaceholder'),
)
const purgeTitle = computed(() => {
  if (resourceTab.value === 'browsers') return t('volumes.purgeBrowsersTitle')
  const isImages = resourceTab.value === 'images'
  if (selectedCount.value) {
    return t(
      isImages ? 'volumes.removeSelectedImages' : 'volumes.removeSelectedVolumes',
      { count: selectedCount.value },
      selectedCount.value,
    )
  }
  if (!purgeCount.value) {
    return t(isImages ? 'volumes.purgeNoneImages' : 'volumes.purgeNoneVolumes')
  }
  return t(
    isImages ? 'volumes.removeUnusedImages' : 'volumes.removeUnusedVolumes',
    { count: purgeCount.value },
    purgeCount.value,
  )
})
const footNote = computed(() => {
  if (resourceTab.value === 'images') {
    return t('volumes.footNoteImages')
  }
  if (resourceTab.value === 'volumes') {
    return t('volumes.footNoteVolumes')
  }
  return t('volumes.footNoteBrowsers')
})

function sessionFor(name) {
  return sessionByVolume.value[name] || null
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

function itemKey(item) {
  return resourceKey(item, activeKind.value)
}

function isSelected(item) {
  return selectedKeys.value.has(itemKey(item))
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
  if (allFilteredSelected.value) {
    for (const item of selectableResources.value) next.delete(itemKey(item))
  } else {
    for (const item of selectableResources.value) next.add(itemKey(item))
  }
  selectedKeys.value = next
}

function clearSelection() {
  selectedKeys.value = new Set()
}

function pruneSelection() {
  const valid = new Set(
    activeItems.value
      .filter((item) => isResourceRemovable(item, activeKind.value))
      .map(itemKey),
  )
  const next = new Set([...selectedKeys.value].filter((key) => valid.has(key)))
  selectedKeys.value = next
}

async function refreshActive() {
  if (resourceTab.value === 'images') {
    await loadImages()
    return
  }
  if (resourceTab.value === 'volumes') {
    await loadVolumes()
    return
  }
  await refresh()
}

function openCleanup(target) {
  cleanupTarget.value = target
  cleanupOpen.value = true
}

function closeCleanup() {
  if (cleanupTarget.value && busy.value === cleanupTarget.value.cmd) return
  cleanupOpen.value = false
  cleanupTarget.value = null
}

function requestPurge() {
  const selected = selectedCount.value > 0
  const items = purgeTargets.value
  if (!items.length || busy.value) return
  if (resourceTab.value === 'images') {
    openCleanup({
      cmd: 'images.purge',
      args: selected ? { ids: items.map((img) => img.id) } : undefined,
      kind: 'image',
      bulk: true,
      selected,
      totalBytes: items.reduce((sum, img) => sum + (Number(img.size_bytes) || 0), 0),
      warningKey: 'volumes.warningPurgeImages',
      items: items.map((img) => ({
        name: imagePrimaryName(img),
        size: formatBytes(img.size_bytes),
      })),
    })
    return
  }
  if (resourceTab.value === 'volumes') {
    openCleanup({
      cmd: 'volumes.purge',
      args: selected ? { names: items.map((v) => v.name) } : undefined,
      kind: 'volume',
      bulk: true,
      selected,
      totalBytes: items.reduce(
        (sum, v) => sum + (v.size_known ? Number(v.size_bytes) || 0 : 0),
        0,
      ),
      warningKey: 'volumes.warningPurgeVolumes',
      items: items.map((v) => ({
        name: v.name,
        size: v.size_known ? formatBytes(v.size_bytes) : t('volumes.unknownSize'),
      })),
    })
  }
}

function requestRemoveImage(img) {
  if (img.in_use || busy.value) return
  openCleanup({
    cmd: 'images.remove',
    args: { id: img.id },
    kind: 'image',
    bulk: false,
    totalBytes: img.size_bytes,
    warningKey: 'volumes.warningRemoveImage',
    items: [{ name: imagePrimaryName(img), size: formatBytes(img.size_bytes) }],
  })
}

function requestRemoveVolume(v) {
  if (v.in_use || v.is_browsing || busy.value) return
  openCleanup({
    cmd: 'volumes.remove',
    args: { name: v.name },
    kind: 'volume',
    bulk: false,
    totalBytes: v.size_known ? v.size_bytes : 0,
    warningKey: 'volumes.warningRemoveVolume',
    items: [
      {
        name: v.name,
        size: v.size_known ? formatBytes(v.size_bytes) : t('volumes.unknownSize'),
      },
    ],
  })
}

async function confirmCleanup() {
  const target = cleanupTarget.value
  if (!target || busy.value) return
  const res = await act(target.cmd, target.args)
  if (!res) {
    cleanupOpen.value = false
    cleanupTarget.value = null
    return
  }
  cleanupOpen.value = false
  cleanupTarget.value = null
  if (!res.errors?.length) clearSelection()
  await loadStorage()
  opNotice.value = purgeNoticeText(res, target.kind)
}

async function exportVolume(v) {
  if (!machine.value || backingUp.value) return
  backingUp.value = v.name
  opError.value = ''
  try {
    const res = await runCommand(
      machine.value,
      'volume.export',
      { volume: v.name },
      { timeoutMs: 30 * 60 * 1000 },
    )
    backupResult.value = res
    backupCopied.value = false
    backupOpen.value = true
    opNotice.value = t('volumes.exportedNotice', {
      volume: v.name,
      size: formatBytes(res.bytes),
    })
  } catch (err) {
    opError.value = err?.message || String(err)
  } finally {
    backingUp.value = ''
  }
}

function closeBackup() {
  backupOpen.value = false
}

async function copyBackupPath() {
  if (!backupResult.value?.path) return
  if (await copyText(backupResult.value.path)) {
    backupCopied.value = true
    clearTimeout(backupCopyTimer)
    backupCopyTimer = setTimeout(() => {
      backupCopied.value = false
    }, 1500)
  }
}

function scheduleFor(name) {
  return scheduleByVolume.value[name] || null
}

async function loadScheduleBackups(name) {
  scheduleBackups.value = []
  if (!machine.value || !name) return
  scheduleBackupsLoading.value = true
  try {
    const res = await runCommand(
      machine.value,
      'volume.backup.list',
      { volume: name },
      { timeoutMs: 2 * 60 * 1000 },
    )
    if (scheduleVolume.value === name) {
      scheduleBackups.value = Array.isArray(res) ? res : []
    }
  } catch {
    scheduleBackups.value = []
  } finally {
    scheduleBackupsLoading.value = false
  }
}

function openSchedule(v) {
  const existing = scheduleFor(v.name)
  scheduleVolume.value = v.name
  scheduleInterval.value = existing?.interval_hours || 24
  scheduleRetention.value = existing?.retention || 7
  scheduleError.value = ''
  scheduleOpen.value = true
  loadScheduleBackups(v.name)
}

async function runBackupNow() {
  if (!machine.value || runBackupBusy.value) return
  runBackupBusy.value = true
  scheduleError.value = ''
  const name = scheduleVolume.value
  try {
    const res = await runCommand(
      machine.value,
      'volume.backup.run',
      { volume: name },
      { timeoutMs: 10 * 60 * 1000 },
    )
    await refreshSnapshot(machine.value).catch(() => {})
    const pruned = Number(res?.pruned) || 0
    opNotice.value = pruned
      ? t('volumes.backupCreatedPruned', { volume: name, count: pruned }, pruned)
      : t('volumes.backupCreated', { volume: name })
    await loadScheduleBackups(name)
  } catch (err) {
    scheduleError.value = err?.message || String(err)
  } finally {
    runBackupBusy.value = false
  }
}

function closeSchedule() {
  if (savingSchedule.value || runBackupBusy.value) return
  scheduleOpen.value = false
  scheduleError.value = ''
}

async function submitSchedule() {
  if (!machine.value || savingSchedule.value) return
  const check = validateBackupSchedule({
    interval_hours: scheduleInterval.value,
    retention: scheduleRetention.value,
  })
  if (!check.ok) {
    scheduleError.value = libErrorText(check.error)
    return
  }
  savingSchedule.value = true
  scheduleError.value = ''
  try {
    await runCommand(machine.value, 'volume.backup.schedule', {
      volume: scheduleVolume.value,
      interval_hours: Number(scheduleInterval.value),
      retention: Number(scheduleRetention.value),
      enabled: true,
    })
    await refreshSnapshot(machine.value).catch(() => {})
    opNotice.value = t('volumes.scheduleSaved', {
      volume: scheduleVolume.value,
      hours: scheduleInterval.value,
      keep: scheduleRetention.value,
    })
    scheduleOpen.value = false
  } catch (err) {
    scheduleError.value = err?.message || String(err)
  } finally {
    savingSchedule.value = false
  }
}

async function disableSchedule() {
  if (!machine.value || savingSchedule.value) return
  savingSchedule.value = true
  scheduleError.value = ''
  const name = scheduleVolume.value
  try {
    await runCommand(machine.value, 'volume.backup.schedule', {
      volume: name,
      enabled: false,
    })
    await refreshSnapshot(machine.value).catch(() => {})
    opNotice.value = t('volumes.scheduleDisabled', { volume: name })
    scheduleOpen.value = false
  } catch (err) {
    scheduleError.value = err?.message || String(err)
  } finally {
    savingSchedule.value = false
  }
}

function openImport() {
  importName.value = ''
  importPath.value = backupResult.value?.path || ''
  importError.value = ''
  importOpen.value = true
}

async function loadBackups() {
  if (!machine.value) return
  backupsLoading.value = true
  backupsError.value = ''
  try {
    const res = await runCommand(machine.value, 'volume.backup.list', {}, {
      timeoutMs: 2 * 60 * 1000,
    })
    backups.value = Array.isArray(res) ? res : []
  } catch (err) {
    backupsError.value = err?.message || String(err)
  } finally {
    backupsLoading.value = false
  }
}

function openBackups() {
  backupsOpen.value = true
  loadBackups()
}

function closeBackups() {
  if (backupDeleting.value) return
  backupsOpen.value = false
  backupsError.value = ''
}

function restoreFromBackup(b) {
  backupsOpen.value = false
  importName.value = b.volume || ''
  importPath.value = b.path || b.file
  importError.value = ''
  importOpen.value = true
}

async function deleteBackup(b) {
  if (!machine.value || backupDeleting.value) return
  if (!window.confirm(t('volumes.deleteBackupConfirm', { file: b.file }))) return
  backupDeleting.value = b.file
  backupsError.value = ''
  try {
    await runCommand(machine.value, 'volume.backup.remove', { file: b.file })
    backups.value = backups.value.filter((item) => item.file !== b.file)
    opNotice.value = t('volumes.backupDeleted', { file: b.file })
  } catch (err) {
    backupsError.value = err?.message || String(err)
  } finally {
    backupDeleting.value = ''
  }
}

function closeImport() {
  if (importing.value) return
  importOpen.value = false
  importError.value = ''
}

async function submitImport() {
  if (!machine.value || importing.value) return
  const check = validateVolumeBackup({ volume: importName.value, path: importPath.value })
  if (!check.ok) {
    importError.value = libErrorText(check.error)
    return
  }
  importing.value = true
  importError.value = ''
  opError.value = ''
  const name = importName.value.trim()
  try {
    const res = await runCommand(
      machine.value,
      'volume.import',
      { volume: name, path: importPath.value.trim() },
      { timeoutMs: 30 * 60 * 1000 },
    )
    importOpen.value = false
    opNotice.value = t('volumes.importedNotice', { volume: res?.volume || name })
    await loadStorage()
  } catch (err) {
    importError.value = err?.message || String(err)
  } finally {
    importing.value = false
  }
}

async function loadVolumes() {
  if (!machine.value || loading.value) return
  loading.value = true
  loadError.value = ''
  try {
    const res = await runCommand(machine.value, 'volumes.list', undefined, {
      timeoutMs: 2 * 60 * 1000,
    })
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
    const res = await runCommand(machine.value, 'images.list', undefined, {
      timeoutMs: 2 * 60 * 1000,
    })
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

watch([resourceFilter, query, danglingOnly], () => {
  clearSelection()
})

watch(
  targetId,
  (id) => {
    if (!id) return
    if (!props.machineId) state.selectedId = id
    volumes.value = []
    images.value = []
    resourceTab.value = 'images'
    resourceFilter.value = 'all'
    query.value = ''
    sortKey.value = ''
    sortDir.value = 'asc'
    danglingOnly.value = false
    clearSelection()
    closeDialog()
    backupOpen.value = false
    importOpen.value = false
    backupsOpen.value = false
    scheduleOpen.value = false
    loadStorage()
  },
  { immediate: true },
)

function formatCreated(raw) {
  if (!raw) return '—'
  const date = new Date(raw)
  return Number.isNaN(date.getTime()) ? raw : date.toLocaleDateString(locale.value)
}

function formatImageCreated(ts) {
  if (!ts) return '—'
  const ms = Number(ts) < 1e12 ? Number(ts) * 1000 : Number(ts)
  const date = new Date(ms)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleDateString(locale.value)
}

function openDialog(volume) {
  browseVolume.value = volume
  username.value = ''
  password.value = ''
  dialogError.value = ''
  dialogOpen.value = true
}

function closeDialog() {
  if (starting.value) return
  dialogOpen.value = false
  password.value = ''
  dialogError.value = ''
}

async function submitBrowse() {
  if (!canSubmit.value || !machine.value) return
  const volume = browseVolume.value
  const check = validateBrowserAuth(username.value, password.value)
  if (!check.ok) {
    dialogError.value = libErrorText(check.error)
    return
  }
  const args = { volume }
  if (username.value.trim()) {
    args.username = username.value.trim()
    args.password = password.value
  }
  starting.value = true
  dialogError.value = ''
  // Open the tab synchronously on click so popup blockers allow it; navigate
  // it once the agent reports the assigned port.
  let popup = null
  try {
    popup = window.open('', '_blank')
  } catch {
    popup = null
  }
  try {
    const res = await runCommand(machine.value, 'volume.browse', args, {
      timeoutMs: 5 * 60 * 1000,
    })
    await Promise.all([
      refreshSnapshot(machine.value).catch(() => {}),
      loadStorage(),
    ])
    dialogOpen.value = false
    password.value = ''
    const url = browserUrl(host.value, res?.port)
    if (popup && !popup.closed) {
      if (url) {
        try {
          popup.opener = null
        } catch {
          // Cross-origin restrictions; navigation below still works.
        }
        popup.location.replace(url)
      } else {
        popup.close()
      }
    }
  } catch (err) {
    if (popup && !popup.closed) popup.close()
    dialogError.value = err?.message || String(err)
  } finally {
    starting.value = false
  }
}

async function stopBrowse(volume) {
  const res = await act('volume.browse.stop', { volume })
  if (!res) return
  opNotice.value = t('volumes.browserStopped', { volume })
  await loadStorage()
}

async function copyLink(browser) {
  const url = browserUrl(host.value, browser.port)
  if (!url) return
  if (await copyText(url)) {
    copied.value = browser.volume
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => (copied.value = ''), 1500)
  }
}

function onKeydown(event) {
  if (event.key !== 'Escape') return
  if (backupsOpen.value) closeBackups()
  else if (scheduleOpen.value) closeSchedule()
  else if (backupOpen.value) closeBackup()
  else if (importOpen.value) closeImport()
  else if (cleanupOpen.value) closeCleanup()
  else if (dialogOpen.value) closeDialog()
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  clearTimeout(copyTimer)
  clearTimeout(backupCopyTimer)
})
</script>

<template>
  <div class="node-tab vol-tab">
    <p v-if="!snapshot" class="empty-inline">
      {{ t('volumes.noLiveState') }}
    </p>

    <template v-else>
      <p v-if="opError" class="banner error-banner">{{ opError }}</p>
      <p v-if="opNotice" class="banner notice-banner">{{ opNotice }}</p>

      <section class="storage-panel" :aria-label="t('volumes.storageSummaryAria')">
        <article class="storage-cell">
          <div class="storage-cell-top">
            <span class="mv-eyebrow"><ImagesIcon :size="12" /> {{ t('volumes.images') }}</span>
            <span :class="['storage-unused-pill', { 'is-clear': !imageSummary.unusedCount }]">
              {{
                t('volumes.unusedSize', {
                  count: imageSummary.unusedCount,
                  size: formatBytes(imageSummary.unusedBytes),
                })
              }}
            </span>
          </div>
          <div class="storage-cell-main">
            <strong>{{ imageSummary.count }}</strong>
            <span>{{ t('volumes.imagesSizeUnit', { size: formatBytes(imageSummary.totalBytes) }) }}</span>
          </div>
          <div class="storage-meter" aria-hidden="true">
            <i :style="{ width: `${imageUnusedPercent}%` }" />
          </div>
          <div class="storage-cell-meta">
            {{
              t('volumes.imagesMeta', {
                used: imageSummary.usedCount,
                unused: imageSummary.unusedCount,
              })
            }}
          </div>
        </article>
        <article class="storage-cell">
          <div class="storage-cell-top">
            <span class="mv-eyebrow"><FolderOpen :size="12" /> {{ t('volumes.volumes') }}</span>
            <span :class="['storage-unused-pill', { 'is-clear': !volumeSummary.unusedCount }]">
              {{
                t('volumes.unusedSize', {
                  count: volumeSummary.unusedCount,
                  size: formatBytes(volumeSummary.unusedBytes),
                })
              }}
            </span>
          </div>
          <div class="storage-cell-main">
            <strong>{{ volumeSummary.count }}</strong>
            <span>{{ t('volumes.volumesSizeUnit', { size: formatBytes(volumeSummary.totalBytes) }) }}</span>
          </div>
          <div class="storage-meter" aria-hidden="true">
            <i :style="{ width: `${volumeUnusedPercent}%` }" />
          </div>
          <div class="storage-cell-meta">
            {{ t('volumes.volumesMetaInUse', { used: volumeSummary.usedCount }) }}
            <template v-if="sessions.length">
              · {{ t('volumes.activeBrowsersCount', { count: sessions.length }, sessions.length) }}
            </template>
            · {{ t('volumes.volumesMetaRemovable', { count: volumeSummary.unusedCount }) }}
          </div>
        </article>
      </section>

      <section class="mv-card storage-card" :aria-label="t('volumes.storageResourcesAria')">
        <div class="storage-card-top">
          <div class="storage-subtabs" role="tablist" :aria-label="t('volumes.resourceTypeAria')">
            <button
              type="button"
              role="tab"
              :aria-selected="resourceTab === 'images'"
              :class="['storage-subtab', { active: resourceTab === 'images' }]"
              @click="setResourceTab('images')"
            >
              {{ t('volumes.images') }} <span class="mv-seg-count">{{ images.length }}</span>
            </button>
            <button
              type="button"
              role="tab"
              :aria-selected="resourceTab === 'volumes'"
              :class="['storage-subtab', { active: resourceTab === 'volumes' }]"
              @click="setResourceTab('volumes')"
            >
              {{ t('volumes.volumes') }} <span class="mv-seg-count">{{ volumes.length }}</span>
            </button>
            <button
              type="button"
              role="tab"
              :aria-selected="resourceTab === 'browsers'"
              :class="['storage-subtab', { active: resourceTab === 'browsers' }]"
              @click="setResourceTab('browsers')"
            >
              {{ t('volumes.browsers') }} <span class="mv-seg-count">{{ sessions.length }}</span>
            </button>
          </div>
          <div class="storage-card-actions">
            <button
              type="button"
              class="ghost small"
              :disabled="activeLoading"
              @click="refreshActive"
            >
              <RefreshCw :size="11" :class="{ spin: activeLoading }" />
              {{ activeLoading ? t('volumes.refreshing') : t('volumes.refresh') }}
            </button>
            <button
              v-if="resourceTab === 'volumes'"
              type="button"
              class="ghost small"
              :disabled="backupsLoading"
              :title="t('volumes.browseBackupsTitle')"
              @click="openBackups"
            >
              <Archive :size="11" />
              {{ t('volumes.backups') }}
            </button>
            <button
              v-if="resourceTab === 'volumes'"
              type="button"
              class="ghost small"
              :disabled="!!busy || importing"
              :title="t('volumes.importTitle')"
              @click="openImport"
            >
              <Upload :size="11" />
              {{ t('volumes.import') }}
            </button>
            <button
              type="button"
              class="ghost small danger"
              :disabled="!purgeCount || !!busy"
              :title="purgeTitle"
              @click="requestPurge"
            >
              <LoaderCircle
                v-if="activePurgeCmd && busy === activePurgeCmd"
                :size="11"
                class="spin"
              />
              <Trash2 v-else :size="11" />
              <template v-if="resourceTab === 'browsers'">{{ t('volumes.purgeUnused') }}</template>
              <template v-else-if="selectedCount">
                {{ t('volumes.purgeSelectedCount', { count: selectedCount }) }}
              </template>
              <template v-else>{{ t('volumes.purgeUnusedCount', { count: purgeCount }) }}</template>
            </button>
          </div>
        </div>

        <div v-if="resourceTab !== 'browsers'" class="storage-filters">
          <div
            class="mv-seg mv-seg-mini"
            role="tablist"
            :aria-label="
              t('volumes.useFilterAria', {
                kind: resourceTab === 'images' ? t('volumes.imageNoun') : t('volumes.volumeNoun'),
              })
            "
          >
            <button
              type="button"
              role="tab"
              :aria-selected="resourceFilter === 'all'"
              :class="{ active: resourceFilter === 'all' }"
              @click="resourceFilter = 'all'"
            >
              {{ t('volumes.filterAll') }} <span class="mv-seg-count">{{ activeCounts.all }}</span>
            </button>
            <button
              type="button"
              role="tab"
              :aria-selected="resourceFilter === 'used'"
              :class="{ active: resourceFilter === 'used' }"
              @click="resourceFilter = 'used'"
            >
              {{ t('volumes.filterInUse') }} <span class="mv-seg-count">{{ activeCounts.used }}</span>
            </button>
            <button
              type="button"
              role="tab"
              :aria-selected="resourceFilter === 'unused'"
              :class="{ active: resourceFilter === 'unused' }"
              @click="resourceFilter = 'unused'"
            >
              {{ t('volumes.filterUnused') }} <span class="mv-seg-count">{{ activeCounts.unused }}</span>
            </button>
          </div>
          <div class="storage-filters-right">
            <button
              v-if="resourceTab === 'images'"
              type="button"
              class="chip storage-chip"
              :class="{ active: danglingOnly }"
              :aria-pressed="danglingOnly"
              :disabled="!danglingCount"
              :title="t('volumes.showDanglingTitle')"
              @click="danglingOnly = !danglingOnly"
            >
              {{ t('volumes.dangling') }} <span class="mv-seg-count">{{ danglingCount }}</span>
            </button>
            <label class="storage-search">
              <Search :size="11" />
              <input
                v-model="query"
                type="search"
                :placeholder="searchPlaceholder"
                :aria-label="searchPlaceholder"
              />
            </label>
          </div>
        </div>

        <template v-if="resourceTab === 'images'">
          <p v-if="imagesError" class="banner error-banner storage-banner">{{ imagesError }}</p>
          <div v-else-if="imagesLoading && !images.length" class="empty-inline storage-empty">
            {{ t('volumes.loadingImages') }}
          </div>
          <div v-else-if="!images.length" class="empty-inline storage-empty">
            {{ t('volumes.noImages') }}
          </div>
          <div v-else-if="!filteredResources.length" class="empty-inline storage-empty">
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
                      :checked="allFilteredSelected"
                      :indeterminate.prop="someFilteredSelected"
                      :disabled="!selectableResources.length"
                      :aria-label="t('volumes.selectAllImages')"
                      @change="toggleSelectAll"
                    />
                  </th>
                  <th>
                    <button
                      type="button"
                      class="storage-sort"
                      :class="{ active: sortKey === 'name' }"
                      @click="toggleSort('name')"
                    >
                      {{ t('volumes.colImage') }}
                      <ArrowUp v-if="sortKey === 'name' && sortDir === 'asc'" :size="10" />
                      <ArrowDown v-else-if="sortKey === 'name' && sortDir === 'desc'" :size="10" />
                      <ArrowUpDown v-else :size="10" class="storage-sort-idle" />
                    </button>
                  </th>
                  <th class="mv-num">
                    <button
                      type="button"
                      class="storage-sort"
                      :class="{ active: sortKey === 'size' }"
                      @click="toggleSort('size')"
                    >
                      {{ t('volumes.colSize') }}
                      <ArrowUp v-if="sortKey === 'size' && sortDir === 'asc'" :size="10" />
                      <ArrowDown v-else-if="sortKey === 'size' && sortDir === 'desc'" :size="10" />
                      <ArrowUpDown v-else :size="10" class="storage-sort-idle" />
                    </button>
                  </th>
                  <th>
                    <button
                      type="button"
                      class="storage-sort"
                      :class="{ active: sortKey === 'state' }"
                      @click="toggleSort('state')"
                    >
                      {{ t('volumes.colState') }}
                      <ArrowUp v-if="sortKey === 'state' && sortDir === 'asc'" :size="10" />
                      <ArrowDown v-else-if="sortKey === 'state' && sortDir === 'desc'" :size="10" />
                      <ArrowUpDown v-else :size="10" class="storage-sort-idle" />
                    </button>
                  </th>
                  <th>
                    <button
                      type="button"
                      class="storage-sort"
                      :class="{ active: sortKey === 'created' }"
                      @click="toggleSort('created')"
                    >
                      {{ t('volumes.colCreated') }}
                      <ArrowUp v-if="sortKey === 'created' && sortDir === 'asc'" :size="10" />
                      <ArrowDown v-else-if="sortKey === 'created' && sortDir === 'desc'" :size="10" />
                      <ArrowUpDown v-else :size="10" class="storage-sort-idle" />
                    </button>
                  </th>
                  <th class="mv-num">{{ t('volumes.colActions') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="img in sortedResources" :key="img.id" :class="{ 'is-selected': isSelected(img) }">
                  <td class="storage-check-col">
                    <input
                      v-if="isResourceRemovable(img, 'images')"
                      type="checkbox"
                      class="storage-check"
                      :checked="isSelected(img)"
                      :aria-label="t('volumes.selectImageAria', { name: imagePrimaryName(img) })"
                      @change="toggleSelect(img)"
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
                      {{ imageStateText(img) }}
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
                        @click="requestRemoveImage(img)"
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

        <template v-else-if="resourceTab === 'volumes'">
          <p v-if="loadError" class="banner error-banner storage-banner">{{ loadError }}</p>
          <div v-else-if="loading && !volumes.length" class="empty-inline storage-empty">
            {{ t('volumes.loadingVolumes') }}
          </div>
          <div v-else-if="!volumes.length" class="empty-inline storage-empty">
            {{ t('volumes.noVolumes') }}
          </div>
          <div v-else-if="!filteredResources.length" class="empty-inline storage-empty">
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
                      :checked="allFilteredSelected"
                      :indeterminate.prop="someFilteredSelected"
                      :disabled="!selectableResources.length"
                      :aria-label="t('volumes.selectAllVolumes')"
                      @change="toggleSelectAll"
                    />
                  </th>
                  <th>
                    <button
                      type="button"
                      class="storage-sort"
                      :class="{ active: sortKey === 'name' }"
                      @click="toggleSort('name')"
                    >
                      {{ t('volumes.colVolume') }}
                      <ArrowUp v-if="sortKey === 'name' && sortDir === 'asc'" :size="10" />
                      <ArrowDown v-else-if="sortKey === 'name' && sortDir === 'desc'" :size="10" />
                      <ArrowUpDown v-else :size="10" class="storage-sort-idle" />
                    </button>
                  </th>
                  <th class="mv-num">
                    <button
                      type="button"
                      class="storage-sort"
                      :class="{ active: sortKey === 'size' }"
                      @click="toggleSort('size')"
                    >
                      {{ t('volumes.colSize') }}
                      <ArrowUp v-if="sortKey === 'size' && sortDir === 'asc'" :size="10" />
                      <ArrowDown v-else-if="sortKey === 'size' && sortDir === 'desc'" :size="10" />
                      <ArrowUpDown v-else :size="10" class="storage-sort-idle" />
                    </button>
                  </th>
                  <th>
                    <button
                      type="button"
                      class="storage-sort"
                      :class="{ active: sortKey === 'state' }"
                      @click="toggleSort('state')"
                    >
                      {{ t('volumes.colState') }}
                      <ArrowUp v-if="sortKey === 'state' && sortDir === 'asc'" :size="10" />
                      <ArrowDown v-else-if="sortKey === 'state' && sortDir === 'desc'" :size="10" />
                      <ArrowUpDown v-else :size="10" class="storage-sort-idle" />
                    </button>
                  </th>
                  <th>
                    <button
                      type="button"
                      class="storage-sort"
                      :class="{ active: sortKey === 'created' }"
                      @click="toggleSort('created')"
                    >
                      {{ t('volumes.colCreated') }}
                      <ArrowUp v-if="sortKey === 'created' && sortDir === 'asc'" :size="10" />
                      <ArrowDown v-else-if="sortKey === 'created' && sortDir === 'desc'" :size="10" />
                      <ArrowUpDown v-else :size="10" class="storage-sort-idle" />
                    </button>
                  </th>
                  <th class="mv-num">{{ t('volumes.colActions') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="v in sortedResources" :key="v.name" :class="{ 'is-selected': isSelected(v) }">
                  <td class="storage-check-col">
                    <input
                      v-if="isResourceRemovable(v, 'volumes')"
                      type="checkbox"
                      class="storage-check"
                      :checked="isSelected(v)"
                      :aria-label="t('volumes.selectVolumeAria', { name: v.name })"
                      @change="toggleSelect(v)"
                    />
                    <span v-else class="storage-check-spacer" aria-hidden="true"></span>
                  </td>
                  <td class="storage-res-cell" :title="v.name">
                    <div class="storage-res-name">{{ v.name }}</div>
                    <div v-if="v.driver || scheduleFor(v.name)" class="storage-res-sub">
                      <template v-if="v.driver">{{ t('volumes.driverLabel', { driver: v.driver }) }}</template>
                      <template v-if="v.driver && scheduleFor(v.name)"> · </template>
                      <template v-if="scheduleFor(v.name)">
                        {{ scheduleSummary(scheduleFor(v.name)) }}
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
                          @click="stopBrowse(v.name)"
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
                        @click="openDialog(v.name)"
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
                            ? t('volumes.scheduledTitle', { summary: scheduleSummary(scheduleFor(v.name)) })
                            : t('volumes.scheduleTitle')
                        "
                        @click="openSchedule(v)"
                      >
                        <CalendarClock :size="11" />
                        {{ t('volumes.schedule') }}
                      </button>
                      <button
                        type="button"
                        class="ghost small"
                        :disabled="!!busy || !!backingUp"
                        :title="t('volumes.exportTitle')"
                        @click="exportVolume(v)"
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
                        @click="requestRemoveVolume(v)"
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

        <template v-else>
          <div v-if="!sessions.length" class="empty-inline storage-empty">
            {{ t('volumes.noSessions') }}
          </div>
          <div v-else class="vol-session-grid storage-browser-grid">
            <article v-for="b in sessions" :key="b.volume" class="vol-session">
              <div class="vol-session-info">
                <strong class="mono" :title="b.volume">{{ b.volume }}</strong>
                <div class="vol-session-meta">
                  <span :class="['vol-badge', b.auth ? 'is-auth' : 'is-open']">
                    <Lock v-if="b.auth" :size="10" />
                    <Unlock v-else :size="10" />
                    {{ browserAuthText(b) }}
                  </span>
                  <span class="muted tiny">{{ host }}:{{ b.port }}</span>
                </div>
              </div>
              <div class="vol-session-actions">
                <a
                  v-if="browserUrl(host, b.port)"
                  class="primary small"
                  :href="browserUrl(host, b.port)"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  <ExternalLink :size="11" />
                  {{ t('volumes.open') }}
                </a>
                <button
                  type="button"
                  class="icon-btn"
                  :title="t('volumes.copyLink')"
                  :aria-label="t('volumes.copyLinkForAria', { volume: b.volume })"
                  @click="copyLink(b)"
                >
                  <Check v-if="copied === b.volume" :size="12" />
                  <Copy v-else :size="12" />
                </button>
                <button
                  type="button"
                  class="ghost small danger"
                  :disabled="busy === 'volume.browse.stop'"
                  @click="stopBrowse(b.volume)"
                >
                  <LoaderCircle
                    v-if="busy === 'volume.browse.stop'"
                    :size="11"
                    class="spin"
                  />
                  {{ t('volumes.stop') }}
                </button>
              </div>
            </article>
          </div>
        </template>

        <div class="storage-card-foot">
          <ShieldCheck :size="11" />
          <span>{{ footNote }}</span>
        </div>
      </section>
    </template>

    <div v-if="dialogOpen" class="modal-backdrop" @click.self="closeDialog">
      <div
        class="modal vol-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="vol-modal-title"
      >
        <div class="modal-head">
          <div class="modal-title">
            <div class="tile"><FolderOpen :size="17" /></div>
            <div>
              <h2 id="vol-modal-title">{{ t('volumes.browseDialogTitle', { volume: browseVolume }) }}</h2>
              <p class="muted tiny">
                {{ t('volumes.browseDialogDesc') }}
              </p>
            </div>
          </div>
          <button
            type="button"
            class="icon-btn"
            :aria-label="t('volumes.close')"
            @click="closeDialog"
          >
            <X :size="14" />
          </button>
        </div>

        <div class="vol-auth-grid">
          <label class="field">
            <span>{{ t('volumes.usernameOptional') }}</span>
            <input
              v-model="username"
              type="text"
              autocomplete="off"
              spellcheck="false"
              :placeholder="t('volumes.leaveBlankNoSignIn')"
            />
          </label>
          <label class="field">
            <span>{{ t('volumes.passwordOptional') }}</span>
            <input
              v-model="password"
              type="password"
              autocomplete="new-password"
              :placeholder="t('volumes.leaveBlankNoSignIn')"
            />
          </label>
        </div>

        <p v-if="authCheck.error && (username || password)" class="error">
          {{ libErrorText(authCheck.error) }}
        </p>
        <p v-else-if="!username.trim() && !password" class="vol-warn">
          <TriangleAlert :size="12" />
          <span>
            {{ t('volumes.noSignInWarning') }}
          </span>
        </p>
        <p v-if="dialogError" class="banner error-banner">{{ dialogError }}</p>

        <div class="modal-actions">
          <button type="button" class="ghost small" :disabled="starting" @click="closeDialog">
            {{ t('volumes.cancel') }}
          </button>
          <button type="button" class="primary small" :disabled="!canSubmit" @click="submitBrowse">
            <LoaderCircle v-if="starting" :size="11" class="spin" />
            {{ starting ? t('volumes.starting') : t('volumes.startBrowsing') }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="cleanupOpen && cleanupTarget" class="modal-backdrop" @click.self="closeCleanup">
      <div
        class="modal cleanup-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="cleanup-modal-title"
      >
        <div class="modal-head">
          <div class="modal-title">
            <div class="tile"><Trash2 :size="17" /></div>
            <div>
              <h2 id="cleanup-modal-title">
                <template v-if="!cleanupTarget.bulk">
                  {{
                    cleanupTarget.kind === 'image'
                      ? t('volumes.removeImageHeading')
                      : t('volumes.removeVolumeHeading')
                  }}
                </template>
                <template v-else-if="cleanupTarget.selected">
                  {{
                    t(
                      cleanupTarget.kind === 'image'
                        ? 'volumes.purgeSelectedHeadingImages'
                        : 'volumes.purgeSelectedHeadingVolumes',
                      { count: cleanupTarget.items.length },
                      cleanupTarget.items.length,
                    )
                  }}
                </template>
                <template v-else>
                  {{
                    t(
                      cleanupTarget.kind === 'image'
                        ? 'volumes.purgeUnusedHeadingImages'
                        : 'volumes.purgeUnusedHeadingVolumes',
                      { count: cleanupTarget.items.length },
                      cleanupTarget.items.length,
                    )
                  }}
                </template>
              </h2>
              <p class="muted tiny">
                <template v-if="!cleanupTarget.bulk">{{ t('volumes.cannotUndo') }}</template>
                <template v-else-if="cleanupTarget.selected">{{ t('volumes.onlySelectedRemoved') }}</template>
                <template v-else>{{ t('volumes.onlyUnusedRemoved') }}</template>
              </p>
            </div>
          </div>
          <button
            type="button"
            class="icon-btn"
            :aria-label="t('volumes.close')"
            @click="closeCleanup"
          >
            <X :size="14" />
          </button>
        </div>

        <div class="cleanup-list">
          <div v-for="(item, index) in cleanupTarget.items" :key="index" class="cleanup-item">
            <span class="mono" :title="item.name">{{ item.name }}</span>
            <span class="muted">{{ item.size }}</span>
          </div>
        </div>

        <div class="cleanup-total">
          <span>
            {{
              t(
                cleanupTarget.kind === 'image'
                  ? 'volumes.imageCount'
                  : 'volumes.volumeCount',
                { count: cleanupTarget.items.length },
                cleanupTarget.items.length,
              )
            }}
          </span>
          <strong>{{ formatBytes(cleanupTarget.totalBytes) }}</strong>
        </div>

        <p class="vol-warn">
          <TriangleAlert :size="12" />
          <span>{{ t(cleanupTarget.warningKey) }}</span>
        </p>

        <div class="modal-actions">
          <button
            type="button"
            class="ghost small"
            :disabled="busy === cleanupTarget.cmd"
            @click="closeCleanup"
          >
            {{ t('volumes.cancel') }}
          </button>
          <button
            type="button"
            class="ghost small danger"
            :disabled="busy === cleanupTarget.cmd"
            @click="confirmCleanup"
          >
            <LoaderCircle v-if="busy === cleanupTarget.cmd" :size="11" class="spin" />
            <Trash2 v-else :size="11" />
            {{
              cleanupTarget.bulk
                ? t('volumes.purgeCountButton', { count: cleanupTarget.items.length })
                : t('volumes.remove')
            }}
          </button>
        </div>
      </div>
    </div>



    <div v-if="backupsOpen" class="modal-backdrop" @click.self="closeBackups">
      <div
        class="modal vol-modal backup-history-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="backups-modal-title"
      >
        <div class="modal-head">
          <div class="modal-title">
            <div class="tile"><Archive :size="17" /></div>
            <div>
              <h2 id="backups-modal-title">{{ t('volumes.backupsModalTitle') }}</h2>
              <p class="muted tiny">
                {{ t('volumes.archivesIn') }}
                <code class="inline-code">/data/backups/volumes</code>
              </p>
            </div>
          </div>
          <div class="backup-history-head-actions">
            <button
              type="button"
              class="ghost small"
              :disabled="backupsLoading"
              :title="t('volumes.refreshBackups')"
              @click="loadBackups"
            >
              <RefreshCw :size="11" :class="{ spin: backupsLoading }" />
            </button>
            <button
              type="button"
              class="icon-btn"
              :aria-label="t('volumes.close')"
              @click="closeBackups"
            >
              <X :size="14" />
            </button>
          </div>
        </div>
        <p v-if="backupsError" class="banner error-banner">{{ backupsError }}</p>
        <div v-if="backupsLoading && !backups.length" class="empty-inline backup-history-empty">
          <LoaderCircle :size="12" class="spin" />
          {{ t('volumes.loadingBackups') }}
        </div>
        <div v-else-if="!backups.length" class="empty-inline backup-history-empty">
          {{ t('volumes.noBackups') }}
        </div>
        <div v-else class="backup-history-list">
          <div v-for="b in backups" :key="b.file" class="backup-history-item">
            <div class="backup-history-info">
              <strong class="mono" :title="b.file">{{ b.file }}</strong>
              <span class="muted tiny">
                {{ b.volume || t('volumes.unassigned') }} · {{ formatBytes(b.bytes) }} ·
                {{ formatScheduleTime(b.created_at) }}
              </span>
            </div>
            <div class="backup-history-actions">
              <button
                type="button"
                class="ghost small"
                :title="t('volumes.restoreBackupTitle')"
                @click="restoreFromBackup(b)"
              >
                <Upload :size="11" />
                {{ t('volumes.restore') }}
              </button>
              <button
                type="button"
                class="ghost small danger"
                :disabled="!!backupDeleting"
                :title="t('volumes.deleteBackupTitle')"
                @click="deleteBackup(b)"
              >
                <LoaderCircle v-if="backupDeleting === b.file" :size="11" class="spin" />
                <Trash2 v-else :size="11" />
                {{ t('volumes.delete') }}
              </button>
            </div>
          </div>
        </div>
        <div class="modal-actions">
          <button type="button" class="primary small" @click="closeBackups">{{ t('volumes.done') }}</button>
        </div>
      </div>
    </div>

    <div v-if="scheduleOpen" class="modal-backdrop" @click.self="closeSchedule">
      <div
        class="modal vol-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="schedule-modal-title"
      >
        <div class="modal-head">
          <div class="modal-title">
            <div class="tile"><CalendarClock :size="17" /></div>
            <div>
              <h2 id="schedule-modal-title">{{ t('volumes.scheduleModalTitle') }}</h2>
              <p class="muted tiny">{{ scheduleVolume }}</p>
            </div>
          </div>
          <button
            type="button"
            class="icon-btn"
            :aria-label="t('volumes.close')"
            @click="closeSchedule"
          >
            <X :size="14" />
          </button>
        </div>

        <div v-if="scheduleFor(scheduleVolume)" class="schedule-status">
          <span>{{ scheduleSummary(scheduleFor(scheduleVolume)) }}</span>
          <span v-if="scheduleFor(scheduleVolume).last_run_at">
            {{ t('volumes.scheduleLastRun', { time: formatScheduleTime(scheduleFor(scheduleVolume).last_run_at) }) }}
          </span>
          <span v-if="scheduleFor(scheduleVolume).next_run_at">
            {{ t('volumes.scheduleNextRun', { time: formatScheduleTime(scheduleFor(scheduleVolume).next_run_at) }) }}
          </span>
          <span
            v-if="scheduleFor(scheduleVolume).last_error"
            class="schedule-error"
          >
            {{ scheduleFor(scheduleVolume).last_error }}
          </span>
        </div>

        <div class="vol-auth-grid schedule-grid">
          <label class="field">
            <span>{{ t('volumes.scheduleEvery') }}</span>
            <input
              v-model.number="scheduleInterval"
              type="number"
              min="1"
              max="720"
              step="1"
              inputmode="numeric"
            />
          </label>
          <label class="field">
            <span>{{ t('volumes.scheduleKeep') }}</span>
            <input
              v-model.number="scheduleRetention"
              type="number"
              min="1"
              max="100"
              step="1"
              inputmode="numeric"
            />
          </label>
        </div>
        <p class="muted tiny">
          <i18n-t keypath="volumes.scheduleDesc">
            <template #path><code class="inline-code">/data/backups/volumes</code></template>
          </i18n-t>
        </p>
        <p class="muted tiny schedule-retention-preview">
          <template v-if="scheduleBackupsLoading">{{ t('volumes.scheduleChecking') }}</template>
          <template v-else>
            {{
              t(
                'volumes.schedulePreview',
                {
                  existing: scheduleRetentionPreview.existing,
                  keep: scheduleRetentionPreview.keep,
                },
                scheduleRetentionPreview.existing,
              )
            }}
            <template v-if="scheduleRetentionPreview.prune">
              · {{
                t(
                  'volumes.schedulePreviewPrune',
                  { count: scheduleRetentionPreview.prune },
                  scheduleRetentionPreview.prune,
                )
              }}
            </template>
          </template>
        </p>
        <p v-if="scheduleError" class="banner error-banner">{{ scheduleError }}</p>
        <div class="modal-actions">
          <button
            v-if="scheduleFor(scheduleVolume)"
            type="button"
            class="ghost small danger"
            :disabled="savingSchedule || runBackupBusy"
            @click="disableSchedule"
          >
            {{ t('volumes.scheduleDisable') }}
          </button>
          <button
            v-if="scheduleFor(scheduleVolume)"
            type="button"
            class="ghost small"
            :disabled="savingSchedule || runBackupBusy"
            :title="t('volumes.scheduleRunTitle')"
            @click="runBackupNow"
          >
            <LoaderCircle v-if="runBackupBusy" :size="11" class="spin" />
            <Download v-else :size="11" />
            {{ runBackupBusy ? t('volumes.scheduleBackingUp') : t('volumes.scheduleRunNow') }}
          </button>
          <span class="schedule-spacer" />
          <button type="button" class="ghost small" :disabled="savingSchedule" @click="closeSchedule">
            {{ t('volumes.cancel') }}
          </button>
          <button type="button" class="primary small" :disabled="savingSchedule" @click="submitSchedule">
            <LoaderCircle v-if="savingSchedule" :size="11" class="spin" />
            <CalendarClock v-else :size="11" />
            {{ savingSchedule ? t('volumes.scheduleSaving') : t('volumes.scheduleSave') }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="backupOpen && backupResult" class="modal-backdrop" @click.self="closeBackup">
      <div
        class="modal vol-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="backup-modal-title"
      >
        <div class="modal-head">
          <div class="modal-title">
            <div class="tile"><Download :size="17" /></div>
            <div>
              <h2 id="backup-modal-title">{{ t('volumes.backupExportedTitle') }}</h2>
              <p class="muted tiny">{{ backupResult.volume }} · {{ formatBytes(backupResult.bytes) }}</p>
            </div>
          </div>
          <button
            type="button"
            class="icon-btn"
            :aria-label="t('volumes.close')"
            @click="closeBackup"
          >
            <X :size="14" />
          </button>
        </div>
        <div class="backup-meta">
          <span>{{ t('volumes.backupExportedDesc') }}</span>
        </div>
        <div class="backup-path">
          <input
            readonly
            class="mono"
            :value="backupResult.path"
            :aria-label="t('volumes.backupPathLabel')"
            @focus="$event.target.select()"
          />
          <button
            type="button"
            class="ghost small"
            :title="t('volumes.copyBackupPath')"
            @click="copyBackupPath"
          >
            <Check v-if="backupCopied" :size="11" />
            <Copy v-else :size="11" />
            {{ backupCopied ? t('volumes.copied') : t('volumes.copy') }}
          </button>
        </div>
        <div class="modal-actions">
          <button type="button" class="primary small" @click="closeBackup">
            {{ t('volumes.done') }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="importOpen" class="modal-backdrop" @click.self="closeImport">
      <div
        class="modal vol-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="import-modal-title"
      >
        <div class="modal-head">
          <div class="modal-title">
            <div class="tile"><Upload :size="17" /></div>
            <div>
              <h2 id="import-modal-title">{{ t('volumes.importModalTitle') }}</h2>
              <p class="muted tiny">
                {{ t('volumes.importModalDesc') }}
              </p>
            </div>
          </div>
          <button
            type="button"
            class="icon-btn"
            :aria-label="t('volumes.close')"
            @click="closeImport"
          >
            <X :size="14" />
          </button>
        </div>
        <label class="field">
          <span>{{ t('volumes.importTargetVolume') }}</span>
          <input
            v-model="importName"
            type="text"
            class="mono"
            :placeholder="t('volumes.importTargetPlaceholder')"
            autocomplete="off"
            spellcheck="false"
          />
        </label>
        <label class="field">
          <span>{{ t('volumes.importPathLabel') }}</span>
          <input
            v-model="importPath"
            type="text"
            class="mono"
            :placeholder="t('volumes.importPathPlaceholder')"
            autocomplete="off"
            spellcheck="false"
          />
        </label>
        <p class="muted tiny">
          <i18n-t keypath="volumes.importPathHint">
            <template #path><code class="inline-code">/data/backups/volumes</code></template>
          </i18n-t>
        </p>
        <p v-if="importError" class="banner error-banner">{{ importError }}</p>
        <p class="vol-warn">
          <TriangleAlert :size="12" />
          <span>{{ t('volumes.importWarning') }}</span>
        </p>
        <div class="modal-actions">
          <button type="button" class="ghost small" :disabled="importing" @click="closeImport">
            {{ t('volumes.cancel') }}
          </button>
          <button type="button" class="primary small" :disabled="importing" @click="submitImport">
            <LoaderCircle v-if="importing" :size="11" class="spin" />
            <Upload v-else :size="11" />
            {{ importing ? t('volumes.importing') : t('volumes.importRestore') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
