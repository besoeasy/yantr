<div align="center">

# yantr

**Stop renting your apps. Self-host in one command.**

Turn the machine you already own into a private app cloud — deploy 200+ self-hosted apps from your browser with zero inbound ports, no VPN, and no cloud account.

**[Try it free →](https://yantr.org)** · **[⭐ Star on GitHub](https://github.com/besoeasy/yantr)**

*No signup · No credit card · 64 MB RAM · Linux · macOS · Windows (WSL) · Android (Termux)*

![Yantr — Your nodes. Your keys. From anywhere.](ui/public/og-banner.png)

**200+ app templates** · **8 languages** · **0 inbound ports** · **64 MB RAM** · **Rootless by design**

[![GitHub stars](https://img.shields.io/github/stars/besoeasy/yantr?style=flat-square&logo=github&label=stars&color=0a0a0a)](https://github.com/besoeasy/yantr/stargazers)
[![Podman](https://img.shields.io/badge/Podman-rootless-892ca0?style=flat-square&logo=podman&logoColor=white)](https://podman.io)
[![Platforms](https://img.shields.io/badge/Platforms-Linux%20%7C%20macOS%20%7C%20Windows%20%7C%20Android-0a0a0a?style=flat-square)](https://yantr.org)
[![Templates](https://img.shields.io/badge/Templates-catalog-10b981?style=flat-square)](https://github.com/besoeasy/yantr/tree/main/ui/public/templates)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Vue 3](https://img.shields.io/badge/Vue-3-42b883?style=flat-square&logo=vue.js&logoColor=white)](https://vuejs.org)
[![License](https://img.shields.io/badge/License-Apache--2.0-blue?style=flat-square)](LICENSE)
[![Sponsor](https://img.shields.io/badge/Sponsor-GitHub-ea4aaa?style=flat-square&logo=githubsponsors&logoColor=white)](https://github.com/sponsors/besoeasy)
[![Website](https://img.shields.io/badge/Website-yantr.org-0a0a0a?style=flat-square)](https://yantr.org)

[Try it](#-try-it-in-60-seconds) · [Features](#-features) · [Runs Everywhere](#-runs-everywhere) · [It runs on that?](#-it-runs-on-that) · [Why Rootless Podman](#-why-rootless-podman) · [Security](#-encrypted-at-source) · [100% Offline](#-run-100-offline) · [Templates](#-app-templates) · [Sponsor](#-independent--free-forever)

</div>

---

## 🚀 Try it in 60 seconds

![Try Yantr in 60 seconds — open yantr.org, add a node, run the command](assets/readme/quickstart.svg)

1. Open **[yantr.org](https://yantr.org)** — your key is generated in your browser.
2. Click **Add node** and copy the one command.
3. Run it on your machine. Your node appears in the panel in seconds.

Works on Linux, macOS, Windows via WSL2, and Android via Termux. Needs ~64 MB RAM and rootless Podman.

To remove a node later:

```bash
curl -fsSL https://yantr.org/install.sh | bash -s -- --uninstall
```

---

## ✨ Features

![Why Yantr — 200+ app templates, 0 inbound ports, 64 MB minimum RAM, 100% offline capable](assets/readme/features.svg)

### 200+ apps, one click — secrets generated for you

![Featured Yantr templates — Immich, Nextcloud, Vaultwarden, Jellyfin, Uptime Kuma, Paperless-ngx, Gitea, and Actual Budget](assets/readme/featured-apps.svg)

- **Curated app catalog** — 200+ templates lazy-loaded directly from [`ui/public/templates/`](https://github.com/besoeasy/yantr/tree/main/ui/public/templates), or deploy your own custom Compose YAML.
- **Single-column deploy studio** — toggle between **Configure** (ports, expiry) and **YAML** (live linter & formatter powered by the same rules on both panel and node).
- **Auto-generated secrets** — templates declare `env_generators` so strong, URL/compose-safe passwords and keys are created with one click, masked by default, and always visible in both Configure and YAML modes.
- **Multiple installs & full lifecycle** — deploy, update, redeploy, restart, pull, duplicate, rename, inspect files, diff edits, stop, or delete stacks.

### Try any app for an hour, not a commitment

![Temporary stacks — deploy with generated secrets, use for 1 hour to 30 days, auto-cleanup](assets/readme/temporary.svg)

- **Temporary stacks with auto-expiry** — try apps for 1 hour to 30 days and let the node clean them up automatically when time is up.

### Access from anywhere without opening a single port
- **Zero inbound ports** — nodes only dial out to a relay, and your admin key lives in your browser. No port forwarding, VPN, or cloud account required.
- **Multi-relay failover** — nodes and panel share admin-keyed rendezvous relay ordering, sticky active relays, circuit breakers and half-open health probes for automatic failover.
- **Readable relay revisions** — microsecond timestamp revisions render as human-friendly ages (`2h ago`), with automatic **>2 day drift warnings** and one-click sync across node tabs and Settings.
- **Real PWA** — installable offline shell, light & dark themes, **8 languages** (`English`, `Español`, `Français`, `Deutsch`, `العربية`, `Русский`, `日本語`, `中文`), and a flat, sharp, monochrome UI matching the node page.
- **Privacy-respecting persistence** — only your identity key and relay list live in `localStorage`; everything else lives in IndexedDB with bounded 7-day expiry.

### Everything on your node, at a glance
- **Fleet overview (`/nodes`)** — every node's online state, CPU sparklines, live memory/disk meters, stack & container counts, relay status, update badges, and quick filtering.
- **Containers** — start, stop, restart, inspect, live resource stats, log streaming, and shell console.
- **Storage** — manage images and volumes, filter used/unused/dangling, bulk purge, and launch an on-demand **volume file browser** (`dufs`) with optional sign-in credentials.
- **Built-in node page (`:2468`)** — each node also serves a fast, minimal local status page with published app links, live metrics, and host facts.
- **7-day vitals history** — disk-backed one-minute rollups (plus a six-hour in-memory 5-second ring) served in paginated chunks via `history.get`: CPU, load, memory, swap traffic, disk I/O, network throughput, temperatures, fan speeds, and PSI pressure stalls. The UI caches fetched ranges plus throttled live samples in IndexedDB for 30 days.
- **Single-tab relay polling** — open tabs elect one visible leader with Web Locks and share state deltas over `BroadcastChannel`; closing or hiding the leader hands polling to another tab automatically.
- **Event-only v2 protocol** — tiny encrypted state tips and result notifications reference encrypted data events fetched by ID (chunked across events when large), with stable ETag queries so idle polls stay cheap.
- **Forward-secret secure sessions** — X25519 handshake with HKDF-SHA-256 directional keys, encrypted key confirmation, AES-256-GCM payloads, per-direction counters and replay windows; no Argon2 in the event path.
- **Relay-light by design** — chunked encrypted data events keep every event comfortably under Rabta's 100 KB limit, while tiny tips reference them by event ID.

### Share an app publicly in seconds, auto-expiring

![Cloudflare Quick and Named Tunnels — share a web port or your own hostname](assets/readme/tunnels.svg)

- **Cloudflare Quick Tunnels** — share any web port with a public `trycloudflare.com` link in seconds, auto-expiring after 1–6 hours. Visitor email PIN protection is **optional** (leave blank for a public link, or enter an email to require a PIN).
- **Named Tunnels** — bind your own Cloudflare Tunnel token and custom hostname with full log inspection and automatic retry backoff.

[![If Yantr saves you a subscription, star the repo](assets/readme/star.svg)](https://github.com/besoeasy/yantr)

---

## 🌍 Runs Everywhere

Not a Linux-only project and not locked to one box. If it can run rootless Podman, it can run a Yantr node — and the panel is a static PWA you control from any browser on any device.

![Yantr runs on Linux, macOS, Windows via WSL, Android via Termux, NAS appliances, and VPS hosts](assets/readme/platforms.svg)

Same core, same encrypted panel, same app catalog — whether it lives on a rack server, a matchbox SBC, a phone, or a desktop running WSL.

---

## 🖥️ It runs on *that*?

Yes. Apparently.

Yantr was built to run on the box you already own — and people have taken that instruction personally. These are the strangest machines Yantr has been reported running on, in their own words — five real installs, one rootless core:

| Device | Spec | Field report |
| --- | --- | --- |
| 🪛 **Radxa Zero 3W** | 1 GB RAM · boots from microSD | “The 24 MB core on a board the size of a matchbox. My entire homelab weighs less than a chocolate bar.” |
| 🗄️ **Synology NAS** | Container Manager · DSM | “It shipped here as a backup appliance and stayed on as the primary homelab.” |
| 📱 **Google Pixel 9** | Android · Termux | “Retired from the pocket, promoted to the rack — the phone got a second life as a container host.” |
| 🍓 **Raspberry Pi 4B** | 2 GB RAM · ARM64 | “Yantr's minimum specs are basically its biography. It never once asked for more.” |
| 📡 **UniFi UDM Pro** | UniFi OS · root shell | “It routes your packets by day and your apps by night. The rack never saw it coming.” |

Ran it on something weirder? [Open an issue](https://github.com/besoeasy/yantr/issues) — it might end up on this wall.

---

## 🛡️ Why Rootless Podman

Most container UIs wrap Docker's root daemon and inherit all its baggage. Yantr is built around **rootless Podman** from day one:

| | Traditional Docker UI | Yantr on rootless Podman |
| --- | --- | --- |
| **Privileges** | Root daemon (`docker` group = root) | Runs as your normal user in user namespaces |
| **Architecture** | Monolithic background daemon | Daemonless (`conmon`) — no single point of failure |
| **Service supervision** | Custom daemon state | Native systemd user **Quadlet** + `journalctl --user` |
| **Firewall** | Silently rewrites `iptables` / `nftables` | Isolated user networking — UFW-safe |
| **Storage** | Root-owned `/var/lib/docker` | `~/.local/share/containers` — yours, no `sudo` |
| **Remote access** | Port forwarding, VPN, or vendor cloud | Outbound-only encrypted relay, zero inbound ports |
| **Lock-in** | Proprietary formats & accounts | Plain OCI images & Compose YAML — `podman compose` always works |

**Yours, not rented.** Install Yantr on the machine you already use — Raspberry Pi, old laptop, mini PC, home server, VPS, Mac, Windows PC via WSL, or a spare Android phone. Your machine stays your machine.

---

## 🔐 Encrypted at Source

There is no Yantr server holding your keys or terminating TLS for you.

![Yantr encrypted architecture — browser panel, opaque relay, rootless Podman node](assets/readme/architecture.svg)

- **Ed25519 identity in your browser** — generated locally via Web Crypto (`crypto.subtle`). Nodes trust exactly one admin public key: yours.
- **Secure session encryption** — ephemeral X25519 handshake with deterministic static X25519 keys, HKDF-SHA-256 directional keys, encrypted key confirmation, AES-256-GCM payloads, per-direction counters and a replay window; no Argon2 in the event path.
- **Argon2id key backups** — export password-protected backups (`yantr encrypted backup v2`) derived with Argon2id (`19 MiB`, `t=2`, `p=1`) and AES-256-GCM, with strict parameter bounds on restore.
- **Short-lived relay events** — commands live 2m (12m for `stack.*`), results 5m (15m for `stack.*`), state tips 10m and state data 20m. Events are split into chunks fetched by ID when large, and the relay sees only opaque, padded ciphertext and cannot read, forge, or replay commands.
- **Stable ETag polling** — tiny state/result tips are polled with stable query URLs and `If-None-Match`, so idle polls answer 304 without re-downloading events.

---

## 📡 Run 100% Offline

![Run Yantr 100% offline — browser panel, local Rabta relay, rootless Podman node](assets/readme/offline.svg)

Want zero internet dependency? Self-host a local **[Rabta](https://github.com/besoeasy/rabta)** relay on localhost or your LAN and add its URL (e.g. `http://127.0.0.1:3232`) in Settings. You can also deploy Rabta directly from the bundled app template.

---

## 📦 App Templates

All app templates live in **[`ui/public/templates/`](https://github.com/besoeasy/yantr/tree/main/ui/public/templates)** as flat `<slug>.yml` files indexed by `index.json`.

See **[AGENTS.md](AGENTS.md)** for the exact `x-yantr` schema, compose lint rules, and verification steps (`cd ui && npm test && npm run build`).

---

## 💚 Independent & Free Forever

**Corporate-free & always free open source.** No VC funding, no tracking, no telemetry, no paid tiers.

If Yantr saves you time (or a subscription), **[star the repo](https://github.com/besoeasy/yantr)** — it helps other self-hosters find it and keeps the project independent. You can also sponsor development on **[GitHub Sponsors](https://github.com/sponsors/besoeasy)** or contribute templates, fixes, and translations.

- **Star the repo:** [github.com/besoeasy/yantr](https://github.com/besoeasy/yantr)
- **Issues & requests:** [github.com/besoeasy/yantr/issues](https://github.com/besoeasy/yantr/issues)
- **Sponsor:** [github.com/sponsors/besoeasy](https://github.com/sponsors/besoeasy)

---

## License

Yantr is licensed under the Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

Created by **Aman Singh** ([besoeasy.com](https://besoeasy.com), [@besoeasy](https://github.com/besoeasy)).

---

<div align="center">
  <sub>Go · Vue 3 · Rootless Podman · Runs Everywhere · Rabta · Custom CSS</sub><br/><br/>
  <a href="https://yantr.org">yantr.org</a> · <a href="https://github.com/besoeasy/yantr">GitHub</a> · <a href="https://github.com/besoeasy/rabta">Rabta</a> · <a href="AGENTS.md">Contributor &amp; Template Guide</a> · <a href="https://github.com/sponsors/besoeasy">Sponsor</a>
</div>
