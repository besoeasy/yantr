package agent

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	dockectr "github.com/docker/docker/api/types/container"
	dockernet "github.com/docker/docker/api/types/network"
	"github.com/docker/docker/pkg/stdcopy"

	"github.com/besoeasy/yantr/core/podman"
)

// Internet sharing runs cloudflared as a short-lived container summoned
// through the node's Podman socket, the same way the volume browser runs
// dufs. The agent image ships no cloudflared binary; the image is pulled on
// demand and YANTR_CLOUDFLARED_IMAGE overrides it.
const defaultTunnelImage = "docker.io/cloudflare/cloudflared:latest"

func resolveTunnelImage() string {
	if img := strings.TrimSpace(os.Getenv("YANTR_CLOUDFLARED_IMAGE")); img != "" {
		return img
	}
	return defaultTunnelImage
}

// TunnelSpec describes the cloudflared container to run for one stack. A
// Token means a named tunnel (ingress lives in the Cloudflare dashboard);
// otherwise UpstreamURL is tunneled as a quick tunnel.
type TunnelSpec struct {
	StackID     string
	Image       string
	UpstreamURL string
	Email       string
	Token       string
}

func tunnelContainerName(stackID string) string {
	clean := invalidContainerChars.ReplaceAllString(stackID, "-")
	return fmt.Sprintf("yantr-tunnel-%s", clean)
}

func isTunnelContainer(names []string, labels map[string]string) bool {
	if labels != nil && labels["yantr.system"] == "tunnel" {
		return true
	}
	for _, n := range names {
		if strings.HasPrefix(strings.TrimPrefix(n, "/"), "yantr-tunnel-") {
			return true
		}
	}
	return false
}

// tunnelContainerConfig builds the container for spec. It uses host
// networking so 127.0.0.1 reaches the stack port rebound to host loopback.
func tunnelContainerConfig(spec TunnelSpec) (*dockectr.Config, *dockectr.HostConfig, string) {
	args := []string{"tunnel", "--no-autoupdate"}
	env := []string{"NO_AUTOUPDATE=true"}
	if spec.Token != "" {
		// The token goes in the environment, not in argv, so it does not
		// show up in the process table or in error text.
		args = append(args, "run")
		env = append(env, "TUNNEL_TOKEN="+spec.Token)
	} else {
		args = append(args, "--url", spec.UpstreamURL)
		if spec.Email != "" {
			args = append(args, "--allowed-mail", spec.Email)
		}
	}
	config := &dockectr.Config{
		Image: spec.Image,
		Cmd:   args,
		Env:   env,
		Labels: map[string]string{
			"yantr.system": "tunnel",
			"yantr.stack":  spec.StackID,
		},
	}
	hostConfig := &dockectr.HostConfig{
		NetworkMode:   "host",
		RestartPolicy: dockectr.RestartPolicy{Name: "no"},
	}
	return config, hostConfig, tunnelContainerName(spec.StackID)
}

// scanTunnelLogs reads cloudflared output line by line, forwarding every line
// and the quick-tunnel public URL when one appears. A named tunnel's address
// is fixed by its dashboard config, so its output is never mined for a URL.
func scanTunnelLogs(r io.Reader, named bool, onURL func(string), onLine func(string)) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if onLine != nil {
			onLine(line)
		}
		if url := extractTunnelURL(line); url != "" && !named && onURL != nil {
			onURL(url)
		}
	}
}

// StartTunnel pulls the image if needed, (re)creates the cloudflared
// container for spec and follows its logs. onURL fires when a quick tunnel
// prints its public URL, onLine for every output line, and onExit when the
// container stops on its own (never after an intentional stop).
func (p *SystemPodman) StartTunnel(ctx context.Context, spec TunnelSpec, onURL func(string), onLine func(string), onExit func(error)) (func(), error) {
	image := strings.TrimSpace(spec.Image)
	if image == "" {
		image = resolveTunnelImage()
	}
	spec.Image = image
	if err := ensureContainerImage(ctx, image); err != nil {
		return nil, err
	}

	config, hostConfig, name := tunnelContainerConfig(spec)
	_ = podman.ContainerRemove(ctx, name, dockectr.RemoveOptions{Force: true})
	created, err := podman.ContainerCreate(ctx, config, hostConfig, &dockernet.NetworkingConfig{}, nil, name)
	if err != nil {
		return nil, fmt.Errorf("create tunnel container for %q: %w", spec.StackID, err)
	}

	runCtx, cancel := context.WithCancel(ctx)
	var stopped atomic.Bool
	var once sync.Once
	remove := func() {
		stopTimeout := 1
		bg, bgCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer bgCancel()
		_ = podman.ContainerStop(bg, created.ID, dockectr.StopOptions{Timeout: &stopTimeout})
		_ = podman.ContainerRemove(bg, created.ID, dockectr.RemoveOptions{Force: true})
	}
	cleanup := func() {
		remove()
		cancel()
	}

	if err := podman.ContainerStart(runCtx, created.ID, dockectr.StartOptions{}); err != nil {
		cleanup()
		return nil, fmt.Errorf("start tunnel container for %q: %w", spec.StackID, err)
	}
	logs, err := podman.ContainerLogs(runCtx, created.ID, dockectr.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Follow:     true,
	})
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("follow tunnel logs for %q: %w", spec.StackID, err)
	}

	named := spec.Token != ""
	go func() {
		defer logs.Close()
		pr, pw := io.Pipe()
		go func() {
			_, _ = stdcopy.StdCopy(pw, pw, logs)
			_ = pw.Close()
		}()
		scanTunnelLogs(pr, named, onURL, onLine)
		if stopped.Load() {
			return
		}
		var exitErr error
		if info, ierr := podman.ContainerInspect(context.Background(), created.ID); ierr == nil && info.State != nil && info.State.ExitCode != 0 {
			exitErr = fmt.Errorf("cloudflared container exited with code %d", info.State.ExitCode)
		}
		cancel()
		if onExit != nil {
			onExit(exitErr)
		}
	}()

	stop := func() {
		once.Do(func() {
			stopped.Store(true)
			cancel()
			remove()
		})
	}
	// Mirror exec.CommandContext: when the agent shuts down, the container
	// stops and goes away too.
	go func() {
		<-runCtx.Done()
		stop()
	}()
	return stop, nil
}

// SweepTunnels stops and removes every tunnel container, registered or not.
// Used at startup; the registry is memory-only, so leftovers from an agent
// crash are cleaned here.
func (p *SystemPodman) SweepTunnels(ctx context.Context) error {
	list, err := podman.ContainerList(ctx, dockectr.ListOptions{All: true})
	if err != nil {
		return err
	}
	stopTimeout := 1
	for _, c := range list {
		if !isTunnelContainer(c.Names, c.Labels) {
			continue
		}
		_ = podman.ContainerStop(ctx, c.ID, dockectr.StopOptions{Timeout: &stopTimeout})
		_ = podman.ContainerRemove(ctx, c.ID, dockectr.RemoveOptions{Force: true})
	}
	return nil
}

func (a *Agent) sweepTunnels() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := a.Podman.SweepTunnels(ctx); err != nil {
		a.logf("yantr: sweep tunnel containers: %v", err)
	}
}

func (a *Agent) stopAllTunnels() {
	a.tunnelMu.Lock()
	procs := a.tunnelProcs
	a.tunnelProcs = map[string]*tunnelProc{}
	a.tunnelMu.Unlock()
	for _, proc := range procs {
		if proc.stop != nil {
			proc.stop()
		}
	}
}
