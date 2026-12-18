<div align="center">

# ⚡ yantr

**Your nodes. Your keys. From anywhere.**

*Self-host the control plane. Run rootless Podman on any machine. Reach every node from anywhere in the world — encrypted before a byte leaves your browser.*

**Rootless** · **Daemonless** · **Encrypted at source** · **No account** · **Open source**

[![Podman](https://img.shields.io/badge/Podman-native-892ca0?style=flat-square&logo=podman&logoColor=white)](https://podman.io)
[![Rootless](https://img.shields.io/badge/Security-100%25%20Rootless-emerald?style=flat-square)](#-why-podman-not-docker)
[![Encrypted](https://img.shields.io/badge/Transport-End--to--end%20encrypted-0ea5e9?style=flat-square)](#-encrypted-at-source)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Vue 3](https://img.shields.io/badge/Vue-3-42b883?style=flat-square&logo=vue.js&logoColor=white)](https://vuejs.org)
[![License](https://img.shields.io/badge/License-Apache--2.0-blue?style=flat-square)](LICENSE)
[![Website](https://img.shields.io/badge/Website-yantr.org-5c6bc0?style=flat-square)](https://yantr.org)

[Why Podman?](#-why-podman-not-docker) · [Encrypted at source](#-encrypted-at-source) · [Quick start](#-quick-start) · [Community](#-community)

</div>

---

**The Podman control panel that replaces Portainer.** Yantr is a self-hosted web panel for managing Podman nodes: stacks, containers, images, volumes, backups, sharing and live metrics. The difference is the architecture it was built on. Where Portainer and friends grew around Docker's root daemon, Yantr speaks Podman natively, runs everything rootless, and lets you drive it from anywhere without exposing a single inbound port.

One panel. Any number of nodes. No account, no cloud, no subscription.

## The problem with "Docker UIs"

Most container management tools are Docker tools wearing a Podman hat. They assume a root-owned daemon, a privileged socket, and a machine you can reach on your LAN. That model drags Podman back to everything it was designed to escape:

- **Root by default.** `dockerd` runs as root, and membership in the `docker` group is effectively passwordless root on the host.
- **A single daemon.** One crash or upgrade takes down every container and the UI with it.
- **Your firewall, rewritten.** Docker edits root `iptables`/`nftables` behind your back, silently bypassing UFW.
- **Your network, opened.** Remote access means port forwarding, a VPN, or a public IP.

Yantr takes the opposite path: **rootless Podman on the node, a browser-held identity for the panel, and an encrypted relay in between.**

```
┌──────────────────────┐     encrypted events     ┌──────────────────────┐
│     yantr panel      │ ───────────────────────► │      Rabta relay     │
│  (static PWA, your   │ ◄─────────────────────── │  (sees only opaque   │
│   browser holds the  │                          │       ciphertext)    │
│     private key)     │                          └──────────┬───────────┘
└──────────────────────┘                                     │ encrypted events
                                                             ▼
                                              ┌────────────────────────────────┐
                                              │         yantr node agent       │
                                              │  outbound-only connection      │
                                              │  rootless Podman · systemd     │
                                              │  your stacks, your machine     │
                                              └────────────────────────────────┘
```

The relay never holds your keys, never sees your commands, and never touches your node. It forwards sealed envelopes. The node's control connection is **outbound-only**, so it works behind NAT, CGNAT, carrier routers and hotel Wi-Fi with zero port forwarding.

---

## 🛡️ Why Podman, not Docker

Docker is a fine product, but its security model was an accident of history: a root daemon, a root socket, and a group that grants host root. Podman was designed after the lessons were learned. Yantr is built on that model, not bolted onto it.

| | Traditional Docker | Yantr on rootless Podman |
|---|---|---|
| **Privilege** | Daemon runs as `root` by default | Runs as your unprivileged user in user namespaces |
| **The `docker` group** | Passwordless root on the host (`docker run -v /:/host`) | No privileged group to join |
| **Architecture** | Monolithic background daemon | Daemonless fork/exec (`conmon`) — nothing to crash |
| **Service management** | Its own daemon supervision | Native systemd user services (Quadlet), `journalctl --user` |
| **Filesystem** | Root-owned `/var/lib/docker` | `~/.local/share/containers` — yours, no `sudo` |
| **Firewall** | Rewrites root `iptables`/`nftables`, bypasses UFW | Isolated user network (pasta/slirp4netns), no host firewall tampering |
| **Idle overhead** | Always-on daemon | Nothing running but your apps |
| **Remote access** | Expose the daemon or add a paid layer | Outbound encrypted relay, no inbound ports |
| **Lock-in** | Vendor-shaped ecosystem | OCI images, Compose files, standard Podman socket |

**Stable, open environment.** Podman is OCI-compliant and Compose-compatible: the images and compose files you already have run unchanged. Yantr adds no proprietary format, no account system, no cloud dependency. Your stacks stay readable YAML on your own disk. If you unplug Yantr tomorrow, `podman compose` still works.

---

## 🔐 Encrypted at source

Most "remote" panels terminate TLS at a server and hold your secrets there. Yantr doesn't have a server to hold them.

- **Your identity is Ed25519, generated in your browser.** The private key is stored only on your origin and never leaves it. Nodes are configured to trust exactly one admin key: yours.
- **Every command is sealed before it is sent.** Ed25519 keys are converted to X25519, an ECDH shared secret is derived, hashed with SHA-256, and the payload is encrypted with AES-256-GCM and a random nonce.
- **The relay is a dumb pipe.** It stores signed, encrypted events with short TTLs (2–30 minutes depending on type). It cannot read them, forge them, or replay them as someone else.
- **The node verifies, decrypts, executes, and encrypts the reply.** Same scheme in reverse. Snapshots, logs and command output come back sealed as well.
- **Payloads are padded** into fixed size buckets, so the relay learns even less from message sizes.

Lose the relay and you lose nothing but delivery. Lose your browser key and nothing can impersonate you. That is what "encrypted at source" means: the plaintext never exists anywhere but at your two endpoints.

---

## ✨ What you can do

- **Fleet overview** — every node, online state, CPU/memory/disk, uptime and alerts on one page.
- **Stacks** — deploy, update, redeploy, restart, pull, duplicate, rename, stop or delete Compose stacks, from templates or your own YAML.
- **Containers** — start, stop, restart, inspect, stats and live logs.
- **Container storage** — images and volumes: browse, purge unused, remove, export/import, scheduled backups, and a built-in volume file browser.
- **Sharing** — expose a stack through a Cloudflare quick tunnel (with email PIN protection) or a named tunnel, managed from the panel.
- **Live telemetry** — CPU, memory, disk I/O, network, temperatures and an hour of history per node.
- **Multi-relay failover** — the node keeps a relay list; if one is unreachable it moves to the next.
- **A real PWA** — installable, offline shell, dark/light themes, eight languages, command palette.

---

## 🚀 Quick start

**Requirements**

- **Node:** Linux with systemd and rootless Podman (`apt-get`, `dnf` or `pacman`). The installer sets up Podman, `podman-compose`, the user socket, lingering and a Quadlet unit for you.
- **Panel:** any modern browser. The panel is a static Vue PWA; host the built files anywhere (your laptop, a VPS, a static host).
- **Relay:** a reachable Rabta relay URL, such as `https://rabta.space` or `https://rabta.yantr.org`.

**1. Open the panel and create your identity.** On first visit it generates your Ed25519 keypair in the browser. Back it up from Settings.

**2. Add a relay.** Paste one or more relay URLs in Settings. The panel and your nodes use the same list.

**3. Install a node.** The panel prints the exact command. It looks like:

```bash
curl -fsSL https://yantr.org/install.sh | \
  PUBLIC_KEY=<your-panel-public-key> \
  BOOTSTRAP_NODES="https://rabta.space" \
  bash
```

Run it as your normal user, never with `sudo`. The node checks in over the relay and appears in the panel within seconds.

**4. Manage it from anywhere.** That's it. No port forwarding, no VPN, no dynamic DNS, no public IP.

The node image is published on GHCR:

```bash
podman pull ghcr.io/besoeasy/yantr:heatblast
```

Uninstall with the same script:

```bash
curl -fsSL https://yantr.org/install.sh | bash -s -- --uninstall
```

---

## 💬 Community

Issues and bug reports belong on [GitHub](https://github.com/besoeasy/yantr/issues) so they stay searchable and trackable.

- **App and template requests** — discuss what should land next.
- **Troubleshooting** — paste logs and say which version ran on which host.
- **Show and tell** — what you're running with Yantr.

---

## License

Yantr is licensed under the Apache License 2.0. See LICENSE and NOTICE.

The original developer is **Aman Singh**, also known as **Aman Singh Katal** ([besoeasy.com](https://besoeasy.com), [@besoeasy](https://github.com/besoeasy)).

---

<div align="center">
  <sub>Vue 3 · Go · Podman · Custom CSS</sub><br/><br/>
  <a href="https://yantr.org">yantr.org</a> · <a href="https://github.com/besoeasy/yantr/issues">Issues</a> · <a href="AGENTS.md">App Format Guide</a>
</div>
