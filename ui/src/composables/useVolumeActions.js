import { ref } from 'vue'
import { formatBytes } from '../lib/machineMetrics.js'
import { imagePrimaryName } from '../lib/storage.js'
import { browserUrl, validateBrowserAuth } from '../lib/volumes.js'
import { libErrorText, purgeNoticeText } from '../lib/volumeErrors.js'
import { refreshSnapshot, runCommand } from './useDashboard.js'

export function useVolumeActions({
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
}) {
  const cleanupOpen = ref(false)
  const cleanupTarget = ref(null)

  const dialogOpen = ref(false)
  const browseVolume = ref('')
  const username = ref('')
  const password = ref('')
  const starting = ref(false)
  const dialogError = ref('')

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
        items: items.map((img) => ({ name: imagePrimaryName(img), size: formatBytes(img.size_bytes) })),
      })
    } else if (resourceTab.value === 'volumes') {
      openCleanup({
        cmd: 'volumes.purge',
        args: selected ? { names: items.map((v) => v.name) } : undefined,
        kind: 'volume',
        bulk: true,
        selected,
        totalBytes: items.reduce((sum, v) => sum + (v.size_known ? Number(v.size_bytes) || 0 : 0), 0),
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
      items: [{
        name: v.name,
        size: v.size_known ? formatBytes(v.size_bytes) : t('volumes.unknownSize'),
      }],
    })
  }

  async function confirmCleanup() {
    const target = cleanupTarget.value
    if (!target || busy.value) return
    const res = await act(target.cmd, target.args)
    cleanupOpen.value = false
    cleanupTarget.value = null
    if (!res) return
    if (!res.errors?.length) clearSelection()
    await loadStorage()
    opNotice.value = purgeNoticeText(t, res, target.kind)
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
    if (!browseVolume.value || starting.value || !machine.value) return
    const check = validateBrowserAuth(username.value, password.value)
    if (!check.ok) {
      dialogError.value = libErrorText(t, check.error)
      return
    }
    const args = { volume: browseVolume.value }
    if (username.value.trim()) {
      args.username = username.value.trim()
      args.password = password.value
    }
    starting.value = true
    dialogError.value = ''
    let popup = null
    try {
      popup = window.open('', '_blank')
    } catch {
      popup = null
    }
    try {
      const res = await runCommand(machine.value, 'volume.browse', args, { timeoutMs: 5 * 60 * 1000 })
      await Promise.all([refreshSnapshot(machine.value).catch(() => {}), loadStorage()])
      dialogOpen.value = false
      password.value = ''
      const url = browserUrl(host.value, res?.port)
      if (popup && !popup.closed) {
        if (url) {
          try {
            popup.opener = null
          } catch {
            // Cross-origin restriction; navigation below still works.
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

  return {
    cleanupOpen,
    cleanupTarget,
    dialogOpen,
    browseVolume,
    username,
    password,
    starting,
    dialogError,
    closeCleanup,
    requestPurge,
    requestRemoveImage,
    requestRemoveVolume,
    confirmCleanup,
    openDialog,
    closeDialog,
    submitBrowse,
    stopBrowse,
  }
}
