import { createApp } from 'vue'
import '@fontsource-variable/geist'
import './style.css'
import App from './App.vue'
import router from './router.js'
import i18n, { initI18n } from './i18n/index.js'
import { loadTemplates } from './lib/templates.js'
import { purgeCachedAppState } from './lib/appReset.js'
import { enforceLocalStorageAllowlist } from './lib/idb.js'
import { hydrateTheme } from './composables/useTheme.js'
import { startDashboard } from './composables/useDashboard.js'
import { startDiagnostics } from './lib/diag.js'

startDiagnostics(5000)

let pwaUpdateInFlight = false

// A new worker has taken control: drop every disposable cache, then reload so
// the panel boots the new build from a clean slate. localStorage (identity,
// relays) and the panel IndexedDB (nodes, theme, locale) survive on purpose.
async function handleServiceWorkerUpdate() {
  if (pwaUpdateInFlight) return
  pwaUpdateInFlight = true
  await purgeCachedAppState()
  window.location.reload()
}

if (import.meta.env.PROD && typeof navigator !== 'undefined' && 'serviceWorker' in navigator) {
  // A fresh install is claimed by its first worker without a controller
  // before it; that takeover must not trigger the update purge.
  let hadController = Boolean(navigator.serviceWorker.controller)

  navigator.serviceWorker.addEventListener('controllerchange', () => {
    if (!hadController) {
      hadController = true
      return
    }
    void handleServiceWorkerUpdate()
  })

  window.addEventListener('load', () => {
    const base = import.meta.env.BASE_URL
    navigator.serviceWorker
      .register(`${base}sw.js`, { scope: base })
      .then((registration) => {
        const checkForUpdate = () => void registration.update().catch(() => {})
        setInterval(checkForUpdate, 60 * 60 * 1000)
        document.addEventListener('visibilitychange', () => {
          if (document.visibilityState === 'visible') checkForUpdate()
        })
      })
      .catch(() => {})
  })
}

const app = createApp(App).use(i18n).use(router)

function dismissBootScreen() {
  const screen = document.getElementById('yantr-boot')
  if (!screen) return
  screen.classList.add('is-done')
  let removed = false
  const remove = () => {
    if (removed) return
    removed = true
    screen.remove()
  }
  screen.addEventListener('transitionend', remove, { once: true })
  setTimeout(remove, 450)
}

// Locale, theme and dashboard state hydrate before the first render. Templates
// load in the background so boot never blocks on fetching every compose file.
async function boot() {
  enforceLocalStorageAllowlist()
  void loadTemplates()
  await Promise.allSettled([initI18n(), hydrateTheme(), startDashboard()])
  app.mount('#app')
  requestAnimationFrame(dismissBootScreen)
}
void boot()
