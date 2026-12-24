package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	dockectr "github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"

	"github.com/besoeasy/yantr/daemon/compose"
	"github.com/besoeasy/yantr/daemon/podman"
)

// Podman is the container surface the agent needs. It is an interface so tests
// can substitute a fake.
type Podman interface {
	Containers(ctx context.Context) ([]ContainerInfo, error)
	Start(ctx context.Context, id string) error
	Stop(ctx context.Context, id string) error
	Restart(ctx context.Context, id string) error
	Remove(ctx context.Context, id string) error
	Logs(ctx context.Context, id string, tail int, timestamps bool) (string, error)
	Exec(ctx context.Context, id string, command string, timeout time.Duration) (ExecResult, error)
	Stats(ctx context.Context, id string) (ContainerStats, error)
	Inspect(ctx context.Context, id string) (ContainerDetail, error)
	Info(ctx context.Context) (PodmanInfo, error)
	Volumes(ctx context.Context) ([]VolumeInfo, error)
	Images(ctx context.Context) ([]ImageInfo, error)
	PurgeVolumes(ctx context.Context, protected map[string]bool) (PurgeResult, error)
	PurgeImages(ctx context.Context) (PurgeResult, error)
	RemoveVolume(ctx context.Context, name string, protected map[string]bool) (PurgeResult, error)
	RemoveImage(ctx context.Context, id string) (PurgeResult, error)
	VolumeExists(ctx context.Context, name string) (bool, error)
	ContainerRunning(ctx context.Context, id string) (bool, error)
	StartBrowse(ctx context.Context, spec BrowseSpec) (string, int, error)
	SweepBrowsers(ctx context.Context) error
	StartTunnel(ctx context.Context, spec TunnelSpec, onURL func(string), onLine func(string), onExit func(error)) (func(), error)
	SweepTunnels(ctx context.Context) error
}

type containerCPUSample struct {
	total  uint64
	online float64
	at     time.Time
}

// SystemPodman implements Podman on top of the ported daemon/podman client.
type SystemPodman struct {
	mu   sync.Mutex
	prev map[string]containerCPUSample
}

func NewSystemPodman() *SystemPodman {
	return &SystemPodman{prev: map[string]containerCPUSample{}}
}

func (p *SystemPodman) Containers(ctx context.Context) ([]ContainerInfo, error) {
	list, err := podman.ContainerList(ctx, dockectr.ListOptions{All: true})
	if err != nil {
		return nil, err
	}
	out := make([]ContainerInfo, 0, len(list))
	for _, c := range list {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		ports := make([]PortMapping, 0, len(c.Ports))
		for _, pt := range c.Ports {
			ports = append(ports, PortMapping{
				HostIP:        pt.IP,
				ContainerPort: pt.PrivatePort,
				HostPort:      pt.PublicPort,
				Protocol:      pt.Type,
			})
		}
		stack := c.Labels["com.docker.compose.project"]
		if stack == "" {
			stack = c.Labels["io.podman.compose.project"]
		}
		service := c.Labels["com.docker.compose.service"]
		if service == "" {
			service = c.Labels["io.podman.compose.service"]
		}
		if c.Labels[compose.StackManagedLabel] == "true" && c.Labels[compose.StackIDLabel] != "" {
			stack = ProjectName(c.Labels[compose.StackIDLabel])
			if svc := c.Labels[compose.StackServiceLabel]; svc != "" {
				service = svc
			}
		}
		labels := make(map[string]string, len(c.Labels))
		for key, value := range c.Labels {
			labels[key] = value
		}
		out = append(out, ContainerInfo{
			ID:      c.ID,
			Name:    name,
			Image:   c.Image,
			ImageID: c.ImageID,
			State:   c.State,
			Status:  c.Status,
			Created: c.Created,
			Ports:   ports,
			Stack:   stack,
			Service: service,
			Labels:  labels,
		})
	}
	return out, nil
}

func (p *SystemPodman) Start(ctx context.Context, id string) error {
	return podman.ContainerStart(ctx, id, dockectr.StartOptions{})
}

func (p *SystemPodman) Stop(ctx context.Context, id string) error {
	return podman.ContainerStop(ctx, id, dockectr.StopOptions{})
}

func (p *SystemPodman) Restart(ctx context.Context, id string) error {
	return podman.ContainerRestart(ctx, id, dockectr.StopOptions{})
}

func (p *SystemPodman) Remove(ctx context.Context, id string) error {
	return podman.ContainerRemove(ctx, id, dockectr.RemoveOptions{Force: true})
}

func (p *SystemPodman) Logs(ctx context.Context, id string, tail int, timestamps bool) (string, error) {
	if tail <= 0 {
		tail = 200
	}
	if tail > 5000 {
		tail = 5000
	}
	info, err := podman.ContainerInspect(ctx, id)
	tty := false
	if err == nil && info.Config != nil {
		tty = info.Config.Tty
	}
	rc, err := podman.ContainerLogs(ctx, id, dockectr.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Tail:       strconv.Itoa(tail),
		Timestamps: timestamps,
	})
	if err != nil {
		return "", err
	}
	defer rc.Close()

	const maxBytes = 256 * 1024
	limited := io.LimitReader(rc, maxBytes)
	var buf bytes.Buffer
	if tty {
		if _, err := io.Copy(&buf, limited); err != nil {
			return "", err
		}
	} else {
		if _, err := stdcopy.StdCopy(&buf, &buf, limited); err != nil {
			return "", err
		}
	}
	return buf.String(), nil
}

func (p *SystemPodman) Inspect(ctx context.Context, id string) (ContainerDetail, error) {
	info, err := podman.ContainerInspect(ctx, id)
	if err != nil {
		return ContainerDetail{}, err
	}
	out := ContainerDetail{
		ID:           info.ID,
		Name:         strings.TrimPrefix(info.Name, "/"),
		Image:        info.Image,
		Created:      info.Created,
		RestartCount: info.RestartCount,
	}
	if info.Config != nil {
		if info.Config.Image != "" {
			out.Image = info.Config.Image
		}
		out.Entrypoint = append([]string(nil), info.Config.Entrypoint...)
		out.Command = append([]string(nil), info.Config.Cmd...)
		out.Env = append([]string(nil), info.Config.Env...)
		out.Stack = firstNonEmpty(info.Config.Labels["com.docker.compose.project"], info.Config.Labels["io.podman.compose.project"])
		out.Service = firstNonEmpty(info.Config.Labels["com.docker.compose.service"], info.Config.Labels["io.podman.compose.service"])
		if info.Config.Labels[compose.StackManagedLabel] == "true" && info.Config.Labels[compose.StackIDLabel] != "" {
			out.Stack = ProjectName(info.Config.Labels[compose.StackIDLabel])
			if svc := info.Config.Labels[compose.StackServiceLabel]; svc != "" {
				out.Service = svc
			}
		}
		out.Labels = make(map[string]string, len(info.Config.Labels))
		for key, value := range info.Config.Labels {
			out.Labels[key] = value
		}
	}
	if info.State != nil {
		out.State = string(info.State.Status)
		out.StartedAt = info.State.StartedAt
		out.FinishedAt = info.State.FinishedAt
		out.Pid = info.State.Pid
		out.ExitCode = info.State.ExitCode
		if info.State.Health != nil {
			out.Health = string(info.State.Health.Status)
		}
	}
	if info.HostConfig != nil {
		out.NetworkMode = string(info.HostConfig.NetworkMode)
	}
	for _, m := range info.Mounts {
		out.Mounts = append(out.Mounts, ContainerMount{
			Type:        string(m.Type),
			Name:        m.Name,
			Source:      m.Source,
			Destination: m.Destination,
			ReadOnly:    !m.RW,
		})
	}
	if info.NetworkSettings != nil {
		for network, ep := range info.NetworkSettings.Networks {
			if ep != nil && ep.IPAddress != "" {
				out.IPAddress = ep.IPAddress
				if out.NetworkMode == "" || out.NetworkMode == "default" {
					out.NetworkMode = network
				}
				break
			}
		}
		for port, bindings := range info.NetworkSettings.Ports {
			containerPort := int(port.Int())
			proto := port.Proto()
			if len(bindings) == 0 {
				out.Ports = append(out.Ports, PortMapping{ContainerPort: uint16(containerPort), Protocol: proto})
				continue
			}
			for _, b := range bindings {
				hostPort, _ := strconv.Atoi(b.HostPort)
				out.Ports = append(out.Ports, PortMapping{
					HostIP:        b.HostIP,
					HostPort:      uint16(hostPort),
					ContainerPort: uint16(containerPort),
					Protocol:      proto,
				})
			}
		}
	}
	sort.Slice(out.Ports, func(i, j int) bool {
		if out.Ports[i].ContainerPort != out.Ports[j].ContainerPort {
			return out.Ports[i].ContainerPort < out.Ports[j].ContainerPort
		}
		return out.Ports[i].HostPort < out.Ports[j].HostPort
	})
	sort.Slice(out.Mounts, func(i, j int) bool {
		return out.Mounts[i].Destination < out.Mounts[j].Destination
	})
	return out, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (p *SystemPodman) Stats(ctx context.Context, id string) (ContainerStats, error) {
	rc, err := podman.ContainerStats(ctx, id, false)
	if err != nil {
		return ContainerStats{}, err
	}
	defer rc.Body.Close()
	var raw dockectr.StatsResponse
	if err := json.NewDecoder(rc.Body).Decode(&raw); err != nil {
		return ContainerStats{}, fmt.Errorf("decode stats: %w", err)
	}
	out := ContainerStats{
		ID:            id,
		MemUsageBytes: raw.MemoryStats.Usage,
		MemLimitBytes: raw.MemoryStats.Limit,
		PIDs:          raw.PidsStats.Current,
	}
	if raw.Name != "" {
		out.ID = raw.Name
	}
	if out.MemLimitBytes > 0 {
		out.MemPerc = roundTo(float64(out.MemUsageBytes)/float64(out.MemLimitBytes)*100, 2)
	}
	curTotal := raw.CPUStats.CPUUsage.TotalUsage
	online := float64(raw.CPUStats.OnlineCPUs)
	if online == 0 {
		online = float64(len(raw.CPUStats.CPUUsage.PercpuUsage))
	}
	if online == 0 {
		online = 1
	}
	now := time.Now()
	p.mu.Lock()
	if p.prev == nil {
		p.prev = map[string]containerCPUSample{}
	}
	prev, seen := p.prev[id]
	p.prev[id] = containerCPUSample{total: curTotal, online: online, at: now}
	if len(p.prev) > 512 {
		for key, sample := range p.prev {
			if now.Sub(sample.at) > 10*time.Minute {
				delete(p.prev, key)
			}
		}
	}
	p.mu.Unlock()
	if seen {
		elapsed := now.Sub(prev.at)
		if elapsed >= 50*time.Millisecond && curTotal >= prev.total {
			// Podman reports container CPU time and system CPU time in
			// nanoseconds. CPU% is relative to one core over wall time, matching
			// `podman stats` (100% = one fully busy core).
			out.CPUPerc = roundTo(float64(curTotal-prev.total)/float64(elapsed.Nanoseconds())*100, 2)
		}
	} else {
		// Fallback for streaming clients that populate precpu_stats.
		cpuDelta := float64(curTotal) - float64(raw.PreCPUStats.CPUUsage.TotalUsage)
		sysDelta := float64(raw.CPUStats.SystemUsage) - float64(raw.PreCPUStats.SystemUsage)
		if cpuDelta > 0 && sysDelta > 0 {
			out.CPUPerc = roundTo(cpuDelta/sysDelta*online*100, 2)
		}
	}
	maxCPU := online * 100
	if out.CPUPerc < 0 {
		out.CPUPerc = 0
	}
	if maxCPU > 0 && out.CPUPerc > maxCPU {
		out.CPUPerc = maxCPU
	}
	for _, n := range raw.Networks {
		out.NetRxBytes += n.RxBytes
		out.NetTxBytes += n.TxBytes
	}
	return out, nil
}

type libpodInfoDoc struct {
	Host struct {
		CgroupManager   string `json:"cgroupManager"`
		CgroupVersion   string `json:"cgroupVersion"`
		EventLogger     string `json:"eventLogger"`
		DatabaseBackend string `json:"databaseBackend"`
		NetworkBackend  string `json:"networkBackend"`
		Security        struct {
			Rootless        bool `json:"rootless"`
			SelinuxEnabled  bool `json:"selinuxEnabled"`
			ApparmorEnabled bool `json:"apparmorEnabled"`
			SeccompEnabled  bool `json:"seccompEnabled"`
		} `json:"security"`
		RemoteSocket struct {
			Path string `json:"path"`
		} `json:"remoteSocket"`
	} `json:"host"`
	Version struct {
		APIVersion string `json:"APIVersion"`
		Version    string `json:"Version"`
	} `json:"version"`
	Store struct {
		GraphDriverName string `json:"graphDriverName"`
		GraphRoot       string `json:"graphRoot"`
		RunRoot         string `json:"runRoot"`
		ContainerStore  struct {
			Number int `json:"number"`
		} `json:"containerStore"`
		ImageStore struct {
			Number int `json:"number"`
		} `json:"imageStore"`
	} `json:"store"`
}

func (p *SystemPodman) Info(ctx context.Context) (PodmanInfo, error) {
	infoCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out := PodmanInfo{SocketPath: podman.SocketPath}
	var dockerErr error
	if sysInfo, err := podman.Info(infoCtx); err == nil {
		out.Version = sysInfo.ServerVersion
		out.Driver = sysInfo.Driver
		out.RootDir = sysInfo.DockerRootDir
		out.CgroupManager = sysInfo.CgroupDriver
		out.CgroupVersion = sysInfo.CgroupVersion
		out.SecurityOptions = sysInfo.SecurityOptions
		out.Containers = sysInfo.Containers
		out.Images = sysInfo.Images
		for _, opt := range sysInfo.SecurityOptions {
			if strings.Contains(strings.ToLower(opt), "rootless") {
				out.Rootless = true
			}
		}
	} else {
		dockerErr = err
	}

	if resp, err := podman.LibpodDo(infoCtx, http.MethodGet, "/libpod/info", nil); err == nil {
		defer resp.Body.Close()
		var doc libpodInfoDoc
		if err := json.NewDecoder(resp.Body).Decode(&doc); err == nil {
			if out.Version == "" {
				out.Version = doc.Version.Version
			}
			out.APIVersion = doc.Version.APIVersion
			if out.Driver == "" {
				out.Driver = doc.Store.GraphDriverName
			}
			if out.RootDir == "" {
				out.RootDir = doc.Store.GraphRoot
			}
			out.RunRoot = doc.Store.RunRoot
			out.CgroupManager = doc.Host.CgroupManager
			out.CgroupVersion = doc.Host.CgroupVersion
			out.EventLogger = doc.Host.EventLogger
			out.DatabaseBackend = doc.Host.DatabaseBackend
			out.NetworkBackend = doc.Host.NetworkBackend
			out.Rootless = doc.Host.Security.Rootless
			out.SelinuxEnabled = doc.Host.Security.SelinuxEnabled
			out.ApparmorEnabled = doc.Host.Security.ApparmorEnabled
			out.SeccompEnabled = doc.Host.Security.SeccompEnabled
			if out.APIVersion == "" {
				out.APIVersion = doc.Version.Version
			}
			if out.Containers == 0 {
				out.Containers = doc.Store.ContainerStore.Number
			}
			if out.Images == 0 {
				out.Images = doc.Store.ImageStore.Number
			}
		}
	}
	if out.Version == "" {
		if dockerErr != nil {
			return PodmanInfo{}, dockerErr
		}
		return PodmanInfo{}, fmt.Errorf("podman returned no version")
	}
	return out, nil
}
