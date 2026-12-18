package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// VolumeBackupRunner exports a named volume to a gzip-compressed tar archive
// and imports one back. It is an interface so tests can substitute a fake.
type VolumeBackupRunner interface {
	Export(ctx context.Context, volume, dest string) error
	Import(ctx context.Context, volume, src string) error
}

// SystemVolumeBackup uses the remote podman CLI to move volume tarballs. The
// archive is gzipped in Go so exports stay small on disk and imports accept
// both gzipped and plain tar files.
type SystemVolumeBackup struct{}

func NewSystemVolumeBackup() *SystemVolumeBackup { return &SystemVolumeBackup{} }

func (s *SystemVolumeBackup) Export(ctx context.Context, volume, dest string) error {
	cmd := exec.CommandContext(ctx, "podman", "volume", "export", volume)
	cmd.Env = podmanCLIEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	tmp := dest + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	gz := gzip.NewWriter(f)
	_, copyErr := io.Copy(gz, stdout)
	closeGzErr := gz.Close()
	closeFileErr := f.Close()
	waitErr := cmd.Wait()
	if copyErr != nil || closeGzErr != nil || closeFileErr != nil || waitErr != nil {
		_ = os.Remove(tmp)
		reason := copyErr
		if reason == nil {
			reason = closeGzErr
		}
		if reason == nil {
			reason = closeFileErr
		}
		if reason == nil {
			reason = waitErr
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("podman volume export: %w: %s", reason, msg)
		}
		return fmt.Errorf("podman volume export: %w", reason)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *SystemVolumeBackup) Import(ctx context.Context, volume, src string) error {
	// podman volume import requires the target volume to exist.
	create := exec.CommandContext(ctx, "podman", "volume", "create", volume)
	create.Env = podmanCLIEnv()
	if out, err := create.CombinedOutput(); err != nil {
		if !strings.Contains(strings.ToLower(string(out)), "exists") {
			return fmt.Errorf("create volume: %w: %s", err, strings.TrimSpace(string(out)))
		}
	}
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	var reader io.Reader = f
	head := make([]byte, 2)
	n, readErr := io.ReadFull(f, head)
	if readErr == nil && n == 2 && head[0] == 0x1f && head[1] == 0x8b {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		gz, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer gz.Close()
		reader = gz
	} else if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "podman", "volume", "import", volume, "-")
	cmd.Env = podmanCLIEnv()
	cmd.Stdin = reader
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("podman volume import: %w: %s", err, msg)
		}
		return fmt.Errorf("podman volume import: %w", err)
	}
	return nil
}

func (a *Agent) volumeBackupDir() string {
	return filepath.Join(a.DataDir, "backups", "volumes")
}

func (a *Agent) exportVolumeBackup(ctx context.Context, name string) (VolumeBackup, error) {
	dir := a.volumeBackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return VolumeBackup{}, err
	}
	now := time.Now().UTC()
	base := fmt.Sprintf("%s-%s", name, now.Format("20060102-150405"))
	dst := filepath.Join(dir, base+".tar.gz")
	for i := 2; ; i++ {
		if _, err := os.Stat(dst); errors.Is(err, os.ErrNotExist) {
			break
		} else if err != nil {
			return VolumeBackup{}, err
		}
		dst = filepath.Join(dir, fmt.Sprintf("%s-%d.tar.gz", base, i))
	}
	if err := a.VolumeBackups.Export(ctx, name, dst); err != nil {
		return VolumeBackup{}, err
	}
	stat, err := os.Stat(dst)
	if err != nil {
		return VolumeBackup{}, err
	}
	return VolumeBackup{
		Volume:    name,
		File:      filepath.Base(dst),
		Path:      dst,
		Bytes:     stat.Size(),
		CreatedAt: now.Unix(),
	}, nil
}

var backupFileRe = regexp.MustCompile(`^(.*)-(\d{8}-\d{6})(?:-\d+)?\.tar\.gz$`)

// listVolumeBackups returns local archives in the backup directory, newest
// first, optionally filtered to one volume.
func (a *Agent) listVolumeBackups(volume string) ([]VolumeBackup, error) {
	dir := a.volumeBackupDir()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []VolumeBackup{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []VolumeBackup{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".tar.gz") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		parsedVolume := ""
		createdAt := info.ModTime().UTC().Unix()
		if matches := backupFileRe.FindStringSubmatch(name); len(matches) == 3 {
			parsedVolume = matches[1]
			if ts, parseErr := time.Parse("20060102-150405", matches[2]); parseErr == nil {
				// Filenames store UTC timestamps; fall back to mtime if the
				// name does not parse.
				createdAt = ts.UTC().Unix()
			}
		}
		if volume != "" && parsedVolume != volume {
			continue
		}
		out = append(out, VolumeBackup{
			Volume:    parsedVolume,
			File:      name,
			Path:      filepath.Join(dir, name),
			Bytes:     info.Size(),
			CreatedAt: createdAt,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].File > out[j].File
	})
	return out, nil
}

func (a *Agent) removeVolumeBackup(file string) error {
	if file == "" {
		return errors.New("backup file is required")
	}
	if filepath.Base(file) != file || strings.ContainsAny(file, `/\`) {
		return errors.New("backup file must be a file name without directories")
	}
	if !strings.HasSuffix(file, ".tar.gz") {
		return errors.New("backup file must end in .tar.gz")
	}
	path := filepath.Join(a.volumeBackupDir(), file)
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("backup %q not found", file)
		}
		return err
	}
	return nil
}

func (a *Agent) importVolumeBackup(ctx context.Context, name, path string) (VolumeBackup, error) {
	if path == "" {
		return VolumeBackup{}, errors.New("backup file path is required")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(a.volumeBackupDir(), path)
	}
	path = filepath.Clean(path)
	stat, err := os.Stat(path)
	if err != nil {
		return VolumeBackup{}, fmt.Errorf("backup file: %w", err)
	}
	if stat.IsDir() {
		return VolumeBackup{}, fmt.Errorf("backup file %q is a directory", path)
	}
	if err := a.VolumeBackups.Import(ctx, name, path); err != nil {
		return VolumeBackup{}, err
	}
	return VolumeBackup{
		Volume:    name,
		File:      filepath.Base(path),
		Path:      path,
		Bytes:     stat.Size(),
		CreatedAt: time.Now().UTC().Unix(),
	}, nil
}
