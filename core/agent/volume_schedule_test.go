package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScheduledVolumeBackupsRunAndPrune(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	fake := &fakeVolumeBackup{}
	e.agent.VolumeBackups = fake
	e.podman.volumes = []VolumeInfo{{Name: "app_data"}, {Name: "other"}}

	// Configure schedule via command.
	e.sendCommand(500, "cmd-sched", "volume.backup.schedule", map[string]any{
		"volume":         "app_data",
		"interval_hours": 2,
		"retention":      2,
		"enabled":        true,
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	res := resultByID(t, e, "cmd-sched")
	if !res.OK {
		t.Fatalf("schedule failed: %s", res.Error)
	}
	sched := decodeResult[VolumeBackupSchedule](t, res)
	if sched.Volume != "app_data" || sched.IntervalHours != 2 || sched.Retention != 2 || !sched.Enabled {
		t.Fatalf("schedule = %+v", sched)
	}

	// Create pre-existing archives, including a similarly-named volume's file
	// that pruning must leave alone.
	dir := e.agent.volumeBackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	names := []string{
		"app_data-20260101-000000.tar.gz",
		"app_data-20260101-010000.tar.gz",
		"app_data-20260101-020000.tar.gz",
		"other-20260101-000000.tar.gz",
	}
	for i, name := range names {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		mt := base.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}

	// Not due yet.
	future := time.Unix(sched.NextRunAt, 0).UTC().Add(-time.Minute)
	if got := e.agent.RunScheduledBackups(ctx, future); len(got) != 0 {
		t.Fatalf("premature backup = %v", got)
	}

	due := time.Unix(sched.NextRunAt, 0).UTC()
	created := e.agent.RunScheduledBackups(ctx, due)
	if len(created) != 1 || created[0].Volume != "app_data" {
		t.Fatalf("created = %+v", created)
	}
	got := e.agent.backupSchedulesSnapshot()
	if len(got) != 1 || got[0].LastFile != created[0].File || got[0].LastError != "" {
		t.Fatalf("schedules after run = %+v", got)
	}
	if got[0].LastRunAt != due.Unix() || got[0].NextRunAt != due.Add(2*time.Hour).Unix() {
		t.Fatalf("schedule timing = %+v", got[0])
	}

	// Retention keeps only 2 app_data archives: the new one and the newest old.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var appFiles, otherFiles int
	for _, entry := range entries {
		if entry.Name() == "other-20260101-000000.tar.gz" {
			otherFiles++
		}
		if filepath.Ext(entry.Name()) == ".gz" && len(entry.Name()) > len("app_data-") && entry.Name()[:len("app_data-")] == "app_data-" {
			appFiles++
		}
	}
	if appFiles != 2 || otherFiles != 1 {
		t.Fatalf("app files = %d, other files = %d", appFiles, otherFiles)
	}
	if _, err := os.Stat(filepath.Join(dir, "app_data-20260101-020000.tar.gz")); err != nil {
		t.Fatalf("newest old archive should remain: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "app_data-20260101-000000.tar.gz")); !os.IsNotExist(err) {
		t.Fatalf("oldest archive should be pruned, err = %v", err)
	}

	schedules := e.agent.backupSchedulesSnapshot()
	if len(schedules) != 1 {
		t.Fatalf("expected persisted schedule, got %+v", schedules)
	}
}

func TestVolumeBackupScheduleValidationAndDisable(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.podman.volumes = []VolumeInfo{{Name: "app_data"}}

	e.sendCommand(510, "bad-interval", "volume.backup.schedule", map[string]any{
		"volume": "app_data", "interval_hours": 0, "retention": 3, "enabled": true,
	})
	e.sendCommand(511, "bad-retention", "volume.backup.schedule", map[string]any{
		"volume": "app_data", "interval_hours": 6, "retention": 0, "enabled": true,
	})
	e.sendCommand(512, "missing", "volume.backup.schedule", map[string]any{
		"volume": "nope", "interval_hours": 6, "retention": 3, "enabled": true,
	})
	e.sendCommand(513, "bad-name", "volume.backup.schedule", map[string]any{
		"volume": "../evil", "interval_hours": 6, "retention": 3, "enabled": true,
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"bad-interval", "bad-retention", "missing", "bad-name"} {
		if res := resultByID(t, e, id); res.OK {
			t.Fatalf("%s should have failed", id)
		}
	}

	e.sendCommand(514, "enable", "volume.backup.schedule", map[string]any{
		"volume": "app_data", "interval_hours": 24, "retention": 5, "enabled": true,
	})
	e.sendCommand(515, "disable", "volume.backup.schedule", map[string]any{
		"volume": "app_data", "enabled": false,
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if res := resultByID(t, e, "enable"); !res.OK {
		t.Fatalf("enable failed: %s", res.Error)
	}
	disabled := decodeResult[VolumeBackupSchedule](t, resultByID(t, e, "disable"))
	if disabled.Enabled || disabled.Volume != "app_data" {
		t.Fatalf("disabled = %+v", disabled)
	}
	if got := e.agent.backupSchedulesSnapshot(); len(got) != 0 {
		t.Fatalf("schedules after disable = %+v", got)
	}
}

func TestVolumeBackupRunNowAppliesRetention(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	fake := &fakeVolumeBackup{}
	e.agent.VolumeBackups = fake
	e.podman.volumes = []VolumeInfo{{Name: "app_data"}}

	e.sendCommand(520, "cmd-sched", "volume.backup.schedule", map[string]any{
		"volume":         "app_data",
		"interval_hours": 6,
		"retention":      2,
		"enabled":        true,
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if res := resultByID(t, e, "cmd-sched"); !res.OK {
		t.Fatalf("schedule failed: %s", res.Error)
	}
	dir := e.agent.volumeBackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, name := range []string{
		"app_data-20260101-000000.tar.gz",
		"app_data-20260101-010000.tar.gz",
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		mt := base.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}

	e.sendCommand(521, "cmd-run", "volume.backup.run", map[string]any{"volume": "app_data"})
	e.sendCommand(522, "cmd-run-missing", "volume.backup.run", map[string]any{"volume": "nope"})
	e.sendCommand(523, "cmd-run-bad", "volume.backup.run", map[string]any{"volume": "../evil"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	res := resultByID(t, e, "cmd-run")
	if !res.OK {
		t.Fatalf("run now failed: %s", res.Error)
	}
	payload := decodeResult[map[string]any](t, res)
	if payload["pruned"] != float64(1) || payload["retention"] != float64(2) {
		t.Fatalf("run payload = %+v", payload)
	}
	backup, ok := payload["backup"].(map[string]any)
	if !ok || backup["volume"] != "app_data" {
		t.Fatalf("backup payload = %+v", payload["backup"])
	}
	if len(fake.exported) != 1 || fake.exported[0] != "app_data" {
		t.Fatalf("exported = %v", fake.exported)
	}
	got := e.agent.backupSchedulesSnapshot()
	if len(got) != 1 || got[0].LastFile != backup["file"] || got[0].LastError != "" || got[0].LastRunAt == 0 {
		t.Fatalf("schedule after manual run = %+v", got)
	}
	for _, id := range []string{"cmd-run-missing", "cmd-run-bad"} {
		if resultByID(t, e, id).OK {
			t.Fatalf("%s should have failed", id)
		}
	}
}
