package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func decodeResult[T any](t *testing.T, res CommandResult) T {
	t.Helper()
	raw, err := json.Marshal(res.Result)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode result %s: %v", raw, err)
	}
	return out
}

func resultByID(t *testing.T, e *testEnv, id string) CommandResult {
	t.Helper()
	for _, r := range e.results() {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no result for %q", id)
	return CommandResult{}
}

func TestVolumeBrowseLifecycle(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.podman.volumes = []VolumeInfo{
		{Name: "data", Driver: "local", SizeBytes: 2048, SizeKnown: true, InUse: true, UsedBy: []string{"web"}},
		{Name: "spare", Driver: "local", SizeBytes: 512, SizeKnown: true},
	}

	e.sendCommand(10, "cmd-volumes", "volumes.list", nil)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	res := resultByID(t, e, "cmd-volumes")
	if !res.OK {
		t.Fatalf("volumes.list failed: %s", res.Error)
	}
	vols := decodeResult[[]VolumeInfo](t, res)
	if len(vols) != 2 || vols[0].Name != "data" || vols[0].SizeBytes != 2048 || !vols[0].InUse {
		t.Fatalf("volumes = %+v", vols)
	}
	if vols[1].IsBrowsing || vols[0].IsBrowsing {
		t.Fatalf("expected no browsing volumes: %+v", vols)
	}

	e.sendCommand(11, "cmd-browse", "volume.browse", map[string]any{"volume": "data"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	res = resultByID(t, e, "cmd-browse")
	if !res.OK {
		t.Fatalf("volume.browse failed: %s", res.Error)
	}
	info := decodeResult[BrowserInfo](t, res)
	if info.Volume != "data" || info.Port != 18080 || info.Auth || info.Username != "" {
		t.Fatalf("browser info = %+v", info)
	}
	if len(e.podman.browseSpecs) != 1 {
		t.Fatalf("browse specs = %+v", e.podman.browseSpecs)
	}
	spec := e.podman.browseSpecs[0]
	if spec.Volume != "data" || spec.Image != defaultBrowserImage || spec.Username != "" || spec.Password != "" {
		t.Fatalf("browse spec = %+v", spec)
	}

	snap := e.agent.Snapshot(ctx)
	if len(snap.Browsers) != 1 || snap.Browsers[0].Volume != "data" || snap.Browsers[0].Port != 18080 {
		t.Fatalf("snapshot browsers = %+v", snap.Browsers)
	}

	// Listing again marks the volume as browsing.
	e.sendCommand(12, "cmd-volumes2", "volumes.list", nil)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	vols = decodeResult[[]VolumeInfo](t, resultByID(t, e, "cmd-volumes2"))
	if !vols[0].IsBrowsing || vols[1].IsBrowsing {
		t.Fatalf("expected data browsing only: %+v", vols)
	}

	// Browsing an already active volume reuses the running container.
	e.sendCommand(13, "cmd-browse2", "volume.browse", map[string]any{"volume": "data"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	info = decodeResult[BrowserInfo](t, resultByID(t, e, "cmd-browse2"))
	if info.Port != 18080 || len(e.podman.browseSpecs) != 1 {
		t.Fatalf("expected reuse: info=%+v specs=%d", info, len(e.podman.browseSpecs))
	}

	e.sendCommand(14, "cmd-stop", "volume.browse.stop", map[string]any{"volume": "data"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if res := resultByID(t, e, "cmd-stop"); !res.OK {
		t.Fatalf("stop failed: %s", res.Error)
	}
	if snap := e.agent.Snapshot(ctx); len(snap.Browsers) != 0 {
		t.Fatalf("browsers after stop = %+v", snap.Browsers)
	}
	joined := strings.Join(e.podman.actions, ",")
	if !strings.Contains(joined, "stop:browse-data") || !strings.Contains(joined, "remove:browse-data") {
		t.Fatalf("actions = %v", e.podman.actions)
	}

	e.sendCommand(15, "cmd-stop2", "volume.browse.stop", map[string]any{"volume": "data"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if res := resultByID(t, e, "cmd-stop2"); res.OK || !strings.Contains(res.Error, "no active browser") {
		t.Fatalf("second stop = %+v", res)
	}
}

func TestVolumeBrowseAuthAndValidation(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.podman.volumes = []VolumeInfo{{Name: "secret", Driver: "local", SizeKnown: true}}

	e.sendCommand(20, "cmd-auth", "volume.browse", map[string]any{
		"volume": "secret", "username": "alice", "password": "s3cret-pass",
	})
	e.sendCommand(21, "cmd-one", "volume.browse", map[string]any{"volume": "secret", "username": "alice"})
	e.sendCommand(22, "cmd-badpass", "volume.browse", map[string]any{
		"volume": "secret", "username": "alice", "password": "has@sign",
	})
	e.sendCommand(23, "cmd-badvol", "volume.browse", map[string]any{"volume": "bad/name"})
	e.sendCommand(24, "cmd-missing", "volume.browse", map[string]any{"volume": "nope"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}

	res := resultByID(t, e, "cmd-auth")
	if !res.OK {
		t.Fatalf("auth browse failed: %s", res.Error)
	}
	info := decodeResult[BrowserInfo](t, res)
	if !info.Auth || info.Username != "alice" {
		t.Fatalf("browser info = %+v", info)
	}
	raw, _ := json.Marshal(res.Result)
	if strings.Contains(string(raw), "s3cret-pass") {
		t.Fatalf("password leaked in result: %s", raw)
	}
	if len(e.podman.browseSpecs) != 1 || e.podman.browseSpecs[0].Username != "alice" ||
		e.podman.browseSpecs[0].Password != "s3cret-pass" {
		t.Fatalf("browse specs = %+v", e.podman.browseSpecs)
	}

	for id, want := range map[string]string{
		"cmd-one":     "both username and password",
		"cmd-badpass": "password",
		"cmd-badvol":  "invalid volume name",
		"cmd-missing": "not found",
	} {
		r := resultByID(t, e, id)
		if r.OK || !strings.Contains(r.Error, want) {
			t.Errorf("%s = %+v, want error containing %q", id, r, want)
		}
	}

	// State must never carry credentials.
	snap := e.agent.Snapshot(ctx)
	raw, _ = json.Marshal(snap.Browsers)
	if strings.Contains(string(raw), "s3cret-pass") || !strings.Contains(string(raw), `"auth":true`) {
		t.Fatalf("state browsers = %s", raw)
	}
}

func TestVolumeBrowseRecreatesDeadContainer(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.podman.volumes = []VolumeInfo{{Name: "data"}}
	e.podman.running = map[string]bool{"browse-data": false}

	if _, err := e.agent.startBrowser(ctx, volumeBrowseArgs{Volume: "data"}); err != nil {
		t.Fatal(err)
	}
	session, ok := e.agent.browsers.Get("data")
	if !ok {
		t.Fatal("expected browser session")
	}
	e.agent.browsers.Set("data", &browserSession{ID: "browse-old", Port: session.Port})

	if _, err := e.agent.startBrowser(ctx, volumeBrowseArgs{Volume: "data"}); err != nil {
		t.Fatal(err)
	}
	if len(e.podman.browseSpecs) != 2 {
		t.Fatalf("expected recreate, specs = %+v", e.podman.browseSpecs)
	}
	if !strings.Contains(strings.Join(e.podman.actions, ","), "remove:browse-old") {
		t.Fatalf("actions = %v", e.podman.actions)
	}
}

func TestBrowserHelpers(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"myvol", "yantr-browse-myvol"},
		{"my vol!", "yantr-browse-my-vol-"},
		{"a/b\\c:d", "yantr-browse-a-b-c-d"},
	} {
		if got := browserContainerName(tc.in); got != tc.want {
			t.Errorf("browserContainerName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if !isBrowserContainer([]string{"/yantr-browse-data"}, nil) {
		t.Error("expected name prefix to match")
	}
	if !isBrowserContainer(nil, map[string]string{"yantr.system": "browser"}) {
		t.Error("expected label to match")
	}
	if isBrowserContainer([]string{"/other"}, map[string]string{"yantr.system": "other"}) {
		t.Error("unexpected match")
	}

	valid := []struct{ u, p string }{
		{"", ""},
		{"alice", "secret-pass"},
		{"a.b_c-1", "Passw0rd"},
	}
	for _, tc := range valid {
		if err := validateBrowserCredentials(tc.u, tc.p); err != nil {
			t.Errorf("validate(%q,%q) = %v", tc.u, tc.p, err)
		}
	}
	invalid := []struct{ u, p string }{
		{"alice", ""},
		{"", "secret"},
		{"bad user", "secret"},
		{"alice", "has space"},
		{"alice", "has@sign"},
		{"alice", "has:colon"},
		{"alice", "has|pipe"},
		{"alice", "has,comma"},
	}
	for _, tc := range invalid {
		if err := validateBrowserCredentials(tc.u, tc.p); err == nil {
			t.Errorf("validate(%q,%q) succeeded, want error", tc.u, tc.p)
		}
	}

	t.Setenv("YANTR_BROWSER_IMAGE", "example.com/custom/dufs:1")
	if got := resolveBrowserImage(); got != "example.com/custom/dufs:1" {
		t.Errorf("resolveBrowserImage = %q", got)
	}
	t.Setenv("YANTR_BROWSER_IMAGE", "")
	if got := resolveBrowserImage(); got != defaultBrowserImage {
		t.Errorf("default image = %q", got)
	}
}

func TestCheckImagePullStream(t *testing.T) {
	if err := checkImagePullStream(strings.NewReader("{\"status\":\"Pulling\"}\n{\"status\":\"Done\"}\n")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := checkImagePullStream(strings.NewReader("{\"errorDetail\":{\"message\":\"nope\"},\"error\":\"nope\"}\n")); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("error = %v, want nope", err)
	}
	if err := checkImagePullStream(strings.NewReader("{\"error\":\"bad\"}\n")); err == nil || !strings.Contains(err.Error(), "bad") {
		t.Fatalf("error = %v, want bad", err)
	}
}

func TestBrowserRegistryAndCleanup(t *testing.T) {
	e := newTestEnv(t)
	e.podman.actions = nil
	e.agent.browsers.Set("zeta", &browserSession{ID: "browse-zeta", Port: 18082, Auth: true, Username: "z"})
	e.agent.browsers.Set("alpha", &browserSession{ID: "browse-alpha", Port: 18081})
	list := e.agent.browsers.List()
	if len(list) != 2 || list[0].Volume != "alpha" || list[1].Volume != "zeta" || !list[1].Auth {
		t.Fatalf("list = %+v", list)
	}

	e.agent.stopAllBrowsers()
	if len(e.agent.browsers.List()) != 0 {
		t.Fatal("expected empty registry after stopAllBrowsers")
	}
	joined := strings.Join(e.podman.actions, ",")
	if !strings.Contains(joined, "stop:browse-alpha") || !strings.Contains(joined, "remove:browse-zeta") {
		t.Fatalf("actions = %v", e.podman.actions)
	}

	e.podman.actions = nil
	e.agent.sweepBrowsers()
	if strings.Join(e.podman.actions, ",") != "sweep" {
		t.Fatalf("actions = %v", e.podman.actions)
	}

	// Run in offline mode still sweeps and stops all browsers.
	e.agent.Relays = nil
	e.agent.browsers.Set("data", &browserSession{ID: "browse-data", Port: 18083})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := e.agent.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.agent.browsers.List()) != 0 {
		t.Fatal("expected browsers cleaned after Run exits")
	}
}

func TestVolumeBrowseRecreatesWhenCredentialsChange(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.podman.volumes = []VolumeInfo{{Name: "data"}}

	first, err := e.agent.startBrowser(ctx, volumeBrowseArgs{Volume: "data", Username: "alice", Password: "one"})
	if err != nil {
		t.Fatal(err)
	}
	same, err := e.agent.startBrowser(ctx, volumeBrowseArgs{Volume: "data", Username: "alice", Password: "one"})
	if err != nil {
		t.Fatal(err)
	}
	if same.Port != first.Port || len(e.podman.browseSpecs) != 1 {
		t.Fatalf("expected reuse: first=%+v same=%+v specs=%d", first, same, len(e.podman.browseSpecs))
	}

	// A different password must not silently reuse the old container.
	changed, err := e.agent.startBrowser(ctx, volumeBrowseArgs{Volume: "data", Username: "alice", Password: "two"})
	if err != nil {
		t.Fatal(err)
	}
	if changed.Port == first.Port || len(e.podman.browseSpecs) != 2 {
		t.Fatalf("expected recreate: changed=%+v specs=%d", changed, len(e.podman.browseSpecs))
	}
	if !strings.Contains(strings.Join(e.podman.actions, ","), "stop:browse-data") {
		t.Fatalf("actions = %v", e.podman.actions)
	}

	// Switching a protected browser to open access recreates it too.
	open, err := e.agent.startBrowser(ctx, volumeBrowseArgs{Volume: "data"})
	if err != nil {
		t.Fatal(err)
	}
	if open.Auth || len(e.podman.browseSpecs) != 3 {
		t.Fatalf("expected open recreate: open=%+v specs=%d", open, len(e.podman.browseSpecs))
	}
	if e.podman.browseSpecs[2].Username != "" || e.podman.browseSpecs[2].Password != "" {
		t.Fatalf("open spec = %+v", e.podman.browseSpecs[2])
	}
}

func TestSnapshotReconcilesDeadBrowsers(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.podman.volumes = []VolumeInfo{{Name: "live"}, {Name: "dead"}}
	e.podman.running = map[string]bool{"browse-live": true, "browse-dead": false}
	e.agent.browsers.Set("live", &browserSession{ID: "browse-live", Port: 18081})
	e.agent.browsers.Set("dead", &browserSession{ID: "browse-dead", Port: 18082})

	for i := 0; i < 2; i++ {
		snap := e.agent.Snapshot(ctx)
		if len(snap.Browsers) != 1 || snap.Browsers[0].Volume != "live" || snap.Browsers[0].Port != 18081 {
			t.Fatalf("snapshot %d browsers = %+v", i, snap.Browsers)
		}
	}
	if _, ok := e.agent.browsers.Get("dead"); ok {
		t.Fatal("expected dead session pruned")
	}
	if _, ok := e.agent.browsers.Get("live"); !ok {
		t.Fatal("expected live session kept")
	}
	joined := strings.Join(e.podman.actions, ",")
	if strings.Count(joined, "remove:browse-dead") != 1 {
		t.Fatalf("expected one remove of dead container, actions = %v", e.podman.actions)
	}
	if strings.Contains(joined, "remove:browse-live") {
		t.Fatalf("live container should not be removed: %v", e.podman.actions)
	}

	// A dead session that was replaced concurrently must not be pruned.
	oldSession := &browserSession{ID: "browse-old", Port: 18083}
	e.agent.browsers.Set("race", oldSession)
	e.agent.browsers.Set("race", &browserSession{ID: "browse-new", Port: 18084})
	if e.agent.browsers.DeleteIfSame("race", oldSession) {
		t.Fatal("DeleteIfSame removed a replaced session")
	}
	e.podman.running["browse-new"] = false
	snap := e.agent.Snapshot(ctx)
	if len(snap.Browsers) != 1 || snap.Browsers[0].Volume != "live" {
		t.Fatalf("browsers after race = %+v", snap.Browsers)
	}
}
