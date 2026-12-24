package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	dockertypes "github.com/docker/docker/api/types"
	dockerimage "github.com/docker/docker/api/types/image"
)

func TestBuildImageInfosMarksUseByIDAndTag(t *testing.T) {
	list := []dockerimage.Summary{
		{ID: "sha256:aaaaaaaaaaaaaaaa", RepoTags: []string{"nginx:alpine"}, Created: 100, Size: 50},
		{ID: "sha256:bbbbbbbbbbbbbbbb", RepoTags: nil, Created: 200, Size: 30},
		{ID: "sha256:cccccccccccccccc", RepoTags: []string{"alpine:3"}, Created: 50, Size: 10},
	}
	containers := []dockertypes.Container{
		{ID: "c1", Names: []string{"/web"}, ImageID: "sha256:aaaaaaaaaaaaaaaa", Image: "nginx:alpine"},
		{ID: "c2", Names: []string{"/helper"}, Image: "alpine:3"},
	}
	infos := buildImageInfos(list, containers)
	if len(infos) != 3 {
		t.Fatalf("infos = %+v", infos)
	}
	// Newest first.
	if infos[0].ID != "sha256:bbbbbbbbbbbbbbbb" || infos[0].InUse {
		t.Fatalf("expected newest unused image first: %+v", infos[0])
	}
	byID := map[string]ImageInfo{}
	for _, img := range infos {
		byID[img.ID] = img
	}
	if img := byID["sha256:aaaaaaaaaaaaaaaa"]; !img.InUse || len(img.UsedBy) != 1 || img.UsedBy[0] != "web" {
		t.Fatalf("nginx should be in use by web: %+v", img)
	}
	if img := byID["sha256:cccccccccccccccc"]; !img.InUse || len(img.UsedBy) != 1 || img.UsedBy[0] != "helper" {
		t.Fatalf("alpine should be in use by tag: %+v", img)
	}
	if img := byID["sha256:bbbbbbbbbbbbbbbb"]; img.ShortID != "bbbbbbbbbbbb" || len(img.Tags) != 0 || !img.Dangling {
		t.Fatalf("untagged short id = %+v", img)
	}
	if img := byID["sha256:aaaaaaaaaaaaaaaa"]; img.Dangling {
		t.Fatalf("tagged image marked dangling: %+v", img)
	}
}

func TestVolumeUsersDedupesAndSorts(t *testing.T) {
	ctrs := []dockertypes.Container{
		{ID: "c1", Names: []string{"/zeta"}, Mounts: []dockertypes.MountPoint{{Type: "volume", Name: "data"}, {Type: "bind", Name: "ignored"}}},
		{ID: "c2", Names: []string{"/alpha"}, Mounts: []dockertypes.MountPoint{{Type: "volume", Name: "data"}}},
		{ID: "c3", Mounts: []dockertypes.MountPoint{{Type: "volume", Name: "solo"}}},
		{ID: "c4", Names: []string{"/alpha"}, Mounts: []dockertypes.MountPoint{{Type: "volume", Name: "data"}}},
	}
	users := volumeUsers(ctrs)
	if got := strings.Join(users["data"], ","); got != "alpha,zeta" {
		t.Fatalf("data users = %q", got)
	}
	if got := strings.Join(users["solo"], ","); got != "c3" {
		t.Fatalf("solo users = %q", got)
	}
	if _, ok := users["ignored"]; ok {
		t.Fatal("bind mount was recorded as a volume")
	}
}

func TestImagesListAndPurge(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.podman.images = []ImageInfo{
		{ID: "used", ShortID: "used", Tags: []string{"nginx:alpine"}, SizeBytes: 100, InUse: true},
		{ID: "unused", ShortID: "unused", Tags: []string{"old:1"}, SizeBytes: 40},
		{ID: "stuck", ShortID: "stuck", SizeBytes: 10},
	}
	e.podman.purgeErrors = map[string]error{"stuck": errors.New("image busy")}

	e.sendCommand(30, "cmd-images", "images.list", nil)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	res := resultByID(t, e, "cmd-images")
	if !res.OK {
		t.Fatalf("images.list failed: %s", res.Error)
	}
	images := decodeResult[[]ImageInfo](t, res)
	if len(images) != 3 {
		t.Fatalf("images = %+v", images)
	}

	e.sendCommand(31, "cmd-purge-images", "images.purge", nil)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	res = resultByID(t, e, "cmd-purge-images")
	if !res.OK {
		t.Fatalf("images.purge failed: %s", res.Error)
	}
	purged := decodeResult[PurgeResult](t, res)
	if purged.Count != 1 || purged.Removed[0] != "unused" || purged.FreedBytes != 40 {
		t.Fatalf("purge = %+v", purged)
	}
	if len(purged.Errors) != 1 || purged.Errors[0].Name != "stuck" {
		t.Fatalf("purge errors = %+v", purged.Errors)
	}
	joined := strings.Join(e.podman.actions, ",")
	if !strings.Contains(joined, "image.remove:unused") || strings.Contains(joined, "image.remove:used") {
		t.Fatalf("actions = %v", e.podman.actions)
	}
}

func TestVolumesPurgeSkipsUsedAndBrowsing(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.podman.volumes = []VolumeInfo{
		{Name: "used", SizeBytes: 10, InUse: true},
		{Name: "browsing", SizeBytes: 20},
		{Name: "spare", SizeBytes: 30},
	}
	e.podman.running = map[string]bool{"browse-browsing": true}
	if _, err := e.agent.startBrowser(ctx, volumeBrowseArgs{Volume: "browsing"}); err != nil {
		t.Fatal(err)
	}

	e.sendCommand(40, "cmd-purge-vols", "volumes.purge", nil)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	res := resultByID(t, e, "cmd-purge-vols")
	if !res.OK {
		t.Fatalf("volumes.purge failed: %s", res.Error)
	}
	purged := decodeResult[PurgeResult](t, res)
	if purged.Count != 1 || purged.Removed[0] != "spare" || purged.FreedBytes != 30 {
		t.Fatalf("purge = %+v", purged)
	}
	joined := strings.Join(e.podman.actions, ",")
	if strings.Contains(joined, "volume.remove:used") || strings.Contains(joined, "volume.remove:browsing") {
		t.Fatalf("protected volume removed: %v", e.podman.actions)
	}
	if !strings.Contains(joined, "volume.remove:spare") {
		t.Fatalf("actions = %v", e.podman.actions)
	}
}

func TestSelectedPurgeRemovesOnlyRequestedResources(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.podman.images = []ImageInfo{
		{ID: "used", ShortID: "used", Tags: []string{"nginx:alpine"}, SizeBytes: 100, InUse: true},
		{ID: "pick", ShortID: "pick", Tags: []string{"old:1"}, SizeBytes: 40},
		{ID: "keep", ShortID: "keep", Tags: []string{"old:2"}, SizeBytes: 30},
	}
	e.podman.volumes = []VolumeInfo{
		{Name: "used", SizeBytes: 10, InUse: true},
		{Name: "browsing", SizeBytes: 20},
		{Name: "pick", SizeBytes: 30},
		{Name: "keep", SizeBytes: 40},
	}
	e.podman.running = map[string]bool{"browse-browsing": true}
	if _, err := e.agent.startBrowser(ctx, volumeBrowseArgs{Volume: "browsing"}); err != nil {
		t.Fatal(err)
	}

	e.sendCommand(70, "cmd-pick-images", "images.purge", map[string]any{"ids": []string{"pick", "used", "missing"}})
	e.sendCommand(71, "cmd-pick-vols", "volumes.purge", map[string]any{"names": []string{"pick", "browsing", "missing"}})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	imgRes := resultByID(t, e, "cmd-pick-images")
	if !imgRes.OK {
		t.Fatalf("selected images.purge failed: %s", imgRes.Error)
	}
	imgs := decodeResult[PurgeResult](t, imgRes)
	if imgs.Count != 1 || len(imgs.Removed) != 1 || imgs.Removed[0] != "old:1" || imgs.FreedBytes != 40 {
		t.Fatalf("selected image purge = %+v", imgs)
	}
	if len(imgs.Errors) != 2 {
		t.Fatalf("selected image purge errors = %+v", imgs.Errors)
	}
	joined := strings.Join(e.podman.actions, ",")
	if !strings.Contains(joined, "image.remove:pick") || strings.Contains(joined, "image.remove:keep") || strings.Contains(joined, "image.remove:used") {
		t.Fatalf("image actions = %v", e.podman.actions)
	}

	volRes := resultByID(t, e, "cmd-pick-vols")
	if !volRes.OK {
		t.Fatalf("selected volumes.purge failed: %s", volRes.Error)
	}
	vols := decodeResult[PurgeResult](t, volRes)
	if vols.Count != 1 || len(vols.Removed) != 1 || vols.Removed[0] != "pick" || vols.FreedBytes != 30 {
		t.Fatalf("selected volume purge = %+v", vols)
	}
	if len(vols.Errors) != 2 {
		t.Fatalf("selected volume purge errors = %+v", vols.Errors)
	}
	joined = strings.Join(e.podman.actions, ",")
	if strings.Contains(joined, "volume.remove:keep") || strings.Contains(joined, "volume.remove:used") || strings.Contains(joined, "volume.remove:browsing") {
		t.Fatalf("protected volume removed: %v", e.podman.actions)
	}
}

func TestImagesListErrorPropagates(t *testing.T) {
	e := newTestEnv(t)
	e.podman.imagesErr = errors.New("socket down")
	e.sendCommand(50, "cmd-images-err", "images.list", nil)
	if err := e.agent.PollOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	res := resultByID(t, e, "cmd-images-err")
	if res.OK || !strings.Contains(res.Error, "socket down") {
		t.Fatalf("res = %+v", res)
	}
}

func TestRemoveImageRefusesInUseAndRemovesUnused(t *testing.T) {
	e := newTestEnv(t)
	e.podman.images = []ImageInfo{
		{ID: "used", ShortID: "used", Tags: []string{"nginx:alpine"}, SizeBytes: 100, InUse: true},
		{ID: "unused", ShortID: "unused", Tags: []string{"old:1"}, SizeBytes: 40},
	}
	e.sendCommand(60, "cmd-remove-image-used", "images.remove", map[string]any{"id": "used"})
	e.sendCommand(61, "cmd-remove-image-unused", "images.remove", map[string]any{"id": "unused"})
	if err := e.agent.PollOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	usedRes := resultByID(t, e, "cmd-remove-image-used")
	if usedRes.OK || !strings.Contains(usedRes.Error, "in use") {
		t.Fatalf("used image remove = %+v", usedRes)
	}
	okRes := resultByID(t, e, "cmd-remove-image-unused")
	if !okRes.OK {
		t.Fatalf("unused image remove failed: %s", okRes.Error)
	}
	removed := decodeResult[PurgeResult](t, okRes)
	if removed.Count != 1 || removed.Removed[0] != "old:1" || removed.FreedBytes != 40 {
		t.Fatalf("remove result = %+v", removed)
	}
	if len(e.podman.images) != 1 || e.podman.images[0].ID != "used" {
		t.Fatalf("images after remove = %+v", e.podman.images)
	}
}

func TestRemoveVolumeRefusesInUseAndBrowsing(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.podman.volumes = []VolumeInfo{
		{Name: "used", SizeBytes: 10, InUse: true},
		{Name: "browsing", SizeBytes: 20},
		{Name: "spare", SizeBytes: 30},
	}
	e.podman.running = map[string]bool{"browse-browsing": true}
	if _, err := e.agent.startBrowser(ctx, volumeBrowseArgs{Volume: "browsing"}); err != nil {
		t.Fatal(err)
	}
	e.sendCommand(70, "cmd-remove-volume-used", "volumes.remove", map[string]any{"name": "used"})
	e.sendCommand(71, "cmd-remove-volume-browsing", "volumes.remove", map[string]any{"name": "browsing"})
	e.sendCommand(72, "cmd-remove-volume-spare", "volumes.remove", map[string]any{"name": "spare"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if res := resultByID(t, e, "cmd-remove-volume-used"); res.OK || !strings.Contains(res.Error, "protected") {
		t.Fatalf("used volume remove = %+v", res)
	}
	if res := resultByID(t, e, "cmd-remove-volume-browsing"); res.OK || !strings.Contains(res.Error, "protected") {
		t.Fatalf("browsing volume remove = %+v", res)
	}
	res := resultByID(t, e, "cmd-remove-volume-spare")
	if !res.OK {
		t.Fatalf("spare volume remove failed: %s", res.Error)
	}
	removed := decodeResult[PurgeResult](t, res)
	if removed.Count != 1 || removed.Removed[0] != "spare" || removed.FreedBytes != 30 {
		t.Fatalf("remove result = %+v", removed)
	}
}

func TestContainerInspectCommand(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.podman.details = map[string]ContainerDetail{
		"abc123": {
			ID:           "abc123",
			Name:         "yantr-web_1",
			Image:        "nginx:alpine",
			State:        "running",
			Health:       "healthy",
			Env:          []string{"GREETING=hello"},
			Mounts:       []ContainerMount{{Type: "volume", Name: "web_data", Destination: "/data"}},
			Ports:        []PortMapping{{HostPort: 8080, ContainerPort: 80, Protocol: "tcp"}},
			RestartCount: 1,
			Stack:        "yantr-demo",
			Service:      "web",
		},
	}
	e.sendCommand(90, "cmd-inspect", "container.inspect", map[string]any{"id": "abc123"})
	e.sendCommand(91, "cmd-inspect-missing", "container.inspect", map[string]any{"id": "nope"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	res := resultByID(t, e, "cmd-inspect")
	if !res.OK {
		t.Fatalf("inspect failed: %s", res.Error)
	}
	detail := decodeResult[ContainerDetail](t, res)
	if detail.Name != "yantr-web_1" || detail.Health != "healthy" || len(detail.Mounts) != 1 || detail.Ports[0].HostPort != 8080 {
		t.Fatalf("detail = %+v", detail)
	}
	if resultByID(t, e, "cmd-inspect-missing").OK {
		t.Fatal("inspect of missing container should fail")
	}
}
