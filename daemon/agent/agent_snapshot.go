package agent

import (
	"context"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/besoeasy/yantr/daemon/compose"
	"github.com/besoeasy/yantr/daemon/podman"
	"github.com/besoeasy/yantr/daemon/rabta"
)

func nodeDisplayName(pubHex string) string {
	key := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(pubHex)), "ed25519:")
	if key == "" {
		return "node"
	}
	if len(key) <= 5 {
		return key
	}
	return key[len(key)-5:]
}

func (a *Agent) Snapshot(ctx context.Context) *State {
	host := a.hostInfo(ctx)
	containers, err := a.Podman.Containers(ctx)
	if err != nil {
		if host.PodmanError == "" {
			host.PodmanError = err.Error()
		}
		host.PodmanOK = false
		containers = []ContainerInfo{}
	}
	if containers == nil {
		containers = []ContainerInfo{}
	}
	a.attachContainerStats(ctx, containers)
	stacks, _ := a.Stacks.List()
	annotateStacks(stacks, containers)
	bindings := a.allProxyBindings()
	var tunnels []TunnelInfo
	for i := range stacks {
		if b, ok := bindings[stacks[i].ID]; ok {
			ti := a.tunnelInfoFor(stacks[i].ID, b)
			stacks[i].Proxy = ti
			// Keep cloudflared log lines only on stacks[].proxy so State does
			// not serialize the same up-to-20KB buffer twice per tunnel.
			summary := *ti
			summary.Lines = nil
			tunnels = append(tunnels, summary)
		}
	}
	relayRev := a.relayRevValue()
	relays := []string{}
	activeRelay := ""
	var relayHealth []rabta.RelayHealthInfo
	if a.Relays != nil {
		if list := a.Relays.Relays(); list != nil {
			relays = list
		}
		activeRelay = a.Relays.ActiveRelay()
		relayHealth = a.Relays.Health()
	}
	state := &State{
		RelayRev:      relayRev,
		Relays:        relays,
		ActiveRelay:   activeRelay,
		RelayHealth:   relayHealth,
		NodeID:        a.ID.PubHex,
		NodeName:      nodeDisplayName(a.ID.PubHex),
		Fingerprint:   a.ID.Fingerprint(),
		Version:       a.Version,
		BuildTime:     a.BuildTime,
		UpdatedAt:     nowUnix(),
		Host:          host,
		Containers:    containers,
		Stacks:        stacks,
		Browsers:      a.reconcileBrowsers(ctx),
		Tunnels:       tunnels,
		CloudflaredOK: a.cloudflaredOK,
		Op:            a.opSnapshot(),
	}
	a.mu.Lock()
	a.lastState = state
	a.mu.Unlock()
	return state
}

// LastState returns the most recent snapshot, building one if none exists.
func (a *Agent) LastState(ctx context.Context) *State {
	a.mu.Lock()
	s := a.lastState
	a.mu.Unlock()
	if s != nil {
		return s
	}
	return a.Snapshot(ctx)
}

func annotateStacks(stacks []StackInfo, containers []ContainerInfo) {
	byProject := map[string][]ContainerInfo{}
	for _, c := range containers {
		project := c.Stack
		if c.Labels != nil && c.Labels[compose.StackManagedLabel] == "true" && c.Labels[compose.StackIDLabel] != "" {
			project = ProjectName(c.Labels[compose.StackIDLabel])
		}
		if project != "" {
			byProject[project] = append(byProject[project], c)
		}
	}
	for i := range stacks {
		list := byProject[stacks[i].ProjectName]
		stacks[i].Containers = len(list)
		running := 0
		for _, c := range list {
			if strings.EqualFold(c.State, "running") {
				running++
			}
		}
		stacks[i].Running = running
		switch {
		case len(list) == 0:
			stacks[i].Status = "stopped"
		case running == len(list):
			stacks[i].Status = "running"
		case running == 0:
			stacks[i].Status = "stopped"
		default:
			stacks[i].Status = "partial"
		}
	}
}

// hostHostname prefers the host's hostname over the container's own when the
// host root is mounted. The agent container normally uses the default Podman
// network so only port 2468 is published, which means os.Hostname would return
// the container ID instead of the machine name the panel links to.
func hostHostname() string {
	for _, path := range []string{"/host/proc/sys/kernel/hostname", "/host/etc/hostname"} {
		if b, err := os.ReadFile(path); err == nil {
			if name := strings.TrimSpace(string(b)); name != "" {
				return name
			}
		}
	}
	host, _ := os.Hostname()
	return host
}

func (a *Agent) hostInfo(ctx context.Context) HostInfo {
	detected := hostHostname()
	host := a.Name
	if host == "" {
		host = detected
	}
	net := a.networkSnapshot()
	if net.Hostname != "" {
		host = net.Hostname
	}
	detectedLAN := ""
	if a.detectLANIP != nil {
		detectedLAN = a.detectLANIP()
	}
	lanIP := net.LANIP
	if lanIP == "" {
		lanIP = detectedLAN
	}
	h := HostInfo{
		Hostname:         host,
		DetectedHostname: detected,
		HostnameOverride: net.Hostname,
		LANIP:            lanIP,
		LANIPOverride:    net.LANIP,
		DetectedLANIP:    detectedLAN,
		InternetIP:       net.InternetIP,
		OS:               runtime.GOOS,
		Arch:             runtime.GOARCH,
		CPUs:             runtime.NumCPU(),
		HostPodmanSocket: podman.HostSocket(),
		AutoUpdate:       strings.TrimSpace(os.Getenv("AUTO_UPDATE")),
	}
	m := a.metrics.collect()
	if m.CPUs > 0 {
		h.CPUs = m.CPUs
	}
	h.OSName = m.OSName
	h.Kernel = m.Kernel
	h.CPUModel = m.CPUModel
	h.CPUPercent = m.CPUPercent
	h.Load1 = m.Load1
	h.Load5 = m.Load5
	h.Load15 = m.Load15
	h.UptimeSec = m.UptimeSec
	h.MemTotalKB = m.MemTotalKB
	h.MemAvailableKB = m.MemAvailableKB
	h.SwapTotalKB = m.SwapTotalKB
	h.SwapUsedKB = m.SwapUsedKB
	h.CachedKB = m.CachedKB
	h.DiskMount = m.DiskMount
	h.DiskFS = m.DiskFS
	h.DiskTotalBytes = m.DiskTotalBytes
	h.DiskUsedBytes = m.DiskUsedBytes
	h.DiskFreeBytes = m.DiskFreeBytes
	h.DiskReadBytes = m.DiskReadBytes
	h.DiskWriteBytes = m.DiskWriteBytes
	h.NetRxBytes = m.NetRxBytes
	h.NetTxBytes = m.NetTxBytes
	h.NetInterfaces = m.NetInterfaces
	h.Disks = m.Disks
	h.DiskIODevices = m.DiskIODevices
	h.TempC = m.TempC
	h.FanRPM = m.FanRPM
	h.Sensors = m.Sensors
	h.Pressure = m.Pressure
	h.GPUs = m.GPUs
	h.VM = m.VM
	h.Board = m.Board

	infoCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if info, err := a.Podman.Info(infoCtx); err != nil {
		h.PodmanOK = false
		h.PodmanError = err.Error()
	} else {
		h.PodmanOK = true
		h.PodmanVersion = info.Version
		h.PodmanInfo = &info
	}
	return h
}

// PublishState snapshots the node and publishes an encrypted state event.
