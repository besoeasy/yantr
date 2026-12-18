1. No backward compatibility code/shims
2. make sure ui is updated after each core edit, they go together.
3. use charts where possible, to explain things, trends, data.
4. use icons to explain things better
5. use hover animations, transaition animations to give a smooth feeling.
6. anything over 500 lines becomes a component or module.

## App YAML verification (`x-yantr`)

When creating or verifying app template YAMLs, enforce this `x-yantr` reference.

### Required

| Key | Type | Rule |
| --- | --- | --- |
| `name` | string | Display name, free-form (Open WebUI); the folder is the id. |
| `tags` | list | 3–5 tags; prefer ones the catalog already uses. |
| `short_description` | string | 50–100 chars. |
| `description` | string | 200–300 chars, written as a YAML `>` block. |
| `usecases` | list | 2–5 entries. |
| `website` | string | Prefer the project's source code repo; second preference is its website. |

### Optional

| Key | Type | Rule |
| --- | --- | --- |
| `notes` | list | Post-deploy hints shown to the user; at most 6. |
| `env_generators` | map | `VAR: {length, charset}`, charset ∈ `alnum` `hex` `numeric` `alpha` `base64url` `alnum_symbols`. |
| `ports` | list | `{port, protocol, show, label, service}`; protocol ∈ `HTTP` `HTTPS` `TCP` `UDP` and is required. |
