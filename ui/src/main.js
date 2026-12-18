import { createApp } from 'vue'
import '@fontsource-variable/geist'
import './style.css'
import App from './App.vue'
import router from './router.js'
import i18n, { initI18n } from './i18n/index.js'
import { loadTemplates } from './lib/templates.js'
import { purgeCachedAppState } from './lib/appReset.js'

let pwaUpdateInFlight = false

// A new worker has taken control: drop every disposable cache, then reload so
// the panel boots the new build from a clean slate. localStorage (identity,
// nodes, relays, theme, locale) survives on purpose.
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
// Templates and the saved/browser locale are runtime assets; load both before
// the first render so the initial page reads them synchronously.
Promise.allSettled([loadTemplates(), initI18n()]).finally(() => app.mount('#app'))
