import { createApp } from 'vue'
import '@fontsource-variable/geist'
import './style.css'
import App from './App.vue'
import router from './router.js'
import i18n, { initI18n } from './i18n/index.js'
import { loadTemplates } from './lib/templates.js'

const app = createApp(App).use(i18n).use(router)
// Templates and the saved/browser locale are runtime assets; load both before
// the first render so the initial page reads them synchronously.
Promise.allSettled([loadTemplates(), initI18n()]).finally(() => app.mount('#app'))
