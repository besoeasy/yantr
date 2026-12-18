package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
)

// Link is a port rendered on the node page.
type Link struct {
	Label         string `json:"label"`
	Protocol      string `json:"protocol"`
	ContainerPort int    `json:"container_port"`
	HostPort      int    `json:"host_port,omitempty"`
	Service       string `json:"service,omitempty"`
	Stack         string `json:"stack,omitempty"`
	URL           string `json:"url,omitempty"`
	Display       string `json:"display"`
}

// Links resolves the node's published ports from the snapshot and the request
// host, using x-yantr.ports metadata where available.
func Links(state *State, hostname string) []Link {
	if state == nil {
		return []Link{}
	}
	type key struct {
		service string
		port    uint16
	}
	metaPorts := map[key]struct {
		label    string
		protocol string
	}{}
	stackNames := map[string]string{}
	for _, st := range state.Stacks {
		stackNames[st.ProjectName] = st.Metadata.Name
		for _, p := range st.Metadata.Ports {
			if !p.Show {
				continue
			}
			metaPorts[key{service: p.Service, port: uint16(p.Port)}] = struct {
				label    string
				protocol string
			}{label: p.Label, protocol: p.Protocol}
		}
	}

	// Active internet sharing wins over the direct host port: the app is
	// loopback-bound, so the tunnel URL is the only working address.
	tunnels := map[key]TunnelInfo{}
	for _, t := range state.Tunnels {
		if t.Status == "active" && t.PublicURL != "" {
			tunnels[key{service: t.Service, port: uint16(t.ContainerPort)}] = t
		}
	}

	var links []Link
	used := map[string]bool{}
	makeLink := func(label, protocol string, hostPort, containerPort int, service, stack string) Link {
		proto := strings.ToLower(protocol)
		if proto == "" {
			proto = "tcp"
		}
		addr := net.JoinHostPort(hostname, fmt.Sprintf("%d", hostPort))
		l := Link{
			Label:         label,
			Protocol:      strings.ToUpper(protocol),
			ContainerPort: containerPort,
			HostPort:      hostPort,
			Service:       service,
			Stack:         stack,
		}
		switch proto {
		case "http":
			l.URL = "http://" + addr
			l.Display = l.URL
		case "https":
			l.URL = "https://" + addr
			l.Display = l.URL
		default:
			l.Display = addr
		}
		if l.Label == "" {
			l.Label = fmt.Sprintf("Port %d", hostPort)
		}
		return l
	}

	for _, c := range state.Containers {
		for _, pm := range c.Ports {
			if pm.HostPort == 0 {
				continue
			}
			k := fmt.Sprintf("%d/%d", pm.ContainerPort, pm.HostPort)
			if used[k] {
				continue
			}
			if mp, ok := metaPorts[key{service: c.Service, port: pm.ContainerPort}]; ok {
				used[k] = true
				link := makeLink(mp.label, mp.protocol, int(pm.HostPort), int(pm.ContainerPort), c.Service, stackNames[c.Stack])
				if t, ok := tunnels[key{service: c.Service, port: pm.ContainerPort}]; ok {
					link.URL = t.PublicURL
					link.Display = t.PublicURL
				}
				links = append(links, link)
			}
		}
	}
	for _, c := range state.Containers {
		for _, pm := range c.Ports {
			if pm.HostPort == 0 {
				continue
			}
			k := fmt.Sprintf("%d/%d", pm.ContainerPort, pm.HostPort)
			if used[k] {
				continue
			}
			used[k] = true
			label := c.Name
			if pm.ContainerPort > 0 {
				label = fmt.Sprintf("%s :%d", c.Name, pm.ContainerPort)
			}
			links = append(links, makeLink(label, pm.Protocol, int(pm.HostPort), int(pm.ContainerPort), c.Service, stackNames[c.Stack]))
		}
	}
	sort.Slice(links, func(i, j int) bool {
		if links[i].Label != links[j].Label {
			return links[i].Label < links[j].Label
		}
		return links[i].HostPort < links[j].HostPort
	})
	if links == nil {
		links = []Link{}
	}
	return links
}

var pageTemplate = template.Must(template.New("node").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.State.NodeName}} · yantr</title>
<style>
@font-face {
  font-family: 'Geist Variable';
  font-style: normal;
  font-display: swap;
  font-weight: 100 900;
  src: url('/assets/geist.woff2') format('woff2-variations');
}
:root {
  color-scheme: light;
  --bg: #ffffff;
  --panel: #fafafa;
  --panel-2: #f4f4f4;
  --border: #e5e5e5;
  --border-strong: #0a0a0a;
  --text: #0a0a0a;
  --muted: #737373;
  --subtle: #a3a3a3;
  --ok: #10b981;
  --danger: #dc2626;
  --radius: 2px;
  --font-ui: 'Geist Variable', -apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif;
  --font-mono: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
@media (prefers-color-scheme: dark) {
  :root {
    color-scheme: dark;
    --bg: #0a0a0a;
    --panel: #101010;
    --panel-2: #161616;
    --border: #262626;
    --border-strong: #fafafa;
    --text: #fafafa;
    --muted: #a3a3a3;
    --subtle: #737373;
    --ok: #34d399;
    --danger: #f87171;
  }
}
html { font-size: clamp(18px, 0.5vw + 11px, 24px); }
@media (max-width: 640px) { html { font-size: 17px; } }
* { box-sizing: border-box; }
html, body { margin: 0; background: var(--bg); color: var(--text); }
body {
  font-family: var(--font-ui);
  font-variant-numeric: tabular-nums;
  -webkit-font-smoothing: antialiased;
  -moz-osx-font-smoothing: grayscale;
  font-size: 0.8125rem;
  line-height: 1.5;
  transition: background-color 0.2s, color 0.2s;
}
a { color: inherit; }
a:focus-visible, button:focus-visible { outline: 2px solid var(--text); outline-offset: 2px; }
h1, h3, p { margin: 0; }
ul { list-style: none; margin: 0; padding: 0; }
.muted { color: var(--muted); }

.page {
  max-width: 1080px;
  margin: 0 auto;
  padding: 36px 34px 48px;
  display: flex;
  flex-direction: column;
  gap: 22px;
}
.page-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-end;
  gap: 16px;
  flex-wrap: wrap;
  padding-bottom: 18px;
  border-bottom: 1px solid var(--border);
}
.eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
  font-size: max(10.5px, 0.59375rem);
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--muted);
}
.live-dot {
  display: inline-block;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--ok);
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.15);
  animation: ping 2.4s ease-in-out infinite;
  flex: none;
}
@keyframes ping {
  0%, 100% { box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.15); }
  50% { box-shadow: 0 0 0 6px rgba(16, 185, 129, 0.04); }
}
h1 {
  font-size: 2.5rem;
  font-weight: 600;
  letter-spacing: -0.05em;
  line-height: 1.02;
}
.page-sub {
  margin-top: 10px;
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 0.71875rem;
  color: var(--muted);
}
.version { color: var(--text); font-weight: 500; }
.fp {
  display: inline-flex;
  align-items: center;
  font-size: max(10.5px, 0.5625rem);
  color: var(--muted);
  background: var(--panel);
  border: 1px solid var(--border);
  padding: 2px 6px;
  border-radius: var(--radius);
  letter-spacing: 0.02em;
}
.head-side { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.updated {
  font-size: max(10.5px, 0.5625rem);
  color: var(--subtle);
  letter-spacing: 0.02em;
}
.gh {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 11px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius);
  background: var(--text);
  color: var(--bg);
  text-decoration: none;
  font-size: max(10.5px, 0.5625rem);
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  white-space: nowrap;
  transition: opacity 0.16s ease, transform 0.16s ease;
}
.gh:hover { opacity: 0.82; transform: translateY(-1px); }
.gh:active { transform: translateY(0); }
.gh svg { flex: none; }

.card {
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--bg);
  padding: 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  transition: border-color 0.18s ease;
}
.card:hover { border-color: var(--border-strong); }
.sec-head { display: flex; justify-content: space-between; align-items: center; gap: 10px; flex-wrap: wrap; }
h3 {
  font-size: max(10.5px, 0.59375rem);
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--muted);
  display: inline-flex;
  align-items: center;
  gap: 7px;
}

.stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1px;
  background: var(--border);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  overflow: hidden;
}
.stat { background: var(--bg); padding: 18px; min-width: 0; transition: background 0.18s ease; }
.stat:hover { background: var(--panel); }
.stat .k {
  font-size: max(10.5px, 0.5625rem);
  font-weight: 700;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--muted);
}
.stat .v {
  margin-top: 7px;
  font-size: 1.4375rem;
  font-weight: 500;
  letter-spacing: -0.05em;
  line-height: 1.15;
  display: flex;
  align-items: baseline;
  gap: 5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.stat .v.sm { font-size: 1.05rem; letter-spacing: -0.04em; }
.stat .v small { font-size: 0.65625rem; font-weight: 500; color: var(--muted); letter-spacing: 0; }
.stat .note {
  margin-top: 4px;
  font-size: max(10.5px, 0.5625rem);
  color: var(--subtle);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.stat .note.mono { font-family: var(--font-mono); }
.bar { height: 4px; background: var(--panel-2); border-radius: 999px; overflow: hidden; margin-top: 10px; }
.bar > i { display: block; height: 100%; width: 0; background: var(--text); border-radius: inherit; transition: width 0.6s ease; }
#lv-cpu-spark { width: 100%; height: 34px; display: block; margin-top: 10px; }

li.row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  padding: 10px 8px;
  margin: 0 -8px;
  border-bottom: 1px solid var(--border);
  border-radius: var(--radius);
  transition: background 0.16s ease;
}
li.row:last-child { border-bottom: 0; }
li.row:hover { background: var(--panel); }
.row-main { min-width: 0; }
.row-title {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 0.75rem;
  font-weight: 600;
  min-width: 0;
}
.cname { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.row-sub { margin-top: 3px; font-size: max(10.5px, 0.5625rem); color: var(--muted); }
.row-meta {
  font-family: var(--font-mono);
  font-size: max(10.5px, 0.5625rem);
  color: var(--muted);
  white-space: nowrap;
  text-align: right;
}
.dot { display: inline-block; width: 6px; height: 6px; border-radius: 50%; background: var(--ok); flex: none; }
.dot.off { background: var(--subtle); }

.port-link {
  font-family: var(--font-mono);
  font-size: max(10.5px, 0.59375rem);
  color: var(--text);
  text-decoration: none;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  padding: 3px 7px;
  background: var(--panel);
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: border-color 0.16s ease, background 0.16s ease;
}
.port-link:hover { border-color: var(--text); background: var(--bg); }

.keybox {
  margin: 0;
  padding: 12px;
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  font-family: var(--font-mono);
  font-size: max(10.5px, 0.59375rem);
  line-height: 1.65;
  color: var(--muted);
  word-break: break-all;
  white-space: pre-wrap;
}
.copy-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 8px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--bg);
  color: var(--muted);
  font-family: var(--font-ui);
  font-size: max(10.5px, 0.53125rem);
  font-weight: 500;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  cursor: pointer;
  transition: border-color 0.16s ease, color 0.16s ease;
}
.copy-btn:hover { border-color: var(--text); color: var(--text); }

.facts {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 1px;
  background: var(--border);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  overflow: hidden;
}
.fact { background: var(--bg); padding: 16px 18px; min-width: 0; transition: background 0.18s ease; }
.fact:hover { background: var(--panel); }
.fact-k {
  font-size: max(10.5px, 0.5625rem);
  font-weight: 700;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--muted);
}
.fact-v {
  margin-top: 7px;
  font-size: 1.4375rem;
  font-weight: 500;
  letter-spacing: -0.05em;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.fact-v.os { font-size: 1.05rem; letter-spacing: -0.04em; padding-top: 0.32rem; }
.error-note { margin: 0; font-size: 0.625rem; color: var(--muted); }

.foot {
  margin-top: 4px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  padding-top: 16px;
  border-top: 1px solid var(--border);
  font-size: max(10.5px, 0.5625rem);
  color: var(--subtle);
  letter-spacing: 0.02em;
}
.foot a { color: var(--muted); text-decoration: none; border-bottom: 1px solid var(--border); transition: color 0.16s ease, border-color 0.16s ease; }
.foot a:hover { color: var(--text); border-color: var(--text); }

@media (max-width: 860px) { .stats { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 760px) { .facts { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 640px) {
  .page { padding: 22px 14px 36px; gap: 16px; }
  h1 { font-size: 2.25rem; }
}
@media (max-width: 560px) {
  li.row { flex-direction: column; align-items: flex-start; gap: 6px; }
  .row-meta { text-align: left; white-space: normal; }
  .port-link { white-space: normal; word-break: break-all; }
  .card { padding: 16px; }
}
@media (max-width: 480px) { .stats { grid-template-columns: 1fr; } }
@media (prefers-reduced-motion: reduce) {
  .live-dot { animation: none; }
  .bar > i, .stat, .card, li.row, .port-link, .copy-btn, .gh { transition: none; }
}
</style>
</head>
<body>
<main class="page">
  <div class="page-head">
    <div>
      <div class="eyebrow"><span class="live-dot" aria-hidden="true"></span>Live status</div>
      <h1>{{.State.NodeName}}</h1>
      <p class="page-sub">
        <span>yantr node <span class="version">{{.State.Version}}</span></span>
        <span class="fp" title="Node fingerprint">{{.State.Fingerprint}}</span>
      </p>
    </div>
    <div class="head-side">
      <a class="gh" href="/rabta/" aria-label="Rabta relay dashboard">
        <svg viewBox="0 0 16 16" width="13" height="13" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><circle cx="8" cy="8" r="1.4" fill="currentColor" stroke="none"/><path d="M4.9 4.9a4.4 4.4 0 0 0 0 6.2M11.1 4.9a4.4 4.4 0 0 1 0 6.2M2.7 2.7a7.5 7.5 0 0 0 0 10.6M13.3 2.7a7.5 7.5 0 0 1 0 10.6"/></svg>
        <span>Rabta</span>
      </a>
      <a class="gh" href="https://github.com/besoeasy/yantr" target="_blank" rel="noopener noreferrer" aria-label="yantr on GitHub">
        <svg viewBox="0 0 16 16" width="13" height="13" aria-hidden="true" fill="currentColor"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8z"/></svg>
        <span>GitHub</span>
      </a>
      <span class="badge" id="lv-podman">
        <span class="dot {{if not .State.Host.PodmanOK}}off{{end}}" id="lv-podman-dot"></span>
        <span id="lv-podman-text">{{if .State.Host.PodmanOK}}Podman {{.State.Host.PodmanVersion}}{{else}}Podman unavailable{{end}}</span>
      </span>
      <span class="updated" id="lv-updated">polling /api/node every 2s</span>
    </div>
  </div>

  <section class="stats" aria-label="Live status metrics">
    <div class="stat">
      <div class="k">CPU</div>
      <div class="v" id="lv-cpu">{{printf "%.1f" .State.Host.CPUPercent}}%</div>
      <div class="bar"><i id="lv-cpu-bar"></i></div>
      <canvas id="lv-cpu-spark" width="240" height="34" aria-hidden="true"></canvas>
    </div>
    <div class="stat">
      <div class="k">Load 1m / 5m / 15m</div>
      <div class="v sm" id="lv-load">{{printf "%.2f" .State.Host.Load1}} <small>/ {{printf "%.2f" .State.Host.Load5}} / {{printf "%.2f" .State.Host.Load15}}</small></div>
      <div class="note" id="lv-cpus">{{.State.Host.CPUs}} threads</div>
    </div>
    <div class="stat">
      <div class="k">Memory</div>
      <div class="v sm" id="lv-ram">—</div>
      <div class="bar"><i id="lv-ram-bar"></i></div>
      <div class="note" id="lv-swap"></div>
    </div>
    <div class="stat">
      <div class="k">Network ↓ / ↑</div>
      <div class="v sm" id="lv-net-rx">—</div>
      <div class="note mono" id="lv-net-tx"></div>
      <div class="note" id="lv-ifaces"></div>
    </div>
    <div class="stat">
      <div class="k">Disk</div>
      <div class="v sm" id="lv-disk">—</div>
      <div class="bar"><i id="lv-disk-bar"></i></div>
      <div class="note" id="lv-disk-mount"></div>
    </div>
    <div class="stat">
      <div class="k">Uptime</div>
      <div class="v" id="lv-uptime">—</div>
      <div class="note" id="lv-os">{{.State.Host.OSName}} · {{.State.Host.Kernel}}</div>
    </div>
  </section>

  <section class="card">
    <div class="sec-head">
      <h3>Containers</h3>
      <span class="updated">running &amp; stopped</span>
    </div>
    <ul id="lv-containers"><li class="row"><span class="muted">Loading…</span></li></ul>
  </section>

  <section class="card">
    <div class="sec-head">
      <h3>Node public key</h3>
      <button type="button" class="copy-btn" id="lv-copy-key">Copy key</button>
    </div>
    <pre class="keybox" id="lv-node-key">{{.State.NodeID}}</pre>
  </section>

  <section class="card">
    <div class="sec-head">
      <h3>Open ports</h3>
      <span class="updated">{{len .Links}} published</span>
    </div>
    {{if .Links}}
    <ul>
      {{range .Links}}
      <li class="row">
        <div class="row-main">
          <div class="row-title">{{.Label}}</div>
          <div class="row-sub">{{if .Stack}}{{.Stack}} · {{end}}{{.Protocol}} :{{.HostPort}} → {{.ContainerPort}}</div>
        </div>
        {{if .URL}}<a class="port-link" href="{{.URL}}" target="_blank" rel="noopener noreferrer">{{.Display}}</a>{{else}}<span class="row-meta">{{.Display}}</span>{{end}}
      </li>
      {{end}}
    </ul>
    {{else}}
    <p class="muted">No published ports.</p>
    {{end}}
  </section>

  <section class="card">
    <div class="sec-head">
      <h3>Node</h3>
      <span class="updated">agent summary</span>
    </div>
    <div class="facts">
      <div class="fact"><div class="fact-k">Stacks</div><div class="fact-v" id="lv-nstacks">{{len .State.Stacks}}</div></div>
      <div class="fact"><div class="fact-k">Containers</div><div class="fact-v" id="lv-ncontainers">{{len .State.Containers}}</div></div>
      <div class="fact"><div class="fact-k">CPUs</div><div class="fact-v">{{.State.Host.CPUs}}</div></div>
      <div class="fact"><div class="fact-k">OS</div><div class="fact-v os">{{.State.Host.OS}}/{{.State.Host.Arch}}</div></div>
    </div>
    {{if .State.Host.PodmanError}}<p class="error-note">{{.State.Host.PodmanError}}</p>{{end}}
  </section>

  <footer class="foot">
    <span>Read-only node page · manage this node from your yantr panel</span>
    <a href="https://github.com/besoeasy/yantr" target="_blank" rel="noopener noreferrer">besoeasy/yantr</a>
  </footer>
</main>
<script>
(function () {
  var prevNet = null, prevAt = 0, cpuHist = [];
  function $(id) { return document.getElementById(id); }
  function fmtBytes(n) {
    n = Number(n) || 0;
    var u = ['B', 'KiB', 'MiB', 'GiB', 'TiB'], i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return n.toFixed(i ? 1 : 0) + ' ' + u[i];
  }
  function fmtUptime(s) {
    s = Math.floor(Number(s) || 0);
    var d = Math.floor(s / 86400), h = Math.floor((s % 86400) / 3600), m = Math.floor((s % 3600) / 60);
    if (d) return d + 'd ' + h + 'h';
    if (h) return h + 'h ' + m + 'm';
    return m + 'm';
  }
  function bar(id, pct) {
    var el = $(id);
    if (el) el.style.width = Math.max(0, Math.min(100, pct || 0)) + '%';
  }
  function drawSpark() {
    var c = $('lv-cpu-spark');
    if (!c) return;
    var dpr = window.devicePixelRatio || 1;
    var w = c.clientWidth || 240, h = 34;
    if (c.width !== Math.round(w * dpr) || c.height !== Math.round(h * dpr)) {
      c.width = Math.round(w * dpr);
      c.height = Math.round(h * dpr);
    }
    var x = c.getContext('2d');
    if (!x) return;
    x.setTransform(dpr, 0, 0, dpr, 0, 0);
    x.clearRect(0, 0, w, h);
    if (cpuHist.length < 2) return;
    var max = 10;
    cpuHist.forEach(function (v) { if (v > max) max = v; });
    max = Math.ceil(max);
    var pts = cpuHist.map(function (v, i) {
      return [(i / (cpuHist.length - 1)) * w, h - 2 - (v / max) * (h - 4)];
    });
    var style = getComputedStyle(document.documentElement);
    var stroke = style.getPropertyValue('--text').trim() || '#0a0a0a';
    x.beginPath();
    x.moveTo(pts[0][0], h);
    pts.forEach(function (p) { x.lineTo(p[0], p[1]); });
    x.lineTo(pts[pts.length - 1][0], h);
    x.closePath();
    x.globalAlpha = 0.07;
    x.fillStyle = stroke;
    x.fill();
    x.globalAlpha = 1;
    x.beginPath();
    pts.forEach(function (p, i) { if (i === 0) x.moveTo(p[0], p[1]); else x.lineTo(p[0], p[1]); });
    x.strokeStyle = stroke;
    x.lineWidth = 1.5;
    x.lineJoin = 'round';
    x.lineCap = 'round';
    x.stroke();
  }
  function renderContainers(list) {
    var ul = $('lv-containers');
    if (!ul) return;
    ul.textContent = '';
    if (!list || !list.length) {
      var empty = document.createElement('li');
      empty.className = 'row';
      var span = document.createElement('span');
      span.className = 'muted';
      span.textContent = 'No containers.';
      empty.appendChild(span);
      ul.appendChild(empty);
      return;
    }
    list.forEach(function (c) {
      var li = document.createElement('li');
      li.className = 'row';
      var left = document.createElement('div');
      left.className = 'row-main';
      var title = document.createElement('div');
      title.className = 'row-title';
      var dot = document.createElement('span');
      dot.className = 'dot' + (String(c.state || '').toLowerCase() === 'running' ? '' : ' off');
      var name = document.createElement('span');
      name.className = 'cname';
      name.textContent = c.service || c.name || c.id || 'container';
      title.appendChild(dot);
      title.appendChild(name);
      left.appendChild(title);
      var subText = c.stack || c.image || '';
      if (subText) {
        var st = document.createElement('div');
        st.className = 'row-sub';
        st.textContent = subText;
        left.appendChild(st);
      }
      var meta = document.createElement('div');
      meta.className = 'row-meta';
      if (c.stats) {
        meta.textContent = Number(c.stats.cpu_percent || 0).toFixed(1) + '% CPU · ' + fmtBytes(c.stats.mem_usage_bytes || 0) + ' RAM';
      } else {
        meta.textContent = c.state || '';
      }
      li.appendChild(left);
      li.appendChild(meta);
      ul.appendChild(li);
    });
  }
  function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) return navigator.clipboard.writeText(text);
    return new Promise(function (resolve, reject) {
      var ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      try {
        if (document.execCommand('copy')) resolve(); else reject(new Error('copy failed'));
      } catch (e) { reject(e); }
      document.body.removeChild(ta);
    });
  }
  var copyBtn = $('lv-copy-key');
  if (copyBtn) copyBtn.addEventListener('click', function () {
    var keyEl = $('lv-node-key');
    var text = keyEl ? keyEl.textContent.trim() : '';
    if (!text) return;
    copyText(text).then(function () {
      copyBtn.textContent = 'Copied';
      setTimeout(function () { copyBtn.textContent = 'Copy key'; }, 1600);
    }).catch(function () {});
  });
  async function poll() {
    try {
      var r = await fetch('/api/node', { cache: 'no-store' });
      if (!r.ok) throw new Error('bad status');
      var s = await r.json();
      var h = s.host || {};
      var now = Date.now();

      var cpu = Number(h.cpu_percent || 0);
      var cpuEl = $('lv-cpu');
      if (cpuEl) cpuEl.textContent = cpu.toFixed(1) + '%';
      bar('lv-cpu-bar', cpu);
      cpuHist.push(cpu);
      if (cpuHist.length > 60) cpuHist.shift();
      drawSpark();

      var loadEl = $('lv-load');
      if (loadEl) loadEl.textContent = [h.load1, h.load5, h.load15].map(function (v) { return Number(v || 0).toFixed(2); }).join(' / ');

      var totalKb = Number(h.mem_total_kb || 0), availKb = Number(h.mem_available_kb || 0);
      if (totalKb > 0) {
        var used = Math.max(0, (totalKb - availKb) * 1024);
        var ramEl = $('lv-ram');
        if (ramEl) ramEl.textContent = fmtBytes(used) + ' / ' + fmtBytes(totalKb * 1024);
        bar('lv-ram-bar', (used / (totalKb * 1024)) * 100);
      }
      var swapTotal = Number(h.swap_total_kb || 0), swapEl = $('lv-swap');
      if (swapEl) swapEl.textContent = swapTotal > 0
        ? 'swap ' + fmtBytes(Number(h.swap_used_kb || 0) * 1024) + ' / ' + fmtBytes(swapTotal * 1024)
        : 'no swap';

      var rxEl = $('lv-net-rx'), txEl = $('lv-net-tx');
      if (prevNet && now > prevAt) {
        var dt = (now - prevAt) / 1000;
        var rxRate = Math.max(0, (Number(h.net_rx_bytes || 0) - prevNet.rx) / dt);
        var txRate = Math.max(0, (Number(h.net_tx_bytes || 0) - prevNet.tx) / dt);
        if (rxEl) rxEl.textContent = '↓ ' + fmtBytes(rxRate) + '/s';
        if (txEl) txEl.textContent = '↑ ' + fmtBytes(txRate) + '/s';
      } else {
        if (rxEl) rxEl.textContent = '↓ ' + fmtBytes(h.net_rx_bytes || 0);
        if (txEl) txEl.textContent = '↑ ' + fmtBytes(h.net_tx_bytes || 0);
      }
      prevNet = { rx: Number(h.net_rx_bytes || 0), tx: Number(h.net_tx_bytes || 0) };
      prevAt = now;
      var ifEl = $('lv-ifaces');
      if (ifEl) ifEl.textContent = (h.net_interfaces || []).map(function (i) { return i.name; }).filter(Boolean).join(', ');

      var diskTotal = Number(h.disk_total_bytes || 0), diskUsed = Number(h.disk_used_bytes || 0);
      if (diskTotal > 0) {
        var diskEl = $('lv-disk');
        if (diskEl) diskEl.textContent = fmtBytes(diskUsed) + ' / ' + fmtBytes(diskTotal);
        bar('lv-disk-bar', (diskUsed / diskTotal) * 100);
      }
      var mountEl = $('lv-disk-mount');
      if (mountEl) mountEl.textContent = h.disk_mount || '';

      var upEl = $('lv-uptime');
      if (upEl) upEl.textContent = fmtUptime(h.uptime_sec);

      var badgeText = $('lv-podman-text');
      var badgeDot = $('lv-podman-dot');
      if (badgeText) badgeText.textContent = h.podman_ok ? 'Podman ' + (h.podman_version || '') : 'Podman unavailable';
      if (badgeDot) badgeDot.className = 'dot' + (h.podman_ok ? '' : ' off');

      var ns = $('lv-nstacks');
      if (ns) ns.textContent = String((s.stacks || []).length);
      var nc = $('lv-ncontainers');
      if (nc) nc.textContent = String((s.containers || []).length);

      renderContainers(s.containers || []);

      var upd = $('lv-updated');
      if (upd) upd.textContent = 'updated ' + new Date().toLocaleTimeString();
    } catch (e) {
      var upd2 = $('lv-updated');
      if (upd2) upd2.textContent = 'API unreachable — retrying…';
    }
  }
  poll();
  setInterval(poll, 2000);
})();
</script>
</body>
</html>
`))

func requestHostname(r *http.Request) string {
	h := r.Host
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	if h == "" {
		h = "localhost"
	}
	return h
}

// Handler returns the read-only HTTP surface of the node.
func Handler(a *Agent) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		state := a.Snapshot(r.Context())
		links := Links(state, requestHostname(r))
		data := struct {
			State *State
			Links []Link
		}{State: state, Links: links}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := pageTemplate.Execute(w, data); err != nil {
			http.Error(w, "render error", http.StatusInternalServerError)
		}
	})
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /assets/geist.woff2", serveGeistFont)
	mux.HandleFunc("GET /api/node", func(w http.ResponseWriter, r *http.Request) {
		state := a.Snapshot(r.Context())
		payload := struct {
			*State
			Links []Link `json:"links"`
		}{State: state, Links: Links(state, requestHostname(r))}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	})
	mux.HandleFunc("GET /api/ports/used", func(w http.ResponseWriter, r *http.Request) {
		result, err := a.listUsedHostPorts(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
	mux.HandleFunc("POST /api/ports/suggest", func(w http.ResponseWriter, r *http.Request) {
		var args PortSuggestArgs
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
			if err := json.NewDecoder(r.Body).Decode(&args); err != nil && !errors.Is(err, io.EOF) {
				http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
				return
			}
		}
		result, err := a.suggestHostPorts(r.Context(), args)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
	mountRabtaProxy(mux, rabtaTarget)
	return mux
}
