import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const html = readFileSync(new URL('../index.html', import.meta.url), 'utf8')
const main = readFileSync(new URL('../src/main.js', import.meta.url), 'utf8')

test('cold-start wakeup screen is inlined before the app bundle', () => {
  const bootAt = html.indexOf('id="yantr-boot"')
  const appAt = html.indexOf('id="app"')
  assert.ok(bootAt > 0, 'boot screen markup missing')
  assert.ok(appAt > bootAt, 'boot screen must render before #app')
  assert.match(html, /@keyframes yb-ring/)
  assert.match(html, /@keyframes yb-breathe/)
  assert.match(html, /prefers-reduced-motion: reduce/)
  assert.match(html, /prefers-color-scheme: dark/)
})

test('the boot screen is dismissed only after Vue mounts', () => {
  const mountAt = main.indexOf("app.mount('#app')")
  const dismissAt = main.indexOf('dismissBootScreen')
  assert.ok(dismissAt > 0, 'boot screen dismissal helper missing')
  assert.ok(mountAt > 0, 'app mount missing')
  assert.ok(main.indexOf('dismissBootScreen)', mountAt) > mountAt, 'dismiss must run after mount')
})
