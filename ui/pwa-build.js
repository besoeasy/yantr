import { createHash } from 'node:crypto'

export const BUILD_ID_TOKEN = '__BUILD_ID__'

// The stamp mixes the SW source, the app version and the build time, so every
// deploy produces different sw.js bytes and browsers install it as an update
// even when the worker code itself did not change.
export function deriveBuildId({ swSource, version, buildTime }) {
  return createHash('sha256')
    .update(swSource)
    .update('\n')
    .update(version)
    .update('\n')
    .update(buildTime)
    .digest('hex')
    .slice(0, 16)
}

export function renderServiceWorker(swSource, buildId) {
  if (!swSource.includes(BUILD_ID_TOKEN)) {
    throw new Error(`service worker template is missing the ${BUILD_ID_TOKEN} token`)
  }
  return swSource.replaceAll(BUILD_ID_TOKEN, buildId)
}
