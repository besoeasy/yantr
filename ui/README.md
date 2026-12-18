# yantr ui

Vite + Vue 3 panel for managing multiple yantr nodes.

```bash
npm install
npm run dev     # http://localhost:5173
npm run build   # outputs dist/
```

State lives in `localStorage`:

| Key | Contents |
|---|---|
| `yantr-identity` | Ed25519 keypair for the panel (public hex + pkcs8 private, base64) |
| `yantr-machines` | Array of nodes: `{ id, name, publicKey, addedAt, lastSeen }` |
| `yantr-selected-machine` | Id of the active node |

Files:

- `src/lib/keys.js` — WebCrypto Ed25519 generate / restore / fingerprint
- `src/composables/useDashboard.js` — identity + machine-list state and actions
- `src/components/IdentityGate.vue` — create or restore a key on first visit
- `src/components/MachineView.vue` — per-node view and install command

## PWA

Installable (standalone) with a hand-rolled service worker. No Vite PWA plugin.

| File | Role |
|---|---|
| `public/manifest.webmanifest` | Name, standalone display, icons (relative URLs so GitHub Pages sub-paths work) |
| `public/pwa-*.png`, `public/apple-touch-icon.png` | Generated from `public/favicon.svg` |
| `pwa-build.js` | `deriveBuildId` + `renderServiceWorker`: stamps `__BUILD_ID__` into the worker |
| `src/sw.js` | Shell + same-origin static assets only; relay/API responses are never cached |
| `vite.config.js` | Build-only plugin writes the stamped `sw.js` into `dist/` |
| `src/lib/appReset.js` | Pre-update purge: `sessionStorage`, `yantr-*` Cache Storage, `yantr*` IndexedDB |
| `src/main.js` | Registers the worker in production; on `controllerchange` after an update purges and reloads |

Every deploy stamps a new build id (hash of worker source + version + build time), so the browser always installs the worker as an update. The update purge **never touches `localStorage`** — the identity, node list, relay list, theme and locale survive every update by design. Dev mode (`npm run dev`) does not register a worker.
