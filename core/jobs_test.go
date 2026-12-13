package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestJobLifecycle(t *testing.T) {
	store := &JobStore{
		jobs: make(map[string]*Job),
		seq:  make([]string, 0),
	}

	j := store.Create("deploy", "nextcloud", "Deploy nextcloud")
	if j.Status != JobStatusRunning {
		t.Fatalf("expected running, got %s", j.Status)
	}

	j.AddLog("Pulling image...")
	j.AddLog("Extracting layers...")
	j.SetProgress("In progress")

	snap := j.Snapshot()
	if len(snap.Logs) != 2 {
		t.Fatalf("expected 2 logs, got %d", len(snap.Logs))
	}
	if snap.Progress != "In progress" {
		t.Fatalf("expected 'In progress', got '%s'", snap.Progress)
	}

	active := store.FindActiveByTarget("nextcloud")
	if active == nil || active.ID != j.ID {
		t.Fatalf("expected to find active job for nextcloud")
	}

	res := map[string]interface{}{"container": "nextcloud-app"}
	j.Complete(res)

	if j.Status != JobStatusCompleted {
		t.Fatalf("expected completed, got %s", j.Status)
	}
	if j.CompletedAt == nil {
		t.Fatalf("expected non-nil completedAt")
	}

	// Should no longer be active
	active = store.FindActiveByTarget("nextcloud")
	if active != nil {
		t.Fatalf("expected nil active job after completion")
	}
}

func TestJobFailure(t *testing.T) {
	store := &JobStore{
		jobs: make(map[string]*Job),
		seq:  make([]string, 0),
	}

	j := store.Create("deploy", "failapp", "Deploy failapp")
	j.Fail(errors.New("image pull failed"), 1)

	if j.Status != JobStatusFailed {
		t.Fatalf("expected failed status, got %s", j.Status)
	}
	if j.ExitCode != 1 {
		t.Fatalf("expected exit code 1, got %d", j.ExitCode)
	}
	if j.Error != "image pull failed" {
		t.Fatalf("expected 'image pull failed', got '%s'", j.Error)
	}
}

func TestJobStoreRetention(t *testing.T) {
	store := &JobStore{
		jobs: make(map[string]*Job),
		seq:  make([]string, 0),
	}

	for i := 0; i < 60; i++ {
		// Retention evicts terminal jobs only; complete each so the cap
		// applies (running-job retention is covered separately below).
		store.Create("deploy", fmt.Sprintf("app-%d", i), "title").Complete(nil)
	}

	list := store.List(100)
	if len(list) != maxRetainedJobs {
		t.Fatalf("expected %d retained jobs, got %d", maxRetainedJobs, len(list))
	}
	// Newest should be app-59
	if list[0].Target != "app-59" {
		t.Fatalf("expected newest target app-59, got %s", list[0].Target)
	}
}

func TestFailIfRunning(t *testing.T) {
	store := &JobStore{
		jobs: make(map[string]*Job),
		seq:  make([]string, 0),
	}

	j := store.Create("deploy", "app", "Deploy app")
	j.FailIfRunning(errors.New("interrupted"))
	if j.Status != JobStatusFailed {
		t.Fatalf("expected failed after FailIfRunning on running job, got %s", j.Status)
	}
	if j.CompletedAt == nil {
		t.Fatal("expected non-nil completedAt after FailIfRunning")
	}
	if j.Error != "interrupted" {
		t.Fatalf("expected interrupted error, got %q", j.Error)
	}

	// A second FailIfRunning must not overwrite the terminal state.
	j.FailIfRunning(errors.New("again"))
	if j.Error != "interrupted" {
		t.Fatalf("second FailIfRunning overwrote terminal state: %q", j.Error)
	}

	// A completed job is untouched.
	done := store.Create("deploy", "app2", "Deploy app2")
	done.Complete(nil)
	done.FailIfRunning(errors.New("late"))
	if done.Status != JobStatusCompleted {
		t.Fatalf("FailIfRunning must not fail a completed job, got %s", done.Status)
	}
}

func TestJobStoreRetentionKeepsRunningJobs(t *testing.T) {
	store := &JobStore{
		jobs: make(map[string]*Job),
		seq:  make([]string, 0),
	}

	// Oldest job stays running; everything after it finishes. Retention
	// must evict finished jobs and keep the running one pollable, even
	// though it is the oldest entry.
	oldest := store.Create("deploy", "long-running", "Deploy long-running")
	for i := 0; i < maxRetainedJobs+5; i++ {
		store.Create("deploy", fmt.Sprintf("app-%d", i), "title").Complete(nil)
	}

	if got := store.Get(oldest.ID); got != oldest {
		t.Fatal("running job was evicted by retention; its pollers would see JOB_NOT_FOUND mid-operation")
	}
	if active := store.FindActiveByTarget("long-running"); active == nil {
		t.Fatal("running job no longer findable by target after retention pressure")
	}
	if list := store.List(100); len(list) > maxRetainedJobs+1 {
		t.Fatalf("retention kept %d jobs, want at most %d once terminal jobs are evictable", len(list), maxRetainedJobs+1)
	}
}

func TestLineWriter(t *testing.T) {
	var sb strings.Builder
	var lines []string

	lw := newLineWriter(&sb, func(line string) {
		lines = append(lines, line)
	})

	_, _ = lw.Write([]byte("first line\nsec"))
	_, _ = lw.Write([]byte("ond line\nthird"))
	lw.Flush()

	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d: %v", len(lines), lines)
	}
	if lines[0] != "first line" || lines[1] != "second line" || lines[2] != "third" {
		t.Fatalf("unexpected line contents: %v", lines)
	}
	if sb.String() != "first line\nsecond line\nthird" {
		t.Fatalf("unexpected sb content: %s", sb.String())
	}
}
