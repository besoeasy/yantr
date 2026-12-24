// Cross-tab coordination for the dashboard: one visible tab holds the Web Lock
// and polls the relay, while other tabs receive state deltas over a
// BroadcastChannel. When the leader is hidden or closed the lock releases and
// the next visible tab takes over automatically.
const CHANNEL_NAME = 'yantr-panel-sync'
const LOCK_NAME = 'yantr-panel-poll-leader'

export function tabSyncSupported() {
  return (
    typeof BroadcastChannel !== 'undefined' &&
    typeof navigator !== 'undefined' &&
    !!navigator.locks &&
    typeof navigator.locks.request === 'function'
  )
}

export function createTabSync({ onMessage, onLeaderChange } = {}) {
  const id =
    typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
      ? crypto.randomUUID()
      : `tab-${Math.random().toString(36).slice(2)}`
  let channel = null
  let releaseLock = null
  let generation = 0
  let enabled = false
  let leader = false

  function setLeader(next) {
    if (leader === next) return
    leader = next
    onLeaderChange?.(next)
  }

  function post(message) {
    if (!channel) return
    try {
      channel.postMessage({ ...message, from: id })
    } catch {
      // A closed channel or uncloneable payload must not break polling.
    }
  }

  function handleMessage(event) {
    const data = event?.data
    if (!data || typeof data !== 'object' || data.from === id) return
    onMessage?.(data)
  }

  function acquire(gen) {
    try {
      navigator.locks
        .request(LOCK_NAME, { mode: 'exclusive' }, () => {
          if (gen !== generation) return Promise.resolve()
          return new Promise((resolve) => {
            releaseLock = resolve
            setLeader(true)
          })
        })
        .catch(() => {
          if (gen === generation) setLeader(true)
        })
    } catch {
      if (gen === generation) setLeader(true)
    }
  }

  function enable() {
    if (enabled || !tabSyncSupported()) return
    enabled = true
    generation++
    leader = false
    try {
      channel = new BroadcastChannel(CHANNEL_NAME)
      channel.onmessage = handleMessage
    } catch {
      channel = null
      enabled = false
      setLeader(true)
      return
    }
    post({ type: 'hello' })
    acquire(generation)
  }

  function disable() {
    if (!enabled) return
    enabled = false
    generation++
    if (releaseLock) {
      const release = releaseLock
      releaseLock = null
      release()
    }
    if (channel) {
      try {
        channel.close()
      } catch {}
      channel = null
    }
    setLeader(false)
  }

  return {
    id,
    enable,
    disable,
    post,
    isLeader: () => leader,
  }
}
