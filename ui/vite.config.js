import { fileURLToPath, URL } from 'node:url'
import fs from 'node:fs'
import path from 'node:path'

import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

import { deriveBuildId, renderServiceWorker } from './pwa-build.js'

const pkg = JSON.parse(fs.readFileSync(new URL('./package.json', import.meta.url), 'utf-8'))
// The release workflow passes the same version and timestamp as the node image;
// local builds fall back to the package version and current time.
const version = process.env.VERSION || pkg.version
const buildTime = process.env.BUILD_TIMESTAMP || new Date().toISOString()

// Writes the hand-rolled service worker (src/sw.js, no imports to bundle)
// into the output with a fresh build stamp. The stamp makes every deploy
// produce different sw.js bytes, which is what triggers the client update;
// see pwa-build.js and src/main.js.
const serviceWorkerPlugin = () => {
  let outDir = null
  return {
    name: 'yantr-service-worker',
    apply: 'build',
    configResolved(config) {
      outDir = path.resolve(config.root, config.build.outDir)
    },
    closeBundle() {
      const swSource = fs.readFileSync(new URL('./src/sw.js', import.meta.url), 'utf-8')
      const buildId = deriveBuildId({ swSource, version, buildTime })
      fs.mkdirSync(outDir, { recursive: true })
      fs.writeFileSync(path.join(outDir, 'sw.js'), renderServiceWorker(swSource, buildId))
    },
  }
}

// https://vite.dev/config/
export default defineConfig({
  plugins: [vue(), serviceWorkerPlugin()],
  define: {
    __PANEL_VERSION__: JSON.stringify(version),
  },
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
})
