<div align="center">

# yantr

**Self-hosted apps on the Linux you already have — managed from anywhere.**

*App, not OS. Rootless Podman. Browser-held Ed25519 keys. End-to-end encrypted over a dumb relay. Zero inbound ports.*

**202+ Apps** · **100% Rootless** · **Encrypted at source** · **Corporate-free** · **Apache-2.0**

[![Podman](https://img.shields.io/badge/Podman-rootless-892ca0?style=flat-square&logo=podman&logoColor=white)](https://podman.io)
[![Templates](https://img.shields.io/badge/Templates-202%2B%20apps-10b981?style=flat-square)](https://github.com/besoeasy/yantr/tree/main/ui/public/templates)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Vue 3](https://img.shields.io/badge/Vue-3-42b883?style=flat-square&logo=vue.js&logoColor=white)](https://vuejs.org)
[![License](https://img.shields.io/badge/License-Apache--2.0-blue?style=flat-square)](LICENSE)
[![Sponsor](https://img.shields.io/badge/Sponsor-GitHub-ea4aaa?style=flat-square&logo=githubsponsors&logoColor=white)](https://github.com/sponsors/besoeasy)
[![Website](https://img.shields.io/badge/Website-yantr.org-0a0a0a?style=flat-square)](https://yantr.org)

[Features](#-features) · [Why Podman](#-why-rootless-podman) · [Security](#-encrypted-at-source) · [Quick Start](#-quick-start) · [100% Offline](#-run-100-offline) · [Templates](#-app-templates) · [Sponsor](#-independent--free-forever)

</div>

---

**Yantr** is a lightweight, self-hosted control panel for running and managing apps on any Linux machine — desktop, laptop, NAS, SBC, or VPS. It does **not** replace your operating system, never runs a root daemon, and lets you manage every node from your browser without port forwarding, VPNs, or a cloud account.

One static panel. Any number of nodes. One line installs it, one flag removes it.

```text
┌──────────────────────┐     encrypted v2 events     ┌──────────────────────┐
│     yantr panel      │ ──────────────────────────► │      Rabta relay     │
│  (static Vue 3 PWA,  │ ◄────────────────────────── │  (sees only opaque   │
│   browser holds the  │                             │      ciphertext)     │
│   Ed25519 keypair)   │                             └──────────┬───────────┘
└──────────────────────┘                                        │ encrypted v2 events
                                                                ▼
                                                ┌────────────────────────────────┐
                                                │        yantr node agent        │
                                                │  outbound-only · Quadlet unit  │
                                                │  rootless Podman · your Linux  │
                                                └────────────────────────────────┘
```

---

## ✨ Features

### App Catalog & One-Click Deploy
- **202+ curated templates** across 56 categories — lazy-loaded directly from [`ui/public/templates/`](https://github.com/besoeasy/yantr/tree/main/ui/public/templates), or deploy your own custom Compose YAML.
- **Single-column deploy studio** — toggle between **Configure** (ports, expiry) and **YAML** (live linter & formatter powered by the same rules on both panel and node).
- **Auto-generated secrets** — templates declare `env_generators` so strong, URL/compose-safe passwords and keys are created with one click, masked by default, and always visible in both Configure and YAML modes.
- **Temporary stacks with auto-expiry** — try apps for 1 hour to 30 days and let the node clean them up automatically when time is up.
- **Multiple installs & full lifecycle** — deploy, update, redeploy, restart, pull, duplicate, rename, inspect files, diff edits, stop, or delete stacks.

### Fleet, Containers & Storage
- **Fleet overview (`/nodes`)** — every node's online state, CPU sparklines, live memory/disk meters, stack & container counts, relay status, update badges, and quick filtering.
- **Containers** — start, stop, restart, inspect, live resource stats, and log streaming.
- **Storage** — manage images and volumes, filter used/unused/dangling, bulk purge, and launch an on-demand **volume file browser** (`dufs`) with optional sign-in credentials.
- **Built-in node page (`:2468`)** — each node also serves a fast, minimal local status page with published app links, live metrics, and host facts.

### Live Metrics (6-Hour History)
- **6-hour in-memory vitals ring** per node served on demand via `history.get` — CPU, load, memory, swap traffic, disk I/O, network throughput, temperatures, fan speeds, and PSI pressure stalls.
- **Relay-light by design** — raw DEFLATE compression packs a full 6 hours (360 minute-bucketed points) from ~115 KB down to ~20 KB encrypted, comfortably under Rabta's 100 KB event limit while keeping state TTLs short (30 minutes).

### Internet Sharing
- **Cloudflare Quick Tunnels** — share any web port with a public `trycloudflare.com` link in seconds, auto-expiring after 1–6 hours. Visitor email PIN protection is **optional** (leave blank for a public link, or enter an email to require a PIN).
- **Named Tunnels** — bind your own Cloudflare Tunnel token and custom hostname with full log inspection and automatic retry backoff.

### Multi-Relay Sync & Local-First UX
- **Multi-relay failover** — nodes keep a synced relay list with circuit breakers and automatic failover.
- **Readable relay revisions** — microsecond timestamp revisions render as human-friendly ages (`2h ago`), with automatic **>2 day drift warnings** and one-click sync across node tabs and Settings.
- **Real PWA** — installable offline shell, light & dark themes, **8 languages** (`English`, `Español`, `Français`, `Deutsch`, `العربية`, `Русский`, `日本語`, `中文`), and a flat, sharp, monochrome UI matching the node page.
- **Privacy-respecting persistence** — only your identity key and relay list live in `localStorage`; everything else lives in IndexedDB with bounded 7-day expiry.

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

**App, not OS.** Install Yantr on the Linux machine you already use — Raspberry Pi, old laptop, mini PC, home server, or VPS. Your machine stays your machine.

---

## 🔐 Encrypted at Source

There is no Yantr server holding your keys or terminating TLS for you.

- **Ed25519 identity in your browser** — generated locally via Web Crypto (`crypto.subtle`). Nodes trust exactly one admin public key: yours.
- **Envelope `v: 2` encryption** — Ed25519 → X25519 ECDH → SHA-256 → **raw DEFLATE compression** → zero-padded to **512-byte buckets** → **AES-256-GCM** with a fresh random 96-bit nonce.
- **Argon2id key backups** — export password-protected backups (`yantr encrypted backup v2`) derived with Argon2id (`19 MiB`, `t=2`, `p=1`) and AES-256-GCM, with strict parameter bounds on restore.
- **Short-lived relay events** — commands live 2m (12m for `stack.*`), results 5m (15m for `stack.*`), and node state 30m. The relay sees only opaque, padded ciphertext and cannot read, forge, or replay commands.
- **Fast cold-boot polling** — progressive 60s-bucketed `since` windows and ETag caching keep initial panel loads fast even on busy relays.

---

## 🚀 Quick Start

**Requirements**
- **Node:** Linux with systemd and `apt-get`, `dnf`, or `pacman` (the installer sets up rootless Podman, lingering, the user socket, and the Quadlet unit — `podman-compose` is bundled inside the container image).
- **Panel:** any modern browser (use the hosted static PWA or self-host `./ui`).
- **Relay:** one or more [Rabta](https://github.com/besoeasy/rabta) relay URLs (e.g. `https://rabta.space`, `https://rabta.yantr.org`, or your own local relay).

**1. Create your identity** — open the panel to generate your Ed25519 keypair locally and save an Argon2id-encrypted backup.

**2. Install a node** — run the command shown in the panel as your **normal user** (never with `sudo`):

```bash
curl -fsSL https://yantr.org/install.sh | \
  PUBLIC_KEY=<your-panel-public-key> \
  BOOTSTRAP_NODES="https://rabta.space,https://rabta.yantr.org" \
  bash
```

The installer pre-pulls `ghcr.io/besoeasy/yantr:heatblast`, enables `podman-auto-update.timer` (skip with `--no-auto-update`), starts the Quadlet service, and checks `http://127.0.0.1:2468/api/health`.

**3. Manage from anywhere** — your node checks in over the relay in seconds. No port forwarding, VPN, or public IP required.

**Uninstall** cleanly with one command:

```bash
curl -fsSL https://yantr.org/install.sh | bash -s -- --uninstall
# Add --purge to also remove the yantr_data volume
```

---

## 📡 Run 100% Offline

Want zero internet dependency? Self-host a local **[Rabta](https://github.com/besoeasy/rabta)** relay on localhost or your LAN and add its URL (e.g. `http://127.0.0.1:3232`) in Settings. You can also deploy Rabta directly from the bundled app template.

---

## 📦 App Templates

All 202+ app templates live in **[`ui/public/templates/`](https://github.com/besoeasy/yantr/tree/main/ui/public/templates)** as flat `<slug>.yml` files indexed by `index.json`.

See **[AGENTS.md](AGENTS.md)** for the exact `x-yantr` schema, compose lint rules, and verification steps (`cd ui && npm test && npm run build`).

---

## 💚 Independent & Free Forever

**Corporate-free & always free open source.** No VC funding, no tracking, no telemetry, no paid tiers.

If Yantr saves you time in your homelab, consider sponsoring development on **[GitHub Sponsors](https://github.com/sponsors/besoeasy)** or contributing templates, fixes, and translations.

- **Issues & requests:** [github.com/besoeasy/yantr/issues](https://github.com/besoeasy/yantr/issues)
- **Sponsor:** [github.com/sponsors/besoeasy](https://github.com/sponsors/besoeasy)

---

## License

Yantr is licensed under the Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

Created by **Aman Singh** ([besoeasy.com](https://besoeasy.com), [@besoeasy](https://github.com/besoeasy)).

---

<div align="center">
  <sub>Go · Vue 3 · Rootless Podman · Rabta · Custom CSS</sub><br/><br/>
  <a href="https://yantr.org">yantr.org</a> · <a href="https://github.com/besoeasy/rabta">Rabta</a> · <a href="AGENTS.md">Contributor &amp; Template Guide</a> · <a href="https://github.com/sponsors/besoeasy">Sponsor</a>
</div>
