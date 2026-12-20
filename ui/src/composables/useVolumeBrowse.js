import { ref } from 'vue'
import { validateBrowserAuth } from '../lib/volumes.js'
import { libErrorText } from '../lib/volumeErrors.js'
import { refreshSnapshot, runCommand } from './useDashboard.js'

export function useVolumeBrowse({ machine, container, busy, act, notice, error, t }) {
  const dialogOpen = ref(false)
  const browseVolume = ref('')
  const username = ref('')
  const password = ref('')
  const starting = ref(false)
  const dialogError = ref('')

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
    const parent = container?.value || null
    if (parent?.id) args.container_id = parent.id
    if (parent?.name) args.container_name = parent.name
    if (username.value.trim()) {
      args.username = username.value.trim()
      args.password = password.value
    }
    starting.value = true
    dialogError.value = ''
    try {
      await runCommand(machine.value, 'volume.browse', args, { timeoutMs: 5 * 60 * 1000 })
      await refreshSnapshot(machine.value).catch(() => {})
      dialogOpen.value = false
      password.value = ''
    } catch (err) {
      dialogError.value = err?.message || String(err)
    } finally {
      starting.value = false
    }
  }

  async function stopBrowse(volume) {
    if (!volume || busy.value) return
    const res = await act('volume.browse.stop', { volume })
    if (!res) return
    if (error) error.value = ''
    if (notice) notice.value = t('volumes.browserStopped', { volume })
  }

  return {
    dialogOpen,
    browseVolume,
    username,
    password,
    starting,
    dialogError,
    openDialog,
    closeDialog,
    submitBrowse,
    stopBrowse,
  }
}
