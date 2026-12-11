package main

import (
	"context"
	"errors"
	"testing"

	dockerctr "github.com/docker/docker/api/types/container"
)

type removeCallLog struct {
	stopped  []string
	removed  []string
	forceArg []bool
}

func stubRemoveSeams(t *testing.T, stopErrs, removeErrs map[string]error) *removeCallLog {
	t.Helper()
	log := &removeCallLog{}
	oldStop, oldRemove := containerStopFn, containerRemoveFn
	t.Cleanup(func() {
		containerStopFn = oldStop
		containerRemoveFn = oldRemove
	})
	containerStopFn = func(_ context.Context, id string, _ dockerctr.StopOptions) error {
		log.stopped = append(log.stopped, id)
		return stopErrs[id]
	}
	containerRemoveFn = func(_ context.Context, id string, opts dockerctr.RemoveOptions) error {
		log.removed = append(log.removed, id)
		log.forceArg = append(log.forceArg, opts.Force)
		return removeErrs[id]
	}
	return log
}

func TestRemoveContainersAllRemoved(t *testing.T) {
	log := stubRemoveSeams(t, nil, nil)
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
	log := stubRemoveSeams(t, map[string]error{"bad": errors.New("stop boom")}, nil)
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
	stubRemoveSeams(t, nil, map[string]error{"bad": errors.New("remove boom")})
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
	log := stubRemoveSeams(t, map[string]error{"running1": errors.New("stop would fail")}, nil)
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
