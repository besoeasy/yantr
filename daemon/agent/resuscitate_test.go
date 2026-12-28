package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServicesToResuscitate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compose.yml")
	if err := os.WriteFile(path, []byte(multiCompose), 0o644); err != nil {
		t.Fatal(err)
	}
	meta := &stackMetaFile{ID: "demo", Desired: desiredRunning}

	got, parseOK := servicesToResuscitate(path, "demo", meta, nil)
	if !parseOK || len(got) != 2 || got[0] != "web" || got[1] != "worker" {
		t.Fatalf("all services = %v parseOK=%v", got, parseOK)
	}

	meta.StoppedServices = []string{"worker"}
	got, parseOK = servicesToResuscitate(path, "demo", meta, nil)
	if !parseOK || len(got) != 1 || got[0] != "web" {
		t.Fatalf("stopped service not excluded: %v parseOK=%v", got, parseOK)
	}

	meta.StoppedServices = nil
	active := map[stackServiceKey]bool{
		{stack: "demo", service: "web"}: true,
	}
	got, parseOK = servicesToResuscitate(path, "demo", meta, active)
	if !parseOK || len(got) != 1 || got[0] != "worker" {
		t.Fatalf("running service not excluded: %v parseOK=%v", got, parseOK)
	}

	meta.StoppedServices = []string{"web", "worker"}
	got, parseOK = servicesToResuscitate(path, "demo", meta, nil)
	if !parseOK || len(got) != 0 {
		t.Fatalf("all stopped = %v parseOK=%v", got, parseOK)
	}

	bad := filepath.Join(t.TempDir(), "bad.yml")
	if err := os.WriteFile(bad, []byte("services: [this is not: valid: yaml"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, parseOK := servicesToResuscitate(bad, "demo", meta, nil); parseOK || got != nil {
		t.Fatalf("malformed compose = %v parseOK=%v", got, parseOK)
	}
	if got, parseOK := servicesToResuscitate(filepath.Join(t.TempDir(), "missing.yml"), "demo", meta, nil); parseOK || got != nil {
		t.Fatalf("missing compose = %v parseOK=%v", got, parseOK)
	}
}

func TestDownUpAndServiceMarksTrackDesiredState(t *testing.T) {
	store := NewStackStore(t.TempDir(), &fakeCompose{})
	ctx := context.Background()
	info, err := store.Deploy(ctx, "demo", multiCompose, nil, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := readMeta(info.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if meta.desiredState() != desiredRunning {
		t.Fatalf("deployed desired = %q", meta.desiredState())
	}

	store.MarkServiceStopped("demo", "worker")
	meta, _ = readMeta(info.Dir)
	if !meta.isServiceStopped("worker") {
		t.Fatalf("stopped services = %v", meta.StoppedServices)
	}
	if _, err := store.Down(ctx, "demo", nil); err != nil {
		t.Fatal(err)
	}
	meta, _ = readMeta(info.Dir)
	if meta.desiredState() != desiredStopped {
		t.Fatalf("after down desired = %q", meta.desiredState())
	}
	if _, err := store.Up(ctx, "demo", nil); err != nil {
		t.Fatal(err)
	}
	meta, _ = readMeta(info.Dir)
	if meta.desiredState() != desiredRunning || len(meta.StoppedServices) != 0 {
		t.Fatalf("after up desired=%q stopped=%v", meta.desiredState(), meta.StoppedServices)
	}

	store.MarkServiceStopped("demo", "web")
	store.MarkServiceStarted("demo", "web")
	meta, _ = readMeta(info.Dir)
	if meta.isServiceStopped("web") || meta.desiredState() != desiredRunning {
		t.Fatalf("after service start desired=%q stopped=%v", meta.desiredState(), meta.StoppedServices)
	}
	store.MarkServiceStopped("demo", "worker")
	store.MarkServiceStarted("demo", "worker")
	meta, _ = readMeta(info.Dir)
	if meta.isServiceStopped("worker") {
		t.Fatalf("service start did not clear mark: %v", meta.StoppedServices)
	}
}

func TestResuscitateStartsDesiredRunningStacksAndSkipsStopped(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	if _, err := e.agent.Stacks.Deploy(ctx, "run", multiCompose, nil, DeployOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.agent.Stacks.Deploy(ctx, "stop", demoCompose, nil, DeployOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.agent.Stacks.Down(ctx, "stop", nil); err != nil {
		t.Fatal(err)
	}
	e.agent.Stacks.MarkServiceStopped("run", "worker")
	e.compose.calls = nil

	e.agent.resuscitateStacks(ctx)

	joined := strings.Join(e.compose.calls, "|")
	if !strings.Contains(joined, "yantr-run:up -d web") {
		t.Fatalf("running stack not restored with stopped service omitted: %s", joined)
	}
	if strings.Contains(joined, "yantr-stop:") {
		t.Fatalf("intentionally stopped stack was resurrected: %s", joined)
	}
}

func TestResuscitateSkipsAlreadyRunningServices(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	info, err := e.agent.Stacks.Deploy(ctx, "demo", multiCompose, nil, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	labels := runtimeServiceLabels(t, info.RunComposePath)
	e.podman.containers = []ContainerInfo{
		{ID: "c-web", State: "running", Labels: labels["web"]},
		{ID: "c-worker", State: "running", Labels: labels["worker"]},
	}
	e.compose.calls = nil
	e.agent.resuscitateStacks(ctx)
	if len(e.compose.calls) != 0 {
		t.Fatalf("already-running stack was touched: %v", e.compose.calls)
	}
}
