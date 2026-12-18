import { onBeforeUnmount, ref } from 'vue'
import { copyText } from '../lib/clipboard.js'
import { formatBytes } from '../lib/machineMetrics.js'
import { validateBackupSchedule, validateVolumeBackup } from '../lib/volumes.js'
import { libErrorText } from '../lib/volumeErrors.js'
import { refreshSnapshot, runCommand } from './useDashboard.js'

export function useVolumeBackups({ machine, opError, opNotice, loadStorage, t }) {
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
  const savingSchedule = ref(false)

  function resetBackupModals() {
    backupOpen.value = false
    importOpen.value = false
    backupsOpen.value = false
    scheduleOpen.value = false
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
      opNotice.value = t('volumes.exportedNotice', { volume: v.name, size: formatBytes(res.bytes) })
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

  function openSchedule(v, existing) {
    scheduleVolume.value = v.name
    scheduleInterval.value = existing?.interval_hours || 24
    scheduleRetention.value = existing?.retention || 7
    scheduleError.value = ''
    scheduleOpen.value = true
    loadScheduleBackups(v.name)
  }

  function closeSchedule() {
    if (savingSchedule.value || runBackupBusy.value) return
    scheduleOpen.value = false
    scheduleError.value = ''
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

  async function submitSchedule() {
    if (!machine.value || savingSchedule.value) return
    const check = validateBackupSchedule({
      interval_hours: scheduleInterval.value,
      retention: scheduleRetention.value,
    })
    if (!check.ok) {
      scheduleError.value = libErrorText(t, check.error)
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
      await runCommand(machine.value, 'volume.backup.schedule', { volume: name, enabled: false })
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

  function closeImport() {
    if (importing.value) return
    importOpen.value = false
    importError.value = ''
  }

  async function submitImport() {
    if (!machine.value || importing.value) return
    const check = validateVolumeBackup({ volume: importName.value, path: importPath.value })
    if (!check.ok) {
      importError.value = libErrorText(t, check.error)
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

  onBeforeUnmount(() => clearTimeout(backupCopyTimer))

  return {
    backingUp,
    backupOpen,
    backupResult,
    backupCopied,
    importOpen,
    importName,
    importPath,
    importError,
    importing,
    backupsOpen,
    backups,
    backupsLoading,
    backupsError,
    backupDeleting,
    scheduleOpen,
    scheduleVolume,
    scheduleInterval,
    scheduleRetention,
    scheduleError,
    scheduleBackups,
    scheduleBackupsLoading,
    runBackupBusy,
    savingSchedule,
    resetBackupModals,
    exportVolume,
    closeBackup,
    copyBackupPath,
    openSchedule,
    closeSchedule,
    runBackupNow,
    submitSchedule,
    disableSchedule,
    openImport,
    closeImport,
    submitImport,
    loadBackups,
    openBackups,
    closeBackups,
    restoreFromBackup,
    deleteBackup,
  }
}
