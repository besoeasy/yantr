package agent

import (
	"context"
	"fmt"
	"sort"
	"strings"

	dockertypes "github.com/docker/docker/api/types"
	dockerctr "github.com/docker/docker/api/types/container"
	dockerimage "github.com/docker/docker/api/types/image"
	dockervol "github.com/docker/docker/api/types/volume"

	"github.com/besoeasy/yantr/daemon/podman"
)

func shortImageID(id string) string {
	clean := strings.TrimPrefix(id, "sha256:")
	if len(clean) > 12 {
		clean = clean[:12]
	}
	return clean
}

// volumeUsers maps each named volume to the sorted container names mounting
// it. It is the single source of truth for "in use" so purge and listing can
// never disagree.
func volumeUsers(containers []dockertypes.Container) map[string][]string {
	out := map[string][]string{}
	for _, c := range containers {
		name := containerName(c)
		for _, m := range c.Mounts {
			if m.Type == "volume" && m.Name != "" {
				out[m.Name] = append(out[m.Name], name)
			}
		}
	}
	for volume := range out {
		out[volume] = uniqueSorted(out[volume])
	}
	return out
}

func containerName(c dockertypes.Container) string {
	if len(c.Names) > 0 {
		return strings.TrimPrefix(c.Names[0], "/")
	}
	return c.ID
}

// buildImageInfos converts Podman image summaries into the panel view,
// merging duplicate IDs and marking an image in use when any container
// references it by image ID or by one of its tags.
func buildImageInfos(list []dockerimage.Summary, containers []dockertypes.Container) []ImageInfo {
	usedByID := map[string][]string{}
	usedByRef := map[string][]string{}
	for _, c := range containers {
		name := containerName(c)
		if c.ImageID != "" {
			usedByID[c.ImageID] = append(usedByID[c.ImageID], name)
		}
		if c.Image != "" {
			usedByRef[c.Image] = append(usedByRef[c.Image], name)
		}
	}

	byID := map[string]*ImageInfo{}
	order := make([]string, 0, len(list))
	for _, img := range list {
		info, ok := byID[img.ID]
		if !ok {
			info = &ImageInfo{
				ID:        img.ID,
				ShortID:   shortImageID(img.ID),
				Tags:      []string{},
				SizeBytes: img.Size,
				Created:   img.Created,
			}
			byID[img.ID] = info
			order = append(order, img.ID)
		}
		for _, tag := range img.RepoTags {
			if tag == "" || tag == "<none>:<none>" {
				continue
			}
			seen := false
			for _, existing := range info.Tags {
				if existing == tag {
					seen = true
					break
				}
			}
			if !seen {
				info.Tags = append(info.Tags, tag)
			}
		}
	}

	out := make([]ImageInfo, 0, len(order))
	for _, id := range order {
		info := byID[id]
		var users []string
		users = append(users, usedByID[id]...)
		for _, tag := range info.Tags {
			users = append(users, usedByRef[tag]...)
		}
		info.UsedBy = uniqueSorted(users)
		info.InUse = len(info.UsedBy) > 0
		info.Dangling = len(info.Tags) == 0
		out = append(out, *info)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Created != out[j].Created {
			return out[i].Created > out[j].Created
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Images lists local images with size, creation time and use metadata. A
// failed container list fails the request: treating it as "no containers"
// would mark every image unused and turn purge into a footgun.
func (p *SystemPodman) Images(ctx context.Context) ([]ImageInfo, error) {
	list, err := podman.ImageList(ctx, dockerimage.ListOptions{})
	if err != nil {
		return nil, err
	}
	ctrs, err := podman.ContainerList(ctx, dockerctr.ListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	images := buildImageInfos(list, ctrs)
	if images == nil {
		images = []ImageInfo{}
	}
	return images, nil
}

func imageLabel(img ImageInfo) string {
	if len(img.Tags) > 0 {
		return img.Tags[0]
	}
	return img.ShortID
}

// PurgeImages removes every local image not referenced by any container.
// ContainerList failure aborts before anything is removed.
func (p *SystemPodman) PurgeImages(ctx context.Context) (PurgeResult, error) {
	ctrs, err := podman.ContainerList(ctx, dockerctr.ListOptions{All: true})
	if err != nil {
		return PurgeResult{}, fmt.Errorf("list containers: %w", err)
	}
	list, err := podman.ImageList(ctx, dockerimage.ListOptions{})
	if err != nil {
		return PurgeResult{}, err
	}
	images := buildImageInfos(list, ctrs)
	res := PurgeResult{Removed: []string{}, Errors: []PurgeFailure{}}
	for _, img := range images {
		if img.InUse {
			continue
		}
		label := imageLabel(img)
		if _, err := podman.ImageRemove(ctx, img.ID, dockerimage.RemoveOptions{}); err != nil {
			res.Errors = append(res.Errors, PurgeFailure{Name: label, Error: err.Error()})
			continue
		}
		res.Removed = append(res.Removed, label)
		res.FreedBytes += img.SizeBytes
	}
	res.Count = len(res.Removed)
	if len(res.Errors) == 0 {
		res.Errors = nil
	}
	return res, nil
}

// RemoveImage removes one unused image by full ID or short ID. It re-checks
// container references first so a stale panel view cannot delete an image in
// use. ContainerList failure aborts before anything is removed.
func (p *SystemPodman) RemoveImage(ctx context.Context, id string) (PurgeResult, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return PurgeResult{}, fmt.Errorf("image id is required")
	}
	ctrs, err := podman.ContainerList(ctx, dockerctr.ListOptions{All: true})
	if err != nil {
		return PurgeResult{}, fmt.Errorf("list containers: %w", err)
	}
	list, err := podman.ImageList(ctx, dockerimage.ListOptions{})
	if err != nil {
		return PurgeResult{}, err
	}
	var found *ImageInfo
	for _, img := range buildImageInfos(list, ctrs) {
		if img.ID == id || img.ShortID == id {
			copy := img
			found = &copy
			break
		}
	}
	if found == nil {
		return PurgeResult{}, fmt.Errorf("image %s not found", id)
	}
	if found.InUse {
		return PurgeResult{}, fmt.Errorf("image is in use by %s", strings.Join(found.UsedBy, ", "))
	}
	label := imageLabel(*found)
	if _, err := podman.ImageRemove(ctx, found.ID, dockerimage.RemoveOptions{}); err != nil {
		return PurgeResult{}, err
	}
	return PurgeResult{
		Removed:    []string{label},
		Count:      1,
		FreedBytes: found.SizeBytes,
	}, nil
}

// RemoveVolume removes one unused named volume after re-checking container
// mounts and protected browser sessions. Missing volumes are reported rather
// than silently ignored so the panel can refresh.
func (p *SystemPodman) RemoveVolume(ctx context.Context, name string, protected map[string]bool) (PurgeResult, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return PurgeResult{}, fmt.Errorf("volume name is required")
	}
	ctrs, err := podman.ContainerList(ctx, dockerctr.ListOptions{All: true})
	if err != nil {
		return PurgeResult{}, fmt.Errorf("list containers: %w", err)
	}
	if users := volumeUsers(ctrs)[name]; len(users) > 0 {
		return PurgeResult{}, fmt.Errorf("volume is in use by %s", strings.Join(users, ", "))
	}
	if protected[name] {
		return PurgeResult{}, fmt.Errorf("volume has an active browser session")
	}
	list, err := podman.VolumeList(ctx, dockervol.ListOptions{})
	if err != nil {
		return PurgeResult{}, err
	}
	found := false
	for _, v := range list.Volumes {
		if v != nil && v.Name == name {
			found = true
			break
		}
	}
	if !found {
		return PurgeResult{}, fmt.Errorf("volume %s not found", name)
	}
	var freed int64
	if du, err := podman.DiskUsage(ctx, dockertypes.DiskUsageOptions{}); err == nil {
		for _, v := range du.Volumes {
			if v != nil && v.Name == name && v.UsageData != nil && v.UsageData.Size >= 0 {
				freed = v.UsageData.Size
				break
			}
		}
	}
	if err := podman.VolumeRemove(ctx, name, false); err != nil {
		return PurgeResult{}, err
	}
	return PurgeResult{
		Removed:    []string{name},
		Count:      1,
		FreedBytes: freed,
	}, nil
}

// PurgeVolumes removes named volumes not mounted by any container. The
// protected set carries volumes with an active browser session so a race
// between container teardown and purge cannot delete what the user is
// looking at. ContainerList failure aborts before anything is removed.
func (p *SystemPodman) PurgeVolumes(ctx context.Context, protected map[string]bool) (PurgeResult, error) {
	ctrs, err := podman.ContainerList(ctx, dockerctr.ListOptions{All: true})
	if err != nil {
		return PurgeResult{}, fmt.Errorf("list containers: %w", err)
	}
	used := volumeUsers(ctrs)
	list, err := podman.VolumeList(ctx, dockervol.ListOptions{})
	if err != nil {
		return PurgeResult{}, err
	}
	sizes := map[string]int64{}
	if du, err := podman.DiskUsage(ctx, dockertypes.DiskUsageOptions{}); err == nil {
		for _, v := range du.Volumes {
			if v != nil && v.UsageData != nil && v.UsageData.Size >= 0 {
				sizes[v.Name] = v.UsageData.Size
			}
		}
	}
	res := PurgeResult{Removed: []string{}, Errors: []PurgeFailure{}}
	for _, v := range list.Volumes {
		if v == nil || len(used[v.Name]) > 0 || protected[v.Name] {
			continue
		}
		if err := podman.VolumeRemove(ctx, v.Name, false); err != nil {
			res.Errors = append(res.Errors, PurgeFailure{Name: v.Name, Error: err.Error()})
			continue
		}
		res.Removed = append(res.Removed, v.Name)
		res.FreedBytes += sizes[v.Name]
	}
	sort.Strings(res.Removed)
	res.Count = len(res.Removed)
	if len(res.Errors) == 0 {
		res.Errors = nil
	}
	return res, nil
}
