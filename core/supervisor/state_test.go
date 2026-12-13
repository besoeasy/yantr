package supervisor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	dockertypes "github.com/docker/docker/api/types"

	"core/compose"
)

func TestSupervisorState(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("YANTR_DATA_DIR", tempDir)

	// Test Init with empty directory
	Init("")

	if len(GetRunningStacks()) != 0 {
		t.Fatalf("expected 0 running stacks, got %d", len(GetRunningStacks()))
	}

	// Record deployment
	RecordStackDeployed("proj-1", "vaultwarden")
	if !IsStackRunning("proj-1") {
		t.Fatalf("expected proj-1 to be running")
	}
	stacks := GetRunningStacks()
	if len(stacks) != 1 || stacks[0].ProjectID != "proj-1" || stacks[0].AppID != "vaultwarden" {
		t.Fatalf("unexpected running stacks: %+v", stacks)
	}

	// Verify state.json was written to disk
	p := filepath.Join(tempDir, "state.json")
	if _, err := os.Stat(p); os.IsNotExist(err) {
		t.Fatalf("state.json was not created at %s", p)
	}

	// Record another deployment
	RecordStackDeployed("proj-2", "uptime-kuma")
	if len(GetRunningStacks()) != 2 {
		t.Fatalf("expected 2 running stacks, got %d", len(GetRunningStacks()))
	}

	// Record stop on proj-1
	RecordStackStopped("proj-1")
	if IsStackRunning("proj-1") {
		t.Fatalf("expected proj-1 to not be running")
	}
	stacks = GetRunningStacks()
	if len(stacks) != 1 || stacks[0].ProjectID != "proj-2" {
		t.Fatalf("expected only proj-2 running, got %+v", stacks)
	}

	// Record removal of proj-2
	RecordStackRemoved("proj-2")
	if len(GetRunningStacks()) != 0 {
		t.Fatalf("expected 0 running stacks after removal, got %d", len(GetRunningStacks()))
	}

	// Re-init should load state from disk (proj-1 exists as stopped)
	Init("")
	if IsStackRunning("proj-1") {
		t.Fatalf("expected proj-1 to still be stopped after re-init")
	}
}

func TestStackRemovingRegistry(t *testing.T) {
	if IsStackRemoving("proj-x") {
		t.Fatalf("expected proj-x to not be removing initially")
	}
	MarkStackRemoving("proj-x")
	if !IsStackRemoving("proj-x") {
		t.Fatalf("expected proj-x to be removing after MarkStackRemoving")
	}
	UnmarkStackRemoving("proj-x")
	if IsStackRemoving("proj-x") {
		t.Fatalf("expected proj-x to not be removing after UnmarkStackRemoving")
	}
}

func TestSupervisorAutoDiscovery(t *testing.T) {
	tempDataDir := t.TempDir()
	t.Setenv("YANTR_DATA_DIR", tempDataDir)

	appsDir := t.TempDir()
	vaultAppDir := filepath.Join(appsDir, "vaultwarden")
	if err := os.MkdirAll(vaultAppDir, 0755); err != nil {
		t.Fatal(err)
	}
	// The filename must match what the deploy path actually writes —
	// compose.ProjectComposeFileName, i.e. hidden with a leading dot. This test
	// previously created "compose.<id>.yml", which the glob could never match,
	// so the dead discovery path still had a passing test.
	composeFile := filepath.Join(vaultAppDir, compose.ProjectComposeFileName("discovered-proj"))
	if err := os.WriteFile(composeFile, []byte("services: {}"), 0644); err != nil {
		t.Fatal(err)
	}

	// Discovery only resurrects projects with live containers (the
	// state-lost-after-deploy case); give discovered-proj a running one.
	origList := listContainersForResync
	defer func() { listContainersForResync = origList }()
	listContainersForResync = func(ctx context.Context) ([]dockertypes.Container, error) {
		return []dockertypes.Container{
			{ID: "c1", State: "running", Labels: map[string]string{"com.docker.compose.project": "discovered-proj"}},
		}, nil
	}

	Init(appsDir)

	if !IsStackRunning("discovered-proj") {
		t.Fatalf("expected discovered-proj to be auto-discovered and marked running")
	}
}

func TestInitDiscoverySkipsProjectsWithoutLiveContainers(t *testing.T) {
	newTestState(t)

	appsDir := t.TempDir()
	for _, tc := range []struct{ app, proj string }{
		{"liveapp", "liveproj"},
		{"stoppedapp", "stoppedproj"},
		{"ghostapp", "ghostproj"},
	} {
		dir := filepath.Join(appsDir, tc.app)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, compose.ProjectComposeFileName(tc.proj))
		if err := os.WriteFile(p, []byte("services: {}"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	origList := listContainersForResync
	defer func() { listContainersForResync = origList }()
	listContainersForResync = func(ctx context.Context) ([]dockertypes.Container, error) {
		return []dockertypes.Container{
			{ID: "c1", State: "running", Labels: map[string]string{"com.docker.compose.project": "liveproj"}},
			{ID: "c2", State: "exited", Labels: map[string]string{"com.docker.compose.project": "stoppedproj"}},
			// ghostproj has a compose file but no containers at all.
		}, nil
	}

	Init(appsDir)

	if !IsStackRunning("liveproj") {
		t.Fatal("liveproj (running container) should be discovered as running")
	}
	for _, proj := range []string{"stoppedproj", "ghostproj"} {
		if IsStackRunning(proj) {
			t.Fatalf("%s must not be resurrected by discovery", proj)
		}
		stateMu.RLock()
		_, present := appState.Stacks[proj]
		stateMu.RUnlock()
		if present {
			t.Fatalf("%s must not gain a state entry from discovery", proj)
		}
	}
}

func TestBootStatus(t *testing.T) {
	status := BootStatus{
		Resuscitating: true,
		Total:         5,
		Completed:     2,
		CurrentStack:  "vaultwarden",
		Message:       "Resuscitating 2/5",
	}
	SetBootStatus(status)

	retrieved := GetBootStatus()
	if retrieved.Total != 5 || retrieved.Completed != 2 || !retrieved.Resuscitating || retrieved.CurrentStack != "vaultwarden" {
		t.Fatalf("unexpected boot status: %+v", retrieved)
	}
}
