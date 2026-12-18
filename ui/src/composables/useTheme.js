import { ref, watch } from 'vue'
import { kvGet, kvSet } from '../lib/idb.js'

const THEME_KEY = 'yantr-theme'

export const theme = ref('light')

function apply(next) {
  const root = document.documentElement
  root.classList.toggle('dark', next === 'dark')
  root.style.colorScheme = next
}

apply(theme.value)

export async function hydrateTheme() {
  const stored = await kvGet(THEME_KEY)
  if (stored === 'dark' || stored === 'light') theme.value = stored
  apply(theme.value)
}

watch(theme, (next) => {
  apply(next)
  void kvSet(THEME_KEY, next)
})

export function setTheme(next) {
  if (next === 'dark' || next === 'light') theme.value = next
}

export function toggleTheme() {
  theme.value = theme.value === 'dark' ? 'light' : 'dark'
}
