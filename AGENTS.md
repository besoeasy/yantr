# AGENTS.md

Guidelines for contributors and AI agents working on Yantr.

## Engineering Rules

1. **No backward compatibility code or shims.** Update callers directly instead of keeping legacy aliases or fallbacks.
2. **Keep `core/` and `ui/` in sync.** Whenever a core protocol, API, or timing change is made, update the UI in the same change.
3. **Use charts where helpful** to explain metrics, trends, and distributions.
4. **Use icons** to clarify actions, statuses, and sections.
5. **Add smooth hover and transition animations** for interactive states.
6. **Keep files under 500 lines.** Split larger views or modules into focused components/helpers.

## Adding App Templates

All app templates live in **[`ui/public/templates/`](https://github.com/besoeasy/yantr/tree/main/ui/public/templates)** as flat `<slug>.yml` files indexed by `ui/public/templates/index.json`.

To add a template, you must update **both** files:

1. Create `ui/public/templates/<slug>.yml` (`slug` matches `/^[a-z0-9-]+$/`).
2. Add a matching entry to `ui/public/templates/index.json` with `"file": "<slug>.yml"`.

### `x-yantr` Metadata (inside `<slug>.yml`)

Checked by `ui/src/lib/compose.js` (mirrors `core/compose/compose.go`) and `ui/tests/templates.test.mjs`.

#### Required

| Key | Type | Rule |
| --- | --- | --- |
| `name` | string | Non-empty display name (e.g. `Actual Budget`). |
| `description` | string | Concise summary shown in the catalog; must match `index.json`. |
| `website` | string | Prefer the project's source repo; otherwise its official website. Must match `index.json`. |

#### Optional

| Key | Type | Rule |
| --- | --- | --- |
| `notes` | list of strings | Post-deploy hints shown to the user (at most 6 recommended). Must match `index.json` (`[]` if omitted). |
| `ports` | list of mappings | `{port, protocol, show, label, service}` — `port` in `1..65535`, `protocol` ∈ `HTTP` `HTTPS` `TCP` `UDP`, `service` must exist in `services` and publish that port/protocol. No duplicate `protocol/port` pairs. |
| `env_generators` | map | `VAR: {length, charset}` — `VAR` matches `/^[A-Za-z_][A-Za-z0-9_]*$/`, `length` is a positive integer, `charset` ∈ `alnum` `hex` `numeric` `alpha` `base64url` `alnum_symbols`. Every generated key must be referenced in the compose file and mirrored in `index.json` as `envGenerators`. |

### Compose Requirements (`services:`)

- Every service must declare an `image:` (prefer fully-qualified names such as `docker.io/...` or `ghcr.io/...`).
- Every port declared in `x-yantr.ports` must be published on that service with a matching protocol (`UDP` → `udp`, otherwise `tcp`).
- Do not bind fixed host ports when ephemeral publishing works (e.g. prefer `"80"` over `"8080:80"`).
- Avoid unsupported top-level keys (allowed: `name`, `version`, `services`, `networks`, `volumes`, `configs`, `secrets`, `include`, `models`, plus `x-yantr`).
- Avoid `depends_on` unless genuinely required; keep templates self-contained for rootless Podman.

### `index.json` Entry

| Key | Type | Rule |
| --- | --- | --- |
| `slug` | string | Unique id matching `/^[a-z0-9-]+$/`. |
| `name` | string | Exact match with `x-yantr.name`. |
| `tag` | string | Single category tag; reuse an existing tag from `index.json` (e.g. `Media`, `AI`, `Files`, `Finance`, `Monitoring`, `Network`, `Notes`, `Productivity`, `Security`, `Simple`, `Storage`, `Tools`, `Utilities`, `Wiki`). |
| `icon` | string | Reuse an icon key: `chart`, `file-text`, `folder`, `gauge`, `globe`, `heart-pulse`, `key`, `logs`, `magnet`, `notebook`, `refresh`, `rss`, `shield`, `terminal`, `wrench`. |
| `description` | string | Exact match with `x-yantr.description`. |
| `website` | string | Exact match with `x-yantr.website`. |
| `file` | string | Must equal `"<slug>.yml"`. |
| `ports` | list of strings | Optional (omit for outbound-only apps like `cloudflared`), e.g. `["HTTP :5006"]`. |
| `notes` | list of strings | Optional; exact match with `x-yantr.notes`. |
| `envGenerators` | map | Optional; exact match with `x-yantr.env_generators`. |

### Minimal Example

`ui/public/templates/actual-budget.yml`:

```yaml
x-yantr:
  name: Actual Budget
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

Corresponding `ui/public/templates/index.json` entry:

```json
{
  "slug": "actual-budget",
  "name": "Actual Budget",
  "tag": "Finance",
  "icon": "chart",
  "description": "Fast, privacy-focused personal finance app with envelope budgeting and multi-device sync.",
  "ports": ["HTTP :5006"],
  "website": "https://actualbudget.org",
  "notes": ["Data is stored locally with optional sync to your own server."],
  "file": "actual-budget.yml"
}
```

### Verification

After adding or editing templates (or any UI/i18n change), run:

```bash
cd ui && npm test && npm run build
```

This validates every template's YAML syntax, compose lint rules, `x-yantr` fields, `index.json` parity, published ports, and `env_generators` references.
