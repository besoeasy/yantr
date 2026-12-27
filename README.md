<div align="center">

# yantr

**Stop renting your apps. Self-host in one command.**

### The mainstream app platform built on Podman.

While mainstream alternatives build on Docker, Yantr builds on **rootless Podman** — and deploys **any app**: 203 curated in the catalog, unlimited from your own Compose.

**[Try it free →](https://yantr.org)** · **[⭐ Star on GitHub](https://github.com/besoeasy/yantr)**

*Free and open source · ~64 MB RAM · Linux · macOS · Windows (WSL) · Android (Termux)*

</div>

## Try it in 60 seconds

1. Open **[yantr.org](https://yantr.org)** — your admin key is generated locally in your browser.
2. Click **Add node** and copy the one command.
3. Run it. Your node appears in the panel; deploy your first app.

Nodes run on systemd Linux (Debian/Ubuntu, Fedora, Arch) as your normal user with rootless Podman — natively, in WSL2 or a Linux VM on macOS/Windows, or as community Termux setups. The panel runs in any browser, on any device.

```bash
curl -fsSL https://yantr.org/install.sh | bash -s -- --uninstall   # remove a node anytime; your stacks stay put
```

## Podman, rootless — by foundation

- **Unprivileged by design** — your apps run as your normal user in user namespaces. No root daemon, no `sudo` storage, no firewall rewrites.
- **Daemonless** — Podman + `conmon`, supervised by systemd `--user` Quadlet. Logs are just `journalctl --user -u yantr`.
- **Yours underneath** — standard OCI images and Compose stacks. Remove Yantr and everything keeps running as ordinary Podman containers.

## Any app — catalog, or bring your own

- **203 curated templates** — Immich, Jellyfin, Vaultwarden, Nextcloud, Paperless-ngx and 198 more, with secrets generated for you and detail pages at `/templates/:slug`.
- **Your own Compose, your rules** — paste any stack into the deploy studio (Configure or YAML, live-linted with the same rules on panel and node). Published OCI image, Compose stack: if it ships as a container, Yantr deploys it — no gatekeeper, no storefront approval.
- **Try it, then keep it** — temporary stacks auto-expire after 1 hour to 30 days; keepers get the full lifecycle: update, duplicate, rename, logs, shell, files.

## How it compares

| | **Yantr** | **Mainstream Docker platforms** | **Umbrel** |
| --- | --- | --- | --- |
| **Built on** | Rootless **Podman** | Docker — Coolify · Dokploy · Portainer · Dockge | Docker on a dedicated OS |
| **Apps** | Catalog **+ any app you bring** | Workflows built around Docker & Git | The curated Umbrel app store |
| **Machine** | The one you already use, alongside your OS | A VPS/server set up for the platform | A box dedicated to umbrelOS |

## Reach it all from anywhere

- **Encrypted relay, zero inbound ports for management** — nodes dial out; your Ed25519 key lives only in your browser. Works behind CGNAT, UniFi and Synology. Multi-relay failover included.
- **Share on your terms** — Cloudflare Quick Tunnels (public link in seconds, 1–6 h expiry, optional email PIN) or Named Tunnels on your own hostname.
- **One panel for the fleet** — nodes, containers, storage & volume browsing, logs, 7-day host vitals, updates — installable PWA in light/dark, 9 locales.
- **100% offline if you want it** — self-host a local [Rabta](https://github.com/besoeasy/rabta) relay (bundled template included) and panel + nodes run entirely on your LAN.

- **Built-in node API (`:2468`)** — each node serves a lightweight JSON API (`/api/node`, `/api/health`) with published app links, live metrics, and host facts.

## Security, briefly

- Ed25519 identity generated in your browser; nodes trust exactly one admin key — yours.
- Forward-secret sessions: X25519 handshake, HKDF-SHA-256 keys, AES-256-GCM payloads, replay windows.
- Argon2id-encrypted key backups; short-lived relay events (minutes); relay sees only opaque ciphertext.

## Runs everywhere

Same core on a rack server, a Raspberry Pi 4, a Radxa Zero 3W on microSD, a Synology NAS, a UniFi UDM Pro, a Pixel running Termux, a VPS, or an old laptop — ~64 MB RAM for the node agent. Ran it on something weirder? [Open an issue](https://github.com/besoeasy/yantr/issues) — it might join the wall in the full feature docs.

## Templates & contributing

[`ui/public/templates/`](https://github.com/besoeasy/yantr/tree/main/ui/public/templates) holds all 203 templates; **[AGENTS.md](AGENTS.md)** is the schema and contributor guide (`cd ui && npm test && npm run build` validates every template). Adding a good template is the most useful contribution there is.

---

<div align="center">
<sub>Apache-2.0 · Independent & free forever · Go · Vue 3 · Rootless Podman · Rabta</sub><br/><br/>
<a href="https://yantr.org">yantr.org</a> · <a href="https://github.com/besoeasy/yantr">GitHub</a> · <a href="https://github.com/besoeasy/rabta">Rabta</a> · <a href="https://github.com/sponsors/besoeasy">Sponsor</a><br/>
<sub>Created by <a href="https://besoeasy.com">Aman Singh</a> · License: <a href="LICENSE">Apache-2.0</a></sub>
</div>
