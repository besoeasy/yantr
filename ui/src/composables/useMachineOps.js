import { onBeforeUnmount, onMounted, ref } from 'vue'
import { refreshSnapshot, runCommand, snapshotFor } from './useDashboard.js'

// While a machine page is open the panel asks for fresh state on this cadence
// instead of the node publishing one every few seconds. Slow enough to stay
// cheap over the relay, fast enough that vitals feel live.
const AUTO_REFRESH_MS = 15000
const AUTO_REFRESH_TIMEOUT_MS = 10000

const autoInFlightKeys = new Set()

// Shared command, modal and feedback state for machine and stack pages.
export function useMachineOps(getMachine, options = {}) {
  const autoRefresh = options.autoRefresh !== false
  const busy = ref('')
  const error = ref('')
  const notice = ref('')

  const logsOpen = ref(false)
  const logsTitle = ref('')
  const logsText = ref('')
  const logsLoading = ref(false)
  const logsRefreshing = ref(false)
  const logsError = ref('')
  const logsLive = ref(true)
  const logsTimestamps = ref(false)
  let logsTarget = null
  let logsTimer = null
  let logsInFlight = false
  let logsQueued = false
  let logsRequestSeq = 0
  const LOG_REFRESH_MS = 2000

  // Silent background refresh for the page that owns this composable: no busy
  // indicator, no error banner, no overlapping requests, nothing while the tab
  // is hidden.
  let autoTimer = null

  async function autoRefreshTick() {
    if (busy.value) return
    if (typeof document !== 'undefined' && document.visibilityState !== 'visible') return
    const machine = getMachine()
    if (!machine?.publicKey) return
    if (autoInFlightKeys.has(machine.publicKey)) return
    const snap = snapshotFor(machine)
    if (snap?.receivedAt && Date.now() - snap.receivedAt < AUTO_REFRESH_MS) return
    autoInFlightKeys.add(machine.publicKey)
    try {
      await refreshSnapshot(machine, { timeoutMs: AUTO_REFRESH_TIMEOUT_MS })
    } catch {
      // A missed refresh is not something the user needs to see.
    } finally {
      autoInFlightKeys.delete(machine.publicKey)
    }
  }

  function onAutoVisibility() {
    if (document.visibilityState === 'visible') autoRefreshTick()
  }

  onMounted(() => {
    if (!autoRefresh) return
    autoTimer = setInterval(autoRefreshTick, AUTO_REFRESH_MS)
    document.addEventListener('visibilitychange', onAutoVisibility)
    autoRefreshTick()
  })

  onBeforeUnmount(() => {
    if (autoTimer) clearInterval(autoTimer)
    autoTimer = null
    document.removeEventListener('visibilitychange', onAutoVisibility)
  })

  function resetMessages() {
    error.value = ''
    notice.value = ''
  }

  function stopLogsTimer() {
    if (logsTimer) {
      clearInterval(logsTimer)
      logsTimer = null
    }
    logsRequestSeq++
    logsTarget = null
    logsInFlight = false
    logsQueued = false
    logsRefreshing.value = false
  }

  function closeLogs() {
    logsOpen.value = false
    stopLogsTimer()
  }

  function closeTransientModals() {
    closeLogs()
  }

  function resetTransient() {
    resetMessages()
    closeTransientModals()
  }

  async function act(cmd, args, opts) {
    const machine = getMachine()
    if (!machine) return null
    busy.value = cmd
    error.value = ''
    notice.value = ''
    try {
      const result = await runCommand(machine, cmd, args, opts)
      try {
        await refreshSnapshot(machine)
      } catch {
        // State refresh is best effort; the action itself succeeded.
      }
      return result
    } catch (err) {
      error.value = err?.message || String(err)
      return null
    } finally {
      busy.value = ''
    }
  }

  async function refresh() {
    const machine = getMachine()
    if (!machine) return
    busy.value = 'refresh'
    error.value = ''
    notice.value = ''
    try {
      await refreshSnapshot(machine)
    } catch (err) {
      error.value = err?.message || String(err)
    } finally {
      busy.value = ''
    }
  }

  async function containerAction(c, action) {
    if (action === 'container.remove' && !window.confirm(`Remove container ${c.name}?`)) {
      return null
    }
    const res = await act(action, { id: c.id })
    if (res) notice.value = `${c.name}: ${action.split('.')[1]} done`
    return res
  }

  async function stackAction(stack, action) {
    if (
      action === 'stack.delete' &&
      !window.confirm(`Delete stack ${stack.metadata.name}? Its containers and files are removed.`)
    ) {
      return null
    }
    const res = await act(action, { id: stack.id })
    if (res) notice.value = `${stack.metadata.name}: ${action.split('.')[1]} done`
    return res
  }

  async function fetchLogs(c, showLoading) {
    const machine = getMachine()
    if (!machine || !c) return
    if (logsInFlight) {
      logsQueued = true
      return
    }
    logsInFlight = true
    const seq = ++logsRequestSeq
    if (showLoading) logsLoading.value = true
    else logsRefreshing.value = true
    try {
      const res = await runCommand(machine, 'container.logs', {
        id: c.id,
        tail: 300,
        timestamps: logsTimestamps.value,
      })
      if (seq !== logsRequestSeq || logsTarget !== c) return
      logsText.value = res?.logs || '(no output)'
      logsError.value = ''
    } catch (err) {
      if (seq !== logsRequestSeq || logsTarget !== c) return
      logsError.value = err?.message || String(err)
      if (showLoading) logsText.value = ''
    } finally {
      if (seq === logsRequestSeq) {
        logsInFlight = false
        logsLoading.value = false
        logsRefreshing.value = false
        if (logsQueued && logsOpen.value && logsTarget) {
          logsQueued = false
          fetchLogs(logsTarget, false)
        }
      }
    }
  }

  function scheduleLogsRefresh() {
    if (logsTimer) clearInterval(logsTimer)
    logsTimer = setInterval(() => {
      if (!logsOpen.value || !logsLive.value || !logsTarget) return
      fetchLogs(logsTarget, false)
    }, LOG_REFRESH_MS)
  }

  async function openLogs(c) {
    const machine = getMachine()
    if (!machine) return
    stopLogsTimer()
    logsTarget = c
    logsOpen.value = true
    logsTitle.value = c.name
    logsText.value = ''
    logsError.value = ''
    logsLoading.value = true
    logsLive.value = true
    await fetchLogs(c, true)
    if (logsOpen.value && logsTarget === c) scheduleLogsRefresh()
  }

  function refreshLogs() {
    if (logsTarget) return fetchLogs(logsTarget, false)
  }

  function toggleLogsLive() {
    logsLive.value = !logsLive.value
    if (logsLive.value && logsTarget) fetchLogs(logsTarget, false)
  }

  function toggleLogsTimestamps() {
    logsTimestamps.value = !logsTimestamps.value
    if (logsTarget) return fetchLogs(logsTarget, false)
  }

  return {
    busy,
    error,
    notice,
    logsOpen,
    logsTitle,
    logsText,
    logsLoading,
    logsRefreshing,
    logsError,
    logsLive,
    logsTimestamps,
    resetMessages,
    resetTransient,
    closeTransientModals,
    act,
    refresh,
    containerAction,
    stackAction,
    openLogs,
    closeLogs,
    refreshLogs,
    toggleLogsLive,
    toggleLogsTimestamps,
  }
}
