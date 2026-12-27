<div align="center">

# yantr

**Stop renting your apps. Self-host in one command.**

Turn the machine you already own into a private app cloud — deploy 200+ self-hosted apps from your browser with no inbound port needed for remote management, no VPN, no domain, no cloud account, and no root Docker daemon.

**[Try it free →](https://yantr.org)** · **[⭐ Star on GitHub](https://github.com/besoeasy/yantr)**

*No signup · No credit card · ~64 MB RAM · Linux · macOS · Windows (WSL) · Android (Termux)*

![Yantr — Your nodes. Your keys. From anywhere.](ui/public/og-banner.png)

**203 app templates** · **9 locales** · **0 exposed ports to manage a node** · **~64 MB RAM** · **Rootless by design**

[![GitHub stars](https://img.shields.io/github/stars/besoeasy/yantr?style=flat-square&logo=github&label=stars&color=0a0a0a)](https://github.com/besoeasy/yantr/stargazers)
[![Podman](https://img.shields.io/badge/Podman-rootless-892ca0?style=flat-square&logo=podman&logoColor=white)](https://podman.io)
[![Platforms](https://img.shields.io/badge/Platforms-Linux%20%7C%20macOS%20%7C%20Windows%20%7C%20Android-0a0a0a?style=flat-square)](https://yantr.org)
[![Templates](https://img.shields.io/badge/Templates-catalog-10b981?style=flat-square)](https://github.com/besoeasy/yantr/tree/main/ui/public/templates)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![Vue 3](https://img.shields.io/badge/Vue-3-42b883?style=flat-square&logo=vue.js&logoColor=white)](https://vuejs.org)
[![License](https://img.shields.io/badge/License-Apache--2.0-blue?style=flat-square)](LICENSE)
[![Sponsor](https://img.shields.io/badge/Sponsor-GitHub-ea4aaa?style=flat-square&logo=githubsponsors&logoColor=white)](https://github.com/sponsors/besoeasy)
[![Website](https://img.shields.io/badge/Website-yantr.org-0a0a0a?style=flat-square)](https://yantr.org)

[Try it](#-try-it-in-60-seconds) · [Features](#-features) · [Yantr vs alternatives](#-yantr-vs-the-alternatives) · [Pick the right tool](#-pick-the-right-tool) · [Why rootless Podman](#-why-rootless-podman) · [Security](#-encrypted-at-source) · [Runs everywhere](#-runs-everywhere) · [Is Yantr for you?](#-is-yantr-for-you) · [FAQ](#faq) · [Sponsor](#-independent--free-forever)

</div>

> **Yantr is not a developer PaaS.** It doesn't build your code from Git. It's a private app cloud for running other people's apps — Immich, Jellyfin, Vaultwarden, Nextcloud and 200 more — on hardware you already own, managed from any browser, from anywhere, without opening your firewall.

---

## 🚀 Try it in 60 seconds

![Try Yantr in 60 seconds — open yantr.org, add a node, run the command](assets/readme/quickstart.svg)

1. Open **[yantr.org](https://yantr.org)** — your admin key is generated locally in your browser. There is no Yantr account and nothing to sign up for.
2. Click **Add node** and copy the one command it gives you.
3. Run it on your machine. Your node appears in the panel in seconds, and you can deploy your first app.

**What the one-command installer needs:** a systemd Linux host (Debian/Ubuntu, Fedora, or Arch — it uses `apt`/`dnf`/`pacman`), a normal non-root user with `sudo` for dependencies, and rootless Podman (`newuidmap`/`newgidmap` + subordinate UID/GIDs). It installs the node agent as a systemd `--user` **Quadlet** service with daily auto-update (opt out with `--no-auto-update`). On macOS and Windows, run the node inside a Linux VM (Podman Machine) or WSL2; Android/Termux setups are reported by the community. The panel itself runs in any modern browser on any device.

To remove a node later — your stacks are ordinary Podman containers and stay put:

```bash
curl -fsSL https://yantr.org/install.sh | bash -s -- --uninstall          # keep data
curl -fsSL https://yantr.org/install.sh | bash -s -- --uninstall --purge  # also delete the yantr_data volume
```

---

## ✨ Features

![Why Yantr — 200+ app templates, 0 inbound ports, 64 MB minimum RAM, 100% offline capable](assets/readme/features.svg)

### 203 apps, one click — secrets generated for you

![Featured Yantr templates — Immich, Nextcloud, Vaultwarden, Jellyfin, Uptime Kuma, Paperless-ngx, Gitea, and Actual Budget](assets/readme/featured-apps.svg)

- **Curated catalog, honestly sized** — 203 templates in [`ui/public/templates/`](https://github.com/besoeasy/yantr/tree/main/ui/public/templates) (Media 24 · AI 11 · Files 11 · Finance 10 · Development 10 · Productivity 9 · Monitoring 9 · Network 9 …), lazy-loaded, each with a detail page at `/templates/:slug` — or paste your own Compose YAML.
- **Single-column deploy studio** — toggle between **Configure** (ports, expiry, generated secrets) and **YAML** (live linter & formatter; the same compose rules run in the panel and on the node).
- **Auto-generated secrets** — templates declare `env_generators`, so strong URL/compose-safe passwords and keys are created in one click, masked by default, and visible in both modes.
- **Full lifecycle** — deploy, update, redeploy, restart, pull, duplicate, rename, inspect files, diff edits, stop, delete. Multiple installs of the same template are fine.

### Try any app for an hour, not a commitment

![Temporary stacks — deploy with generated secrets, use for 1 hour to 30 days, auto-cleanup](assets/readme/temporary.svg)

- **Temporary stacks with auto-expiry** — try an app for 1 hour to 30 days; when time is up the node tears it down itself. Evaluation without the "I'll cleanup later" guilt (and without a leftover container six months on).

### Reach your machines from anywhere — without exposing them

- **Zero inbound ports for management** — nodes only dial *out* to a relay; your admin key never leaves your browser. No port forwarding, no VPN concentrator, no DNS, no domain — works behind CGNAT, UniFi and Synology out of the box. (Each node also serves a small status page on your LAN at `:2468`; that's the only published port, and remote control never depends on it.)
- **Multi-relay failover** — panel and nodes share an admin-keyed relay ordering with sticky active relays, circuit breakers and health probes, so a dead relay is a non-event.
- **Share an app publicly, only when you mean to** — Cloudflare **Quick Tunnels** (public `trycloudflare.com` link in seconds, auto-expiring after 1–6 hours, optional visitor email PIN) or **Named Tunnels** on your own hostname, with log inspection and retry backoff.

![Cloudflare Quick and Named Tunnels — share a web port or your own hostname](assets/readme/tunnels.svg)

### Everything on your node, at a glance

- **Fleet overview (`/nodes`)** — every node's online state, CPU sparklines, live memory/disk meters, stack & container counts, relay status, update badges, quick filtering.
- **Containers** — start, stop, restart, inspect, live stats, log streaming, shell console.
- **Storage** — images and volumes with used/unused/dangling filters and bulk purge, plus an on-demand volume file browser (`dufs`) with optional sign-in.
- **Host vitals, 7 days deep** — one-minute rollups on disk (CPU, load, memory, swap, disk I/O, network, temperatures, fan speeds, PSI pressure stalls) served in paginated chunks; the panel caches ranges in IndexedDB for 30 days.
- **A real PWA** — installable offline shell, light & dark themes, 9 locales (`English`, `Español`, `Français`, `Deutsch`, `العربية`, `Русский`, `日本語`, `中文简体`, `中文繁體`). Only your identity key and relay list live in `localStorage`; everything else is bounded IndexedDB.
- **Cheap when idle** — event-only v2 protocol with tiny encrypted tips referencing chunked data events, stable ETag polling (304s), and single-tab relay polling via Web Locks. Forward-secret sessions: X25519 handshake, HKDF-SHA-256 directional keys, AES-256-GCM, replay windows.

[![If Yantr saves you a subscription, star the repo](assets/readme/star.svg)](https://github.com/besoeasy/yantr)

---

## ⚖️ Yantr vs the alternatives

Researched December 2026 from each project's own docs, pricing and repo. Minimums below are official vendor figures, not benchmarks — and Yantr's ~64 MB is the node agent's idle footprint, excluding the apps themselves.

### The developer PaaS tools — they deploy *your code*

| | **Yantr** | [**Coolify**](https://coolify.io) | [**Dokploy**](https://dokploy.com) | [**CapRover**](https://caprover.com) |
| --- | --- | --- | --- | --- |
| **Built to** | Run finished apps on machines you own | Push-to-deploy PaaS (Heroku/Vercel-style) | Push-to-deploy PaaS with AI compose help | One-click long-lived apps, minimal fuss |
| **You deploy** | Catalog templates & Compose YAML (prebuilt images) | Git apps, Dockerfiles, Compose, 360+ one-click services | Git/Dockerfile/Nixpacks/Buildpacks apps, Compose, 700+ templates claimed | Dockerfiles, Compose, one-click apps |
| **PR previews, rollbacks, domains+HTTPS, backups** | ❌ No — by design (see [Is Yantr for you?](#-is-yantr-for-you)) | ✅ All built in | ✅ All built in (Traefik + Let's Encrypt, S3 backups) | ✅ Domains/HTTPS built in |
| **Reaching the server** | Node dials out to an encrypted relay — **no inbound port, no SSH key on the server** | Dashboard SSHs to your servers; proxy ports open | Swarm/SSH to servers; dashboard on `:3000`, Traefik in front | Needs public IPv4, wildcard domain, inbound **80/443/3000** |
| **Official host minimum** | ~64 MB RAM agent, rootless Podman | 2 CPU · 2 GB RAM · 10 GB disk, root shell | ≥2 GB RAM · 30 GB disk recommended if building on the same host | ≥1 GiB RAM · 5 GiB disk |
| **Runtime** | Rootless **Podman** (daemonless) | Docker (root daemon) | Docker + Swarm + Traefik | Docker Swarm + nginx |
| **Licence / cost trap** | Apache-2.0, **no paid tiers, no per-node pricing** | Self-hosted free forever; Cloud from $5/mo base | Apache-2.0 outside `/proprietary`; Enterprise (SSO/SCIM/audit) is commercial; Cloud from $19.99/mo | Open source — read its licence appendix |
| **Maturity signal** | New (2026), solo-maintained | ~68k GitHub stars, large community | ~39k stars, very active | ~15k stars, around since 2017 |

### The host managers & personal-cloud OSes — they manage *a box*

| | **Yantr** | [**Portainer**](https://www.portainer.io) | [**Dockge**](https://github.com/louislam/dockge) | [**CasaOS**](https://www.casaos.io) / [**umbrelOS**](https://umbrel.com) |
| --- | --- | --- | --- | --- |
| **Built to** | A fleet of app nodes behind zero exposed ports | Manage existing Docker/Swarm/Kubernetes fleets | Edit & run Compose stacks, files stay on disk | Turn a box into a dedicated personal cloud |
| **Day-one job** | Add a node in 60 s, deploy from 203 templates | Connect endpoints you already run; bring your own stacks/apps | `docker compose up` with a nicer UI (default port 5001) | Flash/install an OS-style layer, then pick apps |
| **Remote access** | Outbound encrypted relay; panel is a static PWA anywhere | Server ports 9443/8000 open; agent port 9001 from server (Edge Agent needs none) | Panel lives on the Docker host — you arrange LAN/VPN/proxy access to reach it | Reachable on your network / your setup |
| **Runtime** | Rootless Podman only | Docker, Swarm, Kubernetes, Podman | Docker 20+ or Podman (`podman-docker`), Linux only | Docker apps on a dedicated OS layer |
| **App catalog** | 203 curated templates + custom Compose | None — it's a management UI | None — it's a Compose editor | Curated stores (umbrelOS: 400+ apps; CasaOS/ZimaOS lineage) |
| **Licence / cost trap** | Apache-2.0, no tiers | CE free; **Business Edition priced per node** (Starter from $1,045/yr) | MIT, free | Open source (hardware appliances sold separately by Umbrel from $499) |
| **Maturity signal** | New (2026), solo-maintained | ~39k stars, enterprise product since 2016 | ~25k stars, focused & loved | ~38k / ~13k stars, large install bases |

**The one-sentence difference:** Coolify & Dokploy turn a server into a place to deploy *your* code; Portainer & Dockge make *your* containers easier to drive; CasaOS/umbrelOS turn a box into *an appliance*. Yantr assumes the apps already exist as container images and the hardware already exists in your drawer — and removes the firewall, the domain, the VPN and the root daemon from between you and them.

---

## 🧭 Pick the right tool

- **Deploy your own app from Git, with preview deployments, custom domains, HTTPS and scheduled backups?** → **Coolify** or **Dokploy**. Yantr deliberately doesn't do this.
- **Already run Docker/Swarm/Kubernetes and need fleet governance — RBAC, SSO, audit logs?** → **Portainer** Business Edition.
- **Just want a clean editor for `compose.yaml` files on one host, files left on disk?** → **Dockge**. (Yantr is also Compose-native, but its files live in stacks on the node, not in an editor-first workflow.)
- **Want a spare box to become a photo/media appliance with a curated store — and you don't mind dedicating that box?** → **CasaOS/ZimaOS** or **umbrelOS**.
- **CLI-first, single-server, Heroku-style git push?** → **Dokku**; **Rails on bare metal over SSH, no dashboard at all?** → **Kamal**.
- **Want Immich/Jellyfin/Vaultwarden running on the Pi/NAS/laptop/phone you already own, reachable from anywhere with nothing exposed, offline if you want it?** → **Yantr**. That's the whole pitch.

---

## 🛡️ Why Rootless Podman

Most container UIs wrap Docker's root daemon and inherit all its baggage. Yantr is built around **rootless Podman** from day one:

| | Traditional Docker UI | Yantr on rootless Podman |
| --- | --- | --- |
| **Privileges** | Root daemon (`docker` group ≈ root) | Runs as your normal user in user namespaces |
| **Architecture** | Monolithic background daemon | Daemonless (`conmon`) — no single point of failure |
| **Service supervision** | Custom daemon state | The Yantr service is a systemd `--user` **Quadlet** unit — `journalctl --user -u yantr` just works |
| **Firewall** | Silently rewrites `iptables` / `nftables` | User networking — no host firewall rules rewritten |
| **Storage** | Root-owned `/var/lib/docker` | `~/.local/share/containers` — yours, no `sudo` |
| **Remote access** | Port forwarding, VPN, or vendor cloud | Outbound-only encrypted relay, nothing inbound |
| **Lock-in** | Proprietary formats & accounts | Plain OCI images & Compose YAML — remove Yantr and your stacks are still ordinary Podman containers |

Trade-off, stated plainly: a minority of Docker-first images assume root or host networking and won't run rootless without changes. That's the price of not handing a daemon root — and for the catalog-sized apps people actually self-host, it's rarely an issue.

**Yours, not rented.** Install Yantr on the machine you already use — Raspberry Pi, old laptop, mini PC, home server, VPS, Mac, Windows PC via WSL, or a spare Android phone. Your machine stays your machine.

---

## 🌍 Runs Everywhere

Not a Linux-server-only project and not locked to one box. If it can run rootless Podman, it can run a Yantr node — and the panel is a static PWA you control from any browser on any device.

![Yantr runs on Linux, macOS, Windows via WSL, Android via Termux, NAS appliances, and VPS hosts](assets/readme/platforms.svg)

Same core, same encrypted panel, same app catalog — whether it lives on a rack server, a matchbox SBC, a phone, or a desktop running WSL. Platform notes, so there are no surprises: the one-command installer targets **systemd Linux** (Debian/Ubuntu, Fedora, Arch); macOS/Windows nodes run the Linux node inside Podman Machine/WSL2; Termux installs are community setups.

### It runs on *that*?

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

## 🔐 Encrypted at Source

There is no Yantr server holding your keys or terminating TLS for you. The relay is a rendezvous point for opaque ciphertext — steal the relay, steal nothing readable.

![Yantr encrypted architecture — browser panel, opaque relay, rootless Podman node](assets/readme/architecture.svg)

- **Ed25519 identity in your browser** — generated locally via Web Crypto (`crypto.subtle`). Nodes trust exactly one admin public key: yours.
- **Forward-secret sessions** — ephemeral X25519 handshake with deterministic static keys, HKDF-SHA-256 directional keys, encrypted key confirmation, AES-256-GCM payloads, per-direction counters and a replay window.
- **Argon2id key backups** — export a password-protected backup (`yantr encrypted backup v2`, Argon2id `19 MiB`, `t=2`, `p=1`, AES-256-GCM). This backup is *the* credential — losing it and the browser profile means re-adding nodes under a new key. Treat it like a password-manager vault export.
- **Short-lived events** — commands expire in minutes (longer for `stack.*`), results in 10 min (30 min for `stack.*`), state tips/data in 20/40 min; large payloads are chunked and fetched by ID. A queued command that outlives its welcome is dropped, never executed late.
- **Node state is reconstructible** — container `yantr.*` labels are the source of truth; `/data` is a disposable cache a fresh agent can rebuild by rediscovering your stacks.

---

## 📡 Run 100% Offline

![Run Yantr 100% offline — browser panel, local Rabta relay, rootless Podman node](assets/readme/offline.svg)

Want zero internet dependency? Self-host a local **[Rabta](https://github.com/besoeasy/rabta)** relay on localhost or your LAN (there's a bundled `rabta` template), add its URL (e.g. `http://127.0.0.1:3232`) in Settings, and panel + nodes run entirely on your network. Deployed stacks are plain Podman containers, so they keep serving even while a relay is unreachable — management simply reconnects when it can.

---

## 📦 App Templates

All app templates live in **[`ui/public/templates/`](https://github.com/besoeasy/yantr/tree/main/ui/public/templates)** as flat `<slug>.yml` files indexed by `index.json` — 203 today, each lint-checked in CI (`cd ui && npm test && npm run build`). The `x-yantr` block in every template declares its name, tags, notes, published ports and auto-generated secrets; see **[AGENTS.md](AGENTS.md)** for the schema and contributor rules. Adding a good template is the single most useful contribution you can make.

---

## ❓ Is Yantr for you?

**Pick Yantr if:** you want finished apps (photos, media, passwords, finance, files, monitoring…) running on hardware you own; you're behind CGNAT or a hostile firewall; you don't have — or don't want — a domain, a VPS, a VPN, or a root daemon; you'd rather resurrect a drawer of old hardware than buy a server.

**Pick something else if:** you need git-push builds, PR previews, automated domain/TLS routing and scheduled backups (Coolify/Dokploy); multi-user RBAC/SSO/audit for a team (Portainer Business, Dokploy Enterprise); or a dedicated appliance OS with a photo-first experience (umbrelOS, CasaOS/ZimaOS).

Honest limits, upfront:

- **Single-admin key model.** One identity per fleet — no teams, roles or SSO. (The flip side: there's no user database to breach.)
- **Prebuilt images only.** Templates and custom Compose, not a build service. Deploying *your* code is a PaaS's job — see the table above.
- **No built-in reverse proxy.** Apps publish ports; reach them via LAN, the node page, your own proxy, or a Yantr Cloudflare tunnel.
- **Backups are yours.** Yantr protects your *key* with an encrypted export; app data/volumes back up like any container host's — schedule it yourself.
- **Young & solo-built.** Yantr launched in 2026. The architecture is deliberately conservative (stateless nodes, short-lived events, no server-side secrets), but expect rough edges and read release notes. Stars and issues genuinely steer the roadmap.

---

## FAQ

**Do I need a VPS, domain or VPN?** No. The panel is a static web app; nodes dial out to a relay. Default relays are hosted Rabta instances; point Settings at your own (LAN or public) Rabta to remove even that dependency.

**What if the relay or internet goes down?** Your apps keep running — they're ordinary Podman containers on the node. Panel management waits, fails over across relays, and reconnects. Commands that expire in the queue are discarded rather than executed late.

**Docker or Podman?** Podman, rootless — it's a design commitment, not a missing feature (see the table above). Apps are standard OCI images from any registry.

**Can I deploy my own app?** Yes — custom Compose YAML in the deploy studio's YAML mode, with the same linting and generated secrets. If you need your *unbuilt code* deployed from Git, that's Coolify/Dokploy territory.

**What does it cost?** Nothing, forever: Apache-2.0, no paid tiers, no per-node or per-seat pricing, no telemetry. Bring your own hardware and bandwidth; optional GitHub Sponsors if it saves you a subscription.

**I lost my browser/key. Now what?** Restore from your encrypted key backup. Without it, nodes can't trust a new panel key — re-run the installer on each node with the new panel's public key. Moral: keep the backup somewhere boring and safe, like your password manager.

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
