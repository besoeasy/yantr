import { onUnmounted, ref } from 'vue'

/**
 * usePolling — runs a fetch on an interval with the hazards handled.
 *
 * The app previously had ~15 hand-rolled `let x = null; onMounted(...);
 * onUnmounted(clearInterval)` blocks, none of which guarded against the
 * failure modes that matter once a panel is open for a while:
 *
 *  - **Overlapping ticks.** A slow request lets the next tick start before the
 *    previous one lands, so responses pile up and can resolve out of order.
 *  - **Stale writes.** A response for a request the caller no longer cares
 *    about still overwrites current state.
 *  - **Running in a hidden tab.** Polling a dashboard nobody is looking at
 *    wastes a request per tick, and on a homelab that is real CPU and socket
 *    churn on the host.
 *
 * This owns only the timer, the in-flight flag, the visibility gate and the
 * abort. It deliberately does NOT own the fetch: call sites differ materially
 * (some fan out to two endpoints, some need a user-controlled pause, some need
 * a key-scoped value from their parent), and forcing one shape would have meant
 * rewriting every view's error semantics at once.
 *
 * @param {Function} fn        async task, invoked with an AbortSignal as its
 *                             ONLY argument. If your task takes options as its
 *                             first parameter, wrap it: `() => myTask(opts)`.
 *                             Passing it directly would have the signal
 *                             destructured as those options.
 * @param {number}   ms        interval in milliseconds
 * @param {object}   [opts]
 * @param {boolean}  [opts.immediate=true]  run once on start
 * @param {Function} [opts.shouldRun]       extra predicate, e.g. a tab is active
 * @param {number|false} [opts.timeoutMs=25000]  per-tick bound. A tick still
 *        running after this is aborted and counted as failed, so one hung
 *        fetch cannot latch `inFlight` forever (callers that ignore the
 *        signal would otherwise never settle). 25s sits just under the fetch
 *        interceptor's 30s default, which aborts the orphaned request
 *        itself. `false` (or <= 0) disables the bound.
 */
export function usePolling(fn, ms, opts = {}) {
  const { immediate = true, shouldRun = null, timeoutMs = opts.timeout ?? 25_000 } = opts

  const running = ref(false)
  const inFlight = ref(false)
  const lastError = ref(null)

  let timer = null
  let controller = null
  let stopped = true
  let hiddenPause = false

  async function tick() {
    // Never let two ticks overlap: a slow endpoint would otherwise queue
    // requests and deliver them out of order.
    if (inFlight.value) return
    if (shouldRun && !shouldRun()) return

    inFlight.value = true
    controller = typeof AbortController === 'function' ? new AbortController() : null
    const signal = controller ? controller.signal : undefined
    const boundedTimeoutMs =
      typeof timeoutMs === 'number' && Number.isFinite(timeoutMs) && timeoutMs > 0
        ? timeoutMs
        : null
    let taskPromise = null
    let timeoutTimer = null
    let timedOut = false
    let timeoutError = null
    try {
      // Invoke synchronously, as before, but normalise a synchronous throw
      // into a rejection so the race below sees one shape.
      try {
        taskPromise = Promise.resolve(fn(signal))
      } catch (syncError) {
        taskPromise = Promise.reject(syncError)
      }
      if (boundedTimeoutMs === null) {
        await taskPromise
      } else {
        // Race the task against the bound: a task that ignores its signal
        // must not be able to latch inFlight (and with it every later tick)
        // forever on one hung fetch. On timeout we abort the controller —
        // tasks that do listen settle at once, and the interceptor's own
        // timeout aborts the underlying request either way.
        const timeoutPromise = new Promise((_, reject) => {
          timeoutTimer = setTimeout(() => {
            timedOut = true
            timeoutError = new Error(`Polling timed out after ${boundedTimeoutMs}ms`)
            timeoutError.name = 'TimeoutError'
            if (controller) controller.abort()
            reject(timeoutError)
          }, boundedTimeoutMs)
        })
        await Promise.race([taskPromise, timeoutPromise])
      }
      lastError.value = null
    } catch (e) {
      // A poll failing is normal (backend restarting, container stopped). Record
      // it for the caller but never throw into the timer, which would otherwise
      // surface as an unhandled rejection every tick.
      if (timedOut) {
        // The race may settle with the task's AbortError (from the abort
        // above) rather than our TimeoutError, depending on listener order,
        // so record the timeout itself. Swallow the orphaned task's late
        // settlement: the tick is already counted as failed.
        if (taskPromise) taskPromise.catch(() => {})
        lastError.value = timeoutError
      } else if (e && e.name !== 'AbortError') {
        lastError.value = e
      }
    } finally {
      if (timeoutTimer !== null) clearTimeout(timeoutTimer)
      inFlight.value = false
      controller = null
    }
  }

  function schedule() {
    clearTimer()
    if (stopped) return
    timer = setInterval(tick, ms)
  }

  function clearTimer() {
    if (timer !== null) {
      clearInterval(timer)
      timer = null
    }
  }

  function start() {
    stopped = false
    if (immediate) tick()
    schedule()
  }

  function stop() {
    stopped = true
    clearTimer()
    if (controller) {
      controller.abort()
      controller = null
    }
  }

  /** Run now, bypassing the interval, still respecting the in-flight guard. */
  function refresh() {
    return tick()
  }

  // Pause while the tab is hidden; refresh immediately when it comes back so
  // the view is not stale on return.
  function onVisibilityChange() {
    if (typeof document === 'undefined') return
    if (document.hidden) {
      hiddenPause = true
      clearTimer()
    } else if (hiddenPause) {
      hiddenPause = false
      tick()
      schedule()
    }
  }

  if (typeof document !== 'undefined' && typeof document.addEventListener === 'function') {
    document.addEventListener('visibilitychange', onVisibilityChange)
  }

  onUnmounted(() => {
    stop()
    if (typeof document !== 'undefined' && typeof document.removeEventListener === 'function') {
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
  })

  return { start, stop, refresh, running, inFlight, lastError }
}
