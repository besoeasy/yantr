package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/besoeasy/yantr/daemon/compose"
	"gopkg.in/yaml.v3"
)

const multiCompose = `
x-yantr:
  name: "multi"
  description: "Multi-service demo app"
  website: "https://example.com/"
  notes:
    - "Hello"
  ports:
    - {port: 3000, protocol: HTTP, show: true, label: "Web UI", service: web}

services:
  web:
    image: nginx:alpine
    ports:
      - "8080:3000"
  worker:
    image: busybox
`

func runtimeServiceLabels(t *testing.T, composePath string) map[string]map[string]string {
	t.Helper()
	data, err := os.ReadFile(composePath)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Services map[string]struct {
			Labels map[string]string `yaml:"labels"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]string{}
	for name, svc := range doc.Services {
		out[name] = svc.Labels
	}
	return out
}

func TestDeployInjectsLabelsOnEveryService(t *testing.T) {
	store := NewStackStore(t.TempDir(), &fakeCompose{})
	ctx := context.Background()
	info, err := store.Deploy(ctx, "demo", multiCompose, map[string]string{"TOKEN": "secret"}, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	labels := runtimeServiceLabels(t, info.RunComposePath)
	if len(labels) != 2 {
		t.Fatalf("services = %+v", labels)
	}
	for service, svcLabels := range labels {
		if svcLabels[compose.StackManagedLabel] != "true" {
			t.Errorf("%s managed = %q", service, svcLabels[compose.StackManagedLabel])
		}
		if svcLabels[compose.StackIDLabel] != "demo" {
			t.Errorf("%s stack id = %q", service, svcLabels[compose.StackIDLabel])
		}
		if svcLabels[compose.StackServiceLabel] != service {
			t.Errorf("%s service label = %q", service, svcLabels[compose.StackServiceLabel])
		}
		if svcLabels[compose.StackSchemaLabel] != "1" {
			t.Errorf("%s schema = %q", service, svcLabels[compose.StackSchemaLabel])
		}
		rec, err := decodeStackRecord(svcLabels[compose.StackRecordLabel])
		if err != nil {
			t.Fatalf("%s record decode: %v", service, err)
		}
		if rec.ID != "demo" || rec.Metadata.Name != "multi" || rec.Env["TOKEN"] != "secret" {
			t.Errorf("%s record = %+v", service, rec)
		}
	}
	// The user-facing compose stays free of runtime identity labels.
	userCompose, err := os.ReadFile(info.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(userCompose), compose.StackManagedLabel) {
		t.Fatalf("user compose contains injected label:\n%s", userCompose)
	}
}

func TestStatelessRediscoveryAfterDataWipe(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	composeRunner := &fakeCompose{}
	store := NewStackStore(dataDir, composeRunner)
	info, err := store.Deploy(ctx, "demo", multiCompose, map[string]string{"TOKEN": "keep-me"}, DeployOptions{ExpiresIn: 6}, nil)
	if err != nil {
		t.Fatal(err)
	}
	labelsByService := runtimeServiceLabels(t, info.RunComposePath)
	podman := &fakePodman{}
	for service, labels := range labelsByService {
		podman.containers = append(podman.containers, ContainerInfo{
			ID:      "container-" + service,
			Name:    "yantr-demo-" + service + "-1",
			State:   "running",
			Stack:   info.ProjectName,
			Service: service,
			Labels:  labels,
		})
	}

	// Simulate a reinstall: empty data directory, same Podman containers.
	freshDir := t.TempDir()
	freshCompose := &fakeCompose{}
	fresh := NewStackStore(freshDir, freshCompose)
	fresh.Podman = podman

	list, err := fresh.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != "demo" || list[0].Metadata.Name != "multi" {
		t.Fatalf("rediscovered stacks = %+v", list)
	}
	if list[0].ExpiresAt != info.ExpiresAt {
		t.Fatalf("expires_at = %d, want %d", list[0].ExpiresAt, info.ExpiresAt)
	}
	detail, err := fresh.Files("demo")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Env["TOKEN"] != "keep-me" || !strings.Contains(detail.Compose, "busybox") {
		t.Fatalf("restored detail = %+v", detail)
	}
	if _, err := os.Stat(filepath.Join(freshDir, "stacks", "demo", "compose.run.yml")); err != nil {
		t.Fatalf("runtime compose was not rehydrated: %v", err)
	}

	if _, err := fresh.Down(ctx, "demo", nil); err != nil {
		t.Fatal(err)
	}
	if last := freshCompose.calls[len(freshCompose.calls)-1]; last != "yantr-demo:stop" {
		t.Fatalf("down call = %q, want stop", last)
	}
	// Stopped containers still carry labels, so a second fresh cache recovers
	// the same stack again.
	again := NewStackStore(t.TempDir(), &fakeCompose{})
	again.Podman = podman
	if stacks, err := again.List(); err != nil || len(stacks) != 1 || stacks[0].ID != "demo" {
		t.Fatalf("stopped stack not rediscovered: %+v err=%v", stacks, err)
	}
}

func TestRenameRewritesRecordLabel(t *testing.T) {
	store := NewStackStore(t.TempDir(), &fakeCompose{})
	ctx := context.Background()
	info, err := store.Deploy(ctx, "demo", multiCompose, nil, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Rename("demo", "New name"); err != nil {
		t.Fatal(err)
	}
	labels := runtimeServiceLabels(t, info.RunComposePath)
	for service, svcLabels := range labels {
		rec, err := decodeStackRecord(svcLabels[compose.StackRecordLabel])
		if err != nil {
			t.Fatalf("%s decode: %v", service, err)
		}
		if rec.Metadata.Name != "New name" {
			t.Errorf("%s record name = %q", service, rec.Metadata.Name)
		}
		if rec.Revision <= 1 {
			t.Errorf("%s revision = %d, want > 1", service, rec.Revision)
		}
	}
}
