package main

import (
	"context"
	"errors"
	"testing"

	dockerctr "github.com/docker/docker/api/types/container"
)

type removeCallLog struct {
	stopped  []string
	unpaused []string
	removed  []string
	forceArg []bool
}

func stubRemoveSeams(t *testing.T, stopErrs, removeErrs, unpauseErrs map[string]error) *removeCallLog {
	t.Helper()
	log := &removeCallLog{}
	oldStop, oldRemove, oldUnpause := containerStopFn, containerRemoveFn, containerUnpauseFn
	t.Cleanup(func() {
		containerStopFn = oldStop
		containerRemoveFn = oldRemove
		containerUnpauseFn = oldUnpause
	})
	containerStopFn = func(_ context.Context, id string, _ dockerctr.StopOptions) error {
		log.stopped = append(log.stopped, id)
		return stopErrs[id]
	}
	containerUnpauseFn = func(_ context.Context, id string) error {
		log.unpaused = append(log.unpaused, id)
		return unpauseErrs[id]
	}
	containerRemoveFn = func(_ context.Context, id string, opts dockerctr.RemoveOptions) error {
		log.removed = append(log.removed, id)
		log.forceArg = append(log.forceArg, opts.Force)
		return removeErrs[id]
	}
	return log
}

func TestRemoveContainersAllRemoved(t *testing.T) {
	log := stubRemoveSeams(t, nil, nil, nil)
	ctrs := []dockerctr.Summary{
		{ID: "running1", State: "running"},
		{ID: "exited1", State: "exited"},
	}

	removed, failures := removeContainers(context.Background(), ctrs, false)

	if len(failures) != 0 {
		t.Fatalf("failures = %v, want none", failures)
	}
	if len(removed) != 2 || removed[0] != "running1" || removed[1] != "exited1" {
		t.Errorf("removed = %v, want [running1 exited1]", removed)
	}
	// Only the running container is stopped; nothing is force-removed.
	if len(log.stopped) != 1 || log.stopped[0] != "running1" {
		t.Errorf("stopped = %v, want [running1]", log.stopped)
	}
	for _, force := range log.forceArg {
		if force {
			t.Error("remove called with Force=true in non-force mode")
		}
	}
}

func TestRemoveContainersStopFailureSkipsRemove(t *testing.T) {
	log := stubRemoveSeams(t, map[string]error{"bad": errors.New("stop boom")}, nil, nil)
	ctrs := []dockerctr.Summary{
		{ID: "bad", State: "running"},
		{ID: "good", State: "running"},
	}

	removed, failures := removeContainers(context.Background(), ctrs, false)

	if len(removed) != 1 || removed[0] != "good" {
		t.Errorf("removed = %v, want [good]", removed)
	}
	if len(failures) != 1 || failures[0].ID != "bad" || failures[0].Stage != "stop" {
		t.Errorf("failures = %v, want one stop failure for bad", failures)
	}
	for _, id := range log.removed {
		if id == "bad" {
			t.Error("remove attempted for container whose stop failed")
		}
	}
}

func TestRemoveContainersRemoveFailureReported(t *testing.T) {
	stubRemoveSeams(t, nil, map[string]error{"bad": errors.New("remove boom")}, nil)
	ctrs := []dockerctr.Summary{
		{ID: "bad", State: "exited"},
		{ID: "good", State: "exited"},
	}

	removed, failures := removeContainers(context.Background(), ctrs, false)

	if len(removed) != 1 || removed[0] != "good" {
		t.Errorf("removed = %v, want [good]", removed)
	}
	if len(failures) != 1 || failures[0].ID != "bad" || failures[0].Stage != "remove" {
		t.Errorf("failures = %v, want one remove failure for bad", failures)
	}
}

func TestRemoveContainersForceSkipsStop(t *testing.T) {
	log := stubRemoveSeams(t, map[string]error{"running1": errors.New("stop would fail")}, nil, nil)
	ctrs := []dockerctr.Summary{{ID: "running1", State: "running"}}

	removed, failures := removeContainers(context.Background(), ctrs, true)

	if len(failures) != 0 {
		t.Fatalf("failures = %v, want none in force mode", failures)
	}
	if len(removed) != 1 {
		t.Errorf("removed = %v, want [running1]", removed)
	}
	if len(log.stopped) != 0 {
		t.Errorf("stopped = %v, want no stop calls in force mode", log.stopped)
	}
	if len(log.forceArg) != 1 || !log.forceArg[0] {
		t.Errorf("forceArg = %v, want [true]", log.forceArg)
	}
}

func TestRemoveContainersPausedUnpausedStoppedRemoved(t *testing.T) {
	log := stubRemoveSeams(t, nil, nil, nil)
	ctrs := []dockerctr.Summary{{ID: "p1", State: "paused"}}

	removed, failures := removeContainers(context.Background(), ctrs, false)

	if len(failures) != 0 {
		t.Fatalf("failures = %v, want none", failures)
	}
	if len(removed) != 1 || removed[0] != "p1" {
		t.Errorf("removed = %v, want [p1]", removed)
	}
	// A paused container must be unpaused before it can be stopped;
	// previously only State=="running" was stopped, so paused containers
	// hit a non-force remove Podman refuses and could never be deleted.
	if len(log.unpaused) != 1 || log.unpaused[0] != "p1" {
		t.Errorf("unpaused = %v, want [p1]", log.unpaused)
	}
	if len(log.stopped) != 1 || log.stopped[0] != "p1" {
		t.Errorf("stopped = %v, want [p1]", log.stopped)
	}
}

func TestRemoveContainersPausedUnpauseFailureReported(t *testing.T) {
	log := stubRemoveSeams(t, nil, nil, map[string]error{"p1": errors.New("unpause boom")})
	ctrs := []dockerctr.Summary{{ID: "p1", State: "paused"}}

	removed, failures := removeContainers(context.Background(), ctrs, false)

	if len(removed) != 0 {
		t.Errorf("removed = %v, want none", removed)
	}
	if len(failures) != 1 || failures[0].ID != "p1" || failures[0].Stage != "unpause" {
		t.Errorf("failures = %v, want one unpause failure for p1", failures)
	}
	if len(log.stopped) != 0 || len(log.removed) != 0 {
		t.Errorf("stop/remove attempted after failed unpause: stopped=%v removed=%v", log.stopped, log.removed)
	}
}

func TestRemoveContainersPausedForceUnpauseFailureStillRemoves(t *testing.T) {
	log := stubRemoveSeams(t, nil, nil, map[string]error{"p1": errors.New("unpause boom")})
	ctrs := []dockerctr.Summary{{ID: "p1", State: "paused"}}

	removed, failures := removeContainers(context.Background(), ctrs, true)

	if len(failures) != 0 {
		t.Fatalf("failures = %v, want none (force remove proceeds)", failures)
	}
	if len(removed) != 1 || removed[0] != "p1" {
		t.Errorf("removed = %v, want [p1]", removed)
	}
	if len(log.forceArg) != 1 || !log.forceArg[0] {
		t.Errorf("forceArg = %v, want [true]", log.forceArg)
	}
}

func TestRemoveContainersRestartingIsStopped(t *testing.T) {
	log := stubRemoveSeams(t, nil, nil, nil)
	ctrs := []dockerctr.Summary{{ID: "r1", State: "restarting"}}

	removed, failures := removeContainers(context.Background(), ctrs, false)

	if len(failures) != 0 {
		t.Fatalf("failures = %v, want none", failures)
	}
	if len(log.stopped) != 1 || log.stopped[0] != "r1" {
		t.Errorf("stopped = %v, want [r1] (restarting containers are stoppable)", log.stopped)
	}
	if len(removed) != 1 {
		t.Errorf("removed = %v, want [r1]", removed)
	}
}

func TestListProjectContainersFiltersByProject(t *testing.T) {
	oldList := containerListAllFn
	t.Cleanup(func() { containerListAllFn = oldList })
	containerListAllFn = func(ctx context.Context) ([]dockerctr.Summary, error) {
		return []dockerctr.Summary{
			{ID: "a1", Labels: map[string]string{"com.docker.compose.project": "appa"}},
			{ID: "b1", Labels: map[string]string{"com.docker.compose.project": "appb"}},
			{ID: "a2", Labels: map[string]string{"io.podman.compose.project": "appa"}},
			{ID: "orphan", Labels: map[string]string{}},
		}, nil
	}

	got, err := listProjectContainers(context.Background(), "appa")
	if err != nil {
		t.Fatalf("listProjectContainers: %v", err)
	}
	if len(got) != 2 || got[0].ID != "a1" || got[1].ID != "a2" {
		t.Fatalf("listProjectContainers(appa) = %v, want [a1 a2]", got)
	}
}
