package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
)

// Link is a published port exposed in the node API payload.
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
	if state.Host.HostnameOverride != "" {
		hostname = state.Host.HostnameOverride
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
	nodeJSON := func(w http.ResponseWriter, r *http.Request) {
		state := a.Snapshot(r.Context())
		payload := struct {
			*State
			Links []Link `json:"links"`
		}{State: state, Links: Links(state, requestHostname(r))}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}
	mux.HandleFunc("GET /{$}", nodeJSON)
	mux.HandleFunc("GET /api/node", nodeJSON)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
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
	return mux
}
