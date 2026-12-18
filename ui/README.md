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
