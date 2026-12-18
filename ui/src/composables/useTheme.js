import { ref, watch } from 'vue'

const THEME_KEY = 'yantr-theme'

function initialTheme() {
  const stored = localStorage.getItem(THEME_KEY)
  if (stored === 'dark' || stored === 'light') return stored
  return 'light'
}

export const theme = ref(initialTheme())

function apply(next) {
  const root = document.documentElement
  root.classList.toggle('dark', next === 'dark')
  root.style.colorScheme = next
}

apply(theme.value)

watch(theme, (next) => {
  localStorage.setItem(THEME_KEY, next)
  apply(next)
})

export function setTheme(next) {
  if (next === 'dark' || next === 'light') theme.value = next
}

export function toggleTheme() {
  theme.value = theme.value === 'dark' ? 'light' : 'dark'
}
