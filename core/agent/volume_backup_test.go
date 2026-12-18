package agent

import (
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeVolumeBackup struct {
	exported []string
	imported []string
	fail     error
}

func (f *fakeVolumeBackup) Export(ctx context.Context, volume, dest string) error {
	if f.fail != nil {
		return f.fail
	}
	f.exported = append(f.exported, volume)
	return os.WriteFile(dest, []byte("backup-data"), 0o600)
}

func (f *fakeVolumeBackup) Import(ctx context.Context, volume, src string) error {
	if f.fail != nil {
		return f.fail
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	f.imported = append(f.imported, volume+":"+string(data))
	return nil
}

func TestVolumeExportAndImportCommands(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	fake := &fakeVolumeBackup{}
	e.agent.VolumeBackups = fake
	e.podman.volumes = []VolumeInfo{{Name: "app_data"}}

	e.sendCommand(400, "cmd-export", "volume.export", map[string]any{"volume": "app_data"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	res := resultByID(t, e, "cmd-export")
	if !res.OK {
		t.Fatalf("export failed: %s", res.Error)
	}
	backup := decodeResult[VolumeBackup](t, res)
	if backup.Volume != "app_data" || backup.Bytes == 0 {
		t.Fatalf("backup = %+v", backup)
	}
	if !strings.HasPrefix(backup.File, "app_data-") || !strings.HasSuffix(backup.File, ".tar.gz") {
		t.Fatalf("backup file = %q", backup.File)
	}
	if !strings.HasPrefix(backup.Path, filepath.Join(e.dir, "backups", "volumes")) {
		t.Fatalf("backup path = %q", backup.Path)
	}
	if len(fake.exported) != 1 || fake.exported[0] != "app_data" {
		t.Fatalf("exported = %v", fake.exported)
	}

	// Import accepts a filename relative to the backups directory.
	e.sendCommand(401, "cmd-import", "volume.import", map[string]any{
		"volume": "restored",
		"path":   backup.File,
	})
	// Missing volume exports and invalid names fail clearly.
	e.sendCommand(402, "cmd-export-missing", "volume.export", map[string]any{"volume": "nope"})
	e.sendCommand(403, "cmd-export-bad", "volume.export", map[string]any{"volume": "../evil"})
	e.sendCommand(404, "cmd-import-missing", "volume.import", map[string]any{
		"volume": "restored",
		"path":   "does-not-exist.tar.gz",
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	importRes := resultByID(t, e, "cmd-import")
	if !importRes.OK {
		t.Fatalf("import failed: %s", importRes.Error)
	}
	imported := decodeResult[VolumeBackup](t, importRes)
	if imported.Volume != "restored" || imported.File != backup.File {
		t.Fatalf("imported = %+v", imported)
	}
	if len(fake.imported) != 1 || fake.imported[0] != "restored:backup-data" {
		t.Fatalf("imported calls = %v", fake.imported)
	}
	for _, id := range []string{"cmd-export-missing", "cmd-export-bad", "cmd-import-missing"} {
		if resultByID(t, e, id).OK {
			t.Fatalf("%s should have failed", id)
		}
	}
}

func TestSystemVolumeBackupGzipsAndRestores(t *testing.T) {
	dir := t.TempDir()
	capture := filepath.Join(dir, "captured.tar")
	script := `#!/bin/sh
if [ "$1" = "volume" ] && [ "$2" = "export" ]; then
  printf 'hello-tar-content'
  exit 0
fi
if [ "$1" = "volume" ] && [ "$2" = "create" ]; then
  exit 0
fi
if [ "$1" = "volume" ] && [ "$2" = "import" ]; then
  cat > "$FAKE_PODMAN_CAPTURE"
  exit 0
fi
echo "unexpected args: $@" >&2
exit 1
`
	bin := filepath.Join(dir, "podman")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_PODMAN_CAPTURE", capture)

	backup := &SystemVolumeBackup{}
	dest := filepath.Join(dir, "test.tar.gz")
	if err := backup.Export(context.Background(), "vol", dest); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	_ = gz.Close()
	_ = f.Close()
	if string(raw) != "hello-tar-content" {
		t.Fatalf("exported content = %q", raw)
	}

	if err := backup.Import(context.Background(), "vol2", dest); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello-tar-content" {
		t.Fatalf("imported content = %q", got)
	}
}

func TestVolumeBackupListAndRemove(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	dir := e.agent.volumeBackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	files := []string{
		"app_data-20260101-010000.tar.gz",
		"app_data-20260102-010000.tar.gz",
		"other-20260101-020000.tar.gz",
		"notes.txt",
	}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	e.sendCommand(600, "cmd-list-all", "volume.backup.list", nil)
	e.sendCommand(601, "cmd-list-app", "volume.backup.list", map[string]any{"volume": "app_data"})
	e.sendCommand(602, "cmd-list-bad", "volume.backup.list", map[string]any{"volume": "../evil"})
	e.sendCommand(603, "cmd-remove", "volume.backup.remove", map[string]any{"file": "app_data-20260101-010000.tar.gz"})
	e.sendCommand(604, "cmd-remove-traversal", "volume.backup.remove", map[string]any{"file": "../evil.tar.gz"})
	e.sendCommand(605, "cmd-remove-missing", "volume.backup.remove", map[string]any{"file": "nope-20260101-000000.tar.gz"})
	e.sendCommand(606, "cmd-remove-ext", "volume.backup.remove", map[string]any{"file": "notes.txt"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}

	all := decodeResult[[]VolumeBackup](t, resultByID(t, e, "cmd-list-all"))
	if len(all) != 3 {
		t.Fatalf("listed = %+v", all)
	}
	if all[0].File != "app_data-20260102-010000.tar.gz" || all[0].Volume != "app_data" {
		t.Fatalf("newest = %+v", all[0])
	}
	if all[0].CreatedAt != time.Date(2026, 1, 2, 1, 0, 0, 0, time.UTC).Unix() {
		t.Fatalf("created at = %d", all[0].CreatedAt)
	}
	app := decodeResult[[]VolumeBackup](t, resultByID(t, e, "cmd-list-app"))
	if len(app) != 2 {
		t.Fatalf("app list = %+v", app)
	}
	if resultByID(t, e, "cmd-list-bad").OK {
		t.Fatal("invalid volume list should fail")
	}
	if res := resultByID(t, e, "cmd-remove"); !res.OK {
		t.Fatalf("remove failed: %s", res.Error)
	}
	for _, id := range []string{"cmd-remove-traversal", "cmd-remove-missing", "cmd-remove-ext"} {
		if resultByID(t, e, id).OK {
			t.Fatalf("%s should have failed", id)
		}
	}
	after, err := e.agent.listVolumeBackups("")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 2 {
		t.Fatalf("after remove = %+v", after)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatalf("non-backup file should remain: %v", err)
	}
}
