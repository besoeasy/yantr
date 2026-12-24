# AGENTS.md

Guidelines for contributors and AI agents working on Yantr.

## Engineering Rules

2. **Keep `daemon/` and `ui/` in sync.** Whenever a daemon protocol, API, or timing change is made, update the UI in the same change.
3. **Use charts where helpful** to explain metrics, trends, and distributions.
4. **Use icons** to clarify actions, statuses, and sections.
5. **Add smooth hover and transition animations** for interactive states.
6. **Keep files under 500 lines.** Split larger views or modules into focused components/helpers.
7. **Yantr is stateless: Podman container labels are the source of truth.** Every deployed service container carries backend-injected `yantr.*` identity labels (`yantr.managed`, `yantr.stack.id`, `yantr.service`, `yantr.schema`, `yantr.stack.record`). Files under `/data` — including `/data/stacks` — are a disposable cache and must be reconstructible from those labels. A fresh agent with an empty `/data` must rediscover existing stacks as stacks, not plain containers. Node identity is generated on first boot and persisted; regenerate it only when the identity file is missing. App recipes never author `yantr.*` labels; the backend injects them at deploy time.

## Adding App Templates

All app templates live in **[`ui/public/templates/`](https://github.com/besoeasy/yantr/tree/main/ui/public/templates)** as flat `<slug>.yml` files listed in `ui/public/templates/index.json` (a JSON array of slugs without `.yml`). Each compose file's `x-yantr` block is the single source of truth for catalog metadata.

To add a template, you must update **both** files:

1. Create `ui/public/templates/<slug>.yml` (`slug` matches `/^[a-z0-9-]+$/`).
2. Add `"<slug>"` to `ui/public/templates/index.json`.

### `x-yantr` Metadata (inside `<slug>.yml`)

Checked by `ui/src/lib/compose.js` (mirrors `daemon/compose/compose.go`) and `ui/tests/templates.test.mjs`.

#### Required

| Key | Type | Rule |
| --- | --- | --- |
| `name` | string | Non-empty display name (e.g. `Actual Budget`). |
| `tags` | list of strings | 1–3 non-empty category tags (e.g. `["Finance"]`). |
| `description` | string | Concise summary shown in the catalog. |
| `website` | string | Prefer the project's source repo; otherwise its official website. |

#### Optional

| Key | Type | Rule |
| --- | --- | --- |
| `notes` | list of strings | Post-deploy hints shown to the user (at most 6 recommended). |
| `ports` | list of mappings | `{port, protocol, show, label, service}` — `port` in `1..65535`, `protocol` ∈ `HTTP` `HTTPS` `TCP` `UDP`, `service` must exist in `services` and publish that port/protocol. No duplicate `protocol/port` pairs. |
| `env_generators` | map | `VAR: {length, charset}` — `VAR` matches `/^[A-Za-z_][A-Za-z0-9_]*$/`, `length` is a positive integer, `charset` ∈ `alnum` `hex` `numeric` `alpha` `base64url` `alnum_symbols`. Every generated key must be referenced in the compose file. |

### Compose Requirements (`services:`)

- Every service must declare an `image:` (prefer fully-qualified names such as `docker.io/...` or `ghcr.io/...`).
- Every port declared in `x-yantr.ports` must be published on that service with a matching protocol (`UDP` → `udp`, otherwise `tcp`).
- Do not bind fixed host ports when ephemeral publishing works (e.g. prefer `"80"` over `"8080:80"`).
- Avoid unsupported top-level keys (allowed: `name`, `version`, `services`, `networks`, `volumes`, `configs`, `secrets`, `include`, `models`, plus `x-yantr`).
- Avoid `depends_on` unless genuinely required; keep templates self-contained for rootless Podman.

### Minimal Example

`ui/public/templates/actual-budget.yml`:

```yaml
x-yantr:
  name: Actual Budget
  tags: ["Finance"]
  description: Fast, privacy-focused personal finance app with envelope budgeting and multi-device sync.
  website: https://actualbudget.org
  notes:
    - Data is stored locally with optional sync to your own server.
  ports:
    - {port: 5006, protocol: HTTP, show: true, label: Web UI, service: actual-budget}

services:
  actual-budget:
    image: docker.io/actualbudget/actual-server:latest
    ports:
      - "5006"
    volumes:
      - actual_data:/data
    restart: unless-stopped

volumes:
  actual_data:
```

And add `"actual-budget"` to `ui/public/templates/index.json`:

```json
[
  "actual-budget"
]
```

### Verification

After adding or editing templates (or any UI/i18n change), run:

```bash
cd ui && npm test && npm run build
```

This validates every template's YAML syntax, compose lint rules, `x-yantr` fields, `index.json` slug parity, published ports, and `env_generators` references.
