package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	dockertypes "github.com/docker/docker/api/types"
	dockerctr "github.com/docker/docker/api/types/container"
	dockerimage "github.com/docker/docker/api/types/image"
	dockernet "github.com/docker/docker/api/types/network"
	dockervol "github.com/docker/docker/api/types/volume"
	dockernat "github.com/docker/go-connections/nat"

	"github.com/besoeasy/yantr/daemon/podman"
)

// Volumes lists named volumes with optional sizes and the containers mounting
// each one. DiskUsage or container-list failures degrade the metadata instead
// of failing the listing.
func (p *SystemPodman) Volumes(ctx context.Context) ([]VolumeInfo, error) {
	list, err := podman.VolumeList(ctx, dockervol.ListOptions{})
	if err != nil {
		return nil, err
	}

	sizes := map[string]int64{}
	sizesKnown := false
	if du, err := podman.DiskUsage(ctx, dockertypes.DiskUsageOptions{}); err == nil {
		sizesKnown = true
		for _, v := range du.Volumes {
			if v != nil && v.UsageData != nil && v.UsageData.Size >= 0 {
				sizes[v.Name] = v.UsageData.Size
			}
		}
	}

	usedBy := map[string][]string{}
	if ctrs, err := podman.ContainerList(ctx, dockerctr.ListOptions{All: true}); err == nil {
		usedBy = volumeUsers(ctrs)
	}

	out := make([]VolumeInfo, 0, len(list.Volumes))
	for _, v := range list.Volumes {
		if v == nil {
			continue
		}
		names := uniqueSorted(usedBy[v.Name])
		out = append(out, VolumeInfo{
			Name:      v.Name,
			Driver:    v.Driver,
			SizeBytes: sizes[v.Name],
			SizeKnown: sizesKnown,
			CreatedAt: v.CreatedAt,
			InUse:     len(names) > 0,
			UsedBy:    names,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func uniqueSorted(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

func (p *SystemPodman) VolumeExists(ctx context.Context, name string) (bool, error) {
	_, err := podman.VolumeInspect(ctx, name)
	if err != nil {
		if isPodmanNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (p *SystemPodman) ContainerRunning(ctx context.Context, id string) (bool, error) {
	info, err := podman.ContainerInspect(ctx, id)
	if err != nil {
		if isPodmanNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return info.State != nil && info.State.Running, nil
}

func isPodmanNotFound(err error) bool {
	if err == nil {
		return false
	}
	if cerrdefs.IsNotFound(err) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such volume") ||
		strings.Contains(msg, "no such container") ||
		strings.Contains(msg, "not found")
}

func checkImagePullStream(r io.Reader) error {
	dec := json.NewDecoder(r)
	for {
		var msg struct {
			Error       string `json:"error"`
			ErrorDetail *struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		if err := dec.Decode(&msg); err != nil {
			if err == io.EOF {
				return nil
			}
			return fmt.Errorf("decode image pull stream: %w", err)
		}
		if msg.ErrorDetail != nil && msg.ErrorDetail.Message != "" {
			return errors.New(msg.ErrorDetail.Message)
		}
		if msg.Error != "" {
			return errors.New(msg.Error)
		}
	}
}

func ensureContainerImage(ctx context.Context, imageName string) error {
	if _, _, err := podman.ImageInspectWithRaw(ctx, imageName); err == nil {
		return nil
	}
	reader, err := podman.ImagePull(ctx, imageName, dockerimage.PullOptions{})
	if err != nil {
		return fmt.Errorf("pull image %q: %w", imageName, err)
	}
	defer reader.Close()
	if err := checkImagePullStream(reader); err != nil {
		return fmt.Errorf("pull image %q: %w", imageName, err)
	}
	return nil
}

// StartBrowse pulls the browser image if needed, recreates the browser
// container for spec.Volume and starts it on an auto-assigned host port.
func (p *SystemPodman) StartBrowse(ctx context.Context, spec BrowseSpec) (string, int, error) {
	if err := ensureContainerImage(ctx, spec.Image); err != nil {
		return "", 0, err
	}

	containerName := browserContainerName(spec.Volume)
	_ = podman.ContainerRemove(ctx, containerName, dockerctr.RemoveOptions{Force: true})

	env := []string{"DUFS_ALLOW_ALL=true"}
	if spec.Username != "" {
		env = append(env, "DUFS_AUTH="+spec.Username+":"+spec.Password+"@/:rw")
	}
	stopTimeout := 1
	labels := map[string]string{
		"yantr.system": "browser",
		"yantr.volume": spec.Volume,
	}
	if spec.ContainerID != "" {
		labels["yantr.container_id"] = spec.ContainerID
	}
	if spec.ContainerName != "" {
		labels["yantr.container_name"] = spec.ContainerName
	}
	config := &dockerctr.Config{
		Image: spec.Image,
		Cmd:   []string{"/data", "--port", "5000"},
		Env:   env,
		ExposedPorts: dockernat.PortSet{
			"5000/tcp": {},
		},
		Labels:      labels,
		StopTimeout: &stopTimeout,
	}
	hostConfig := &dockerctr.HostConfig{
		Binds: []string{spec.Volume + ":/data:z"},
		PortBindings: dockernat.PortMap{
			"5000/tcp": []dockernat.PortBinding{
				{HostPort: ""},
			},
		},
		RestartPolicy: dockerctr.RestartPolicy{Name: "no"},
	}

	created, err := podman.ContainerCreate(ctx, config, hostConfig, &dockernet.NetworkingConfig{}, nil, containerName)
	if err != nil {
		return "", 0, fmt.Errorf("create browser container for %q: %w", spec.Volume, err)
	}
	cleanup := func() {
		_ = podman.ContainerRemove(ctx, created.ID, dockerctr.RemoveOptions{Force: true})
	}
	if err := podman.ContainerStart(ctx, created.ID, dockerctr.StartOptions{}); err != nil {
		cleanup()
		return "", 0, fmt.Errorf("start browser container for %q: %w", spec.Volume, err)
	}

	info, err := podman.ContainerInspect(ctx, created.ID)
	if err != nil {
		cleanup()
		return "", 0, fmt.Errorf("inspect browser container for %q: %w", spec.Volume, err)
	}
	port, ok := containerHostPort(info, "5000/tcp")
	if !ok {
		cleanup()
		return "", 0, fmt.Errorf("browser container for %q has no assigned host port", spec.Volume)
	}
	return created.ID, port, nil
}

func containerHostPort(info dockertypes.ContainerJSON, portKey string) (int, bool) {
	key := dockernat.Port(portKey)
	if info.NetworkSettings != nil {
		if bindings, ok := info.NetworkSettings.Ports[key]; ok && len(bindings) > 0 {
			if p := parseHostPort(bindings[0].HostPort); p > 0 {
				return p, true
			}
		}
	}
	if info.HostConfig != nil {
		if bindings, ok := info.HostConfig.PortBindings[key]; ok && len(bindings) > 0 {
			if p := parseHostPort(bindings[0].HostPort); p > 0 {
				return p, true
			}
		}
	}
	return 0, false
}

func parseHostPort(raw string) int {
	p := 0
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0
		}
		p = p*10 + int(raw[i]-'0')
		if p > 65535 {
			return 0
		}
	}
	return p
}

// SweepBrowsers stops and removes every browser container, registered or not.
// Used at startup and shutdown; the registry is memory-only, so leftovers from
// an agent crash are cleaned here.
func (p *SystemPodman) SweepBrowsers(ctx context.Context) error {
	list, err := podman.ContainerList(ctx, dockerctr.ListOptions{All: true})
	if err != nil {
		return err
	}
	stopTimeout := 1
	for _, c := range list {
		if !isBrowserContainer(c.Names, c.Labels) {
			continue
		}
		_ = podman.ContainerStop(ctx, c.ID, dockerctr.StopOptions{Timeout: &stopTimeout})
		_ = podman.ContainerRemove(ctx, c.ID, dockerctr.RemoveOptions{Force: true})
	}
	return nil
}
