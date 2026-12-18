package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	minBackupIntervalHours = 1
	maxBackupIntervalHours = 24 * 30
	minBackupRetention     = 1
	maxBackupRetention     = 100
)

var backupArchiveSuffixRe = regexp.MustCompile(`^\d{8}-\d{6}(-\d+)?\.tar\.gz$`)

func (a *Agent) backupSchedulePath() string {
	return filepath.Join(a.DataDir, "backups", "schedules.json")
}

func (a *Agent) loadBackupSchedulesLocked() ([]VolumeBackupSchedule, error) {
	data, err := os.ReadFile(a.backupSchedulePath())
	if errors.Is(err, os.ErrNotExist) {
		return []VolumeBackupSchedule{}, nil
	}
	if err != nil {
		return nil, err
	}
	var schedules []VolumeBackupSchedule
	if len(strings.TrimSpace(string(data))) == 0 {
		return []VolumeBackupSchedule{}, nil
	}
	if err := json.Unmarshal(data, &schedules); err != nil {
		return nil, err
	}
	if schedules == nil {
		schedules = []VolumeBackupSchedule{}
	}
	sort.Slice(schedules, func(i, j int) bool { return schedules[i].Volume < schedules[j].Volume })
	return schedules, nil
}

func (a *Agent) saveBackupSchedulesLocked(schedules []VolumeBackupSchedule) error {
	path := a.backupSchedulePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if schedules == nil {
		schedules = []VolumeBackupSchedule{}
	}
	sort.Slice(schedules, func(i, j int) bool { return schedules[i].Volume < schedules[j].Volume })
	data, err := json.MarshalIndent(schedules, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (a *Agent) backupSchedulesSnapshot() []VolumeBackupSchedule {
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	schedules, err := a.loadBackupSchedulesLocked()
	if err != nil || len(schedules) == 0 {
		return nil
	}
	return schedules
}

func (a *Agent) setVolumeBackupSchedule(ctx context.Context, args volumeBackupScheduleArgs) (VolumeBackupSchedule, error) {
	name := strings.TrimSpace(args.Volume)
	if !validVolumeNameRe.MatchString(name) {
		return VolumeBackupSchedule{}, fmt.Errorf("invalid volume name %q", name)
	}
	if !args.Enabled {
		a.backupMu.Lock()
		defer a.backupMu.Unlock()
		schedules, err := a.loadBackupSchedulesLocked()
		if err != nil {
			return VolumeBackupSchedule{}, err
		}
		kept := schedules[:0]
		for _, s := range schedules {
			if s.Volume != name {
				kept = append(kept, s)
			}
		}
		if err := a.saveBackupSchedulesLocked(kept); err != nil {
			return VolumeBackupSchedule{}, err
		}
		return VolumeBackupSchedule{Volume: name, Enabled: false}, nil
	}
	if args.IntervalHours < minBackupIntervalHours || args.IntervalHours > maxBackupIntervalHours {
		return VolumeBackupSchedule{}, fmt.Errorf("interval_hours must be between %d and %d", minBackupIntervalHours, maxBackupIntervalHours)
	}
	if args.Retention < minBackupRetention || args.Retention > maxBackupRetention {
		return VolumeBackupSchedule{}, fmt.Errorf("retention must be between %d and %d", minBackupRetention, maxBackupRetention)
	}
	exists, err := a.Podman.VolumeExists(ctx, name)
	if err != nil {
		return VolumeBackupSchedule{}, err
	}
	if !exists {
		return VolumeBackupSchedule{}, fmt.Errorf("volume %q not found", name)
	}
	now := time.Now().UTC()
	schedule := VolumeBackupSchedule{
		Volume:        name,
		IntervalHours: args.IntervalHours,
		Retention:     args.Retention,
		Enabled:       true,
		NextRunAt:     now.Add(time.Duration(args.IntervalHours) * time.Hour).Unix(),
	}
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	schedules, err := a.loadBackupSchedulesLocked()
	if err != nil {
		return VolumeBackupSchedule{}, err
	}
	for _, existing := range schedules {
		if existing.Volume == name {
			schedule.LastRunAt = existing.LastRunAt
			schedule.LastFile = existing.LastFile
			break
		}
	}
	replaced := false
	for i := range schedules {
		if schedules[i].Volume == name {
			schedules[i] = schedule
			replaced = true
			break
		}
	}
	if !replaced {
		schedules = append(schedules, schedule)
	}
	if err := a.saveBackupSchedulesLocked(schedules); err != nil {
		return VolumeBackupSchedule{}, err
	}
	return schedule, nil
}

func (a *Agent) backupScheduleLoop(ctx context.Context) {
	a.runDueBackups(ctx)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.runDueBackups(ctx)
		}
	}
}

func (a *Agent) runDueBackups(ctx context.Context) {
	if len(a.backupSchedulesSnapshot()) == 0 {
		return
	}
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	a.RunScheduledBackups(runCtx, time.Now().UTC())
}

// RunScheduledBackups exports every enabled volume whose NextRunAt is due and
// prunes old archives to each schedule's retention count. It returns the
// backups it created. Failures are recorded on the schedule's LastError.
func (a *Agent) RunScheduledBackups(ctx context.Context, now time.Time) []VolumeBackup {
	a.backupMu.Lock()
	schedules, err := a.loadBackupSchedulesLocked()
	a.backupMu.Unlock()
	if err != nil || len(schedules) == 0 {
		if err != nil {
			a.logf("yantr: load backup schedules: %v", err)
		}
		return nil
	}
	nowUnix := now.UTC().Unix()
	var created []VolumeBackup
	for i := range schedules {
		s := &schedules[i]
		if !s.Enabled {
			continue
		}
		if s.NextRunAt != 0 && nowUnix < s.NextRunAt {
			continue
		}
		exists, existsErr := a.Podman.VolumeExists(ctx, s.Volume)
		var backup VolumeBackup
		var runErr error
		switch {
		case existsErr != nil:
			runErr = existsErr
		case !exists:
			runErr = fmt.Errorf("volume %q not found", s.Volume)
		default:
			backup, runErr = a.exportVolumeBackup(ctx, s.Volume)
			if runErr == nil {
				if pruneErr := a.pruneVolumeBackups(s.Volume, s.Retention); pruneErr != nil {
					runErr = fmt.Errorf("prune backups: %w", pruneErr)
				}
			}
		}
		s.LastRunAt = nowUnix
		s.NextRunAt = now.Add(time.Duration(s.IntervalHours) * time.Hour).Unix()
		if runErr != nil {
			s.LastError = runErr.Error()
			a.logf("yantr: scheduled backup for %s: %v", s.Volume, runErr)
			continue
		}
		s.LastError = ""
		s.LastFile = backup.File
		created = append(created, backup)
	}
	a.backupMu.Lock()
	err = a.saveBackupSchedulesLocked(schedules)
	a.backupMu.Unlock()
	if err != nil {
		a.logf("yantr: save backup schedules: %v", err)
	}
	return created
}

func (a *Agent) pruneVolumeBackups(volume string, retention int) error {
	_, err := a.pruneVolumeBackupsCount(volume, retention)
	return err
}

// pruneVolumeBackupsCount deletes older automatic archives for one volume
// beyond retention and reports how many files were removed.
func (a *Agent) pruneVolumeBackupsCount(volume string, retention int) (int, error) {
	if retention < 1 {
		retention = 1
	}
	dir := a.volumeBackupDir()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	prefix := volume + "-"
	type archive struct {
		path    string
		modTime time.Time
		name    string
	}
	var matches []archive
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		rest := strings.TrimPrefix(name, prefix)
		if !backupArchiveSuffixRe.MatchString(rest) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		matches = append(matches, archive{
			path:    filepath.Join(dir, name),
			modTime: info.ModTime(),
			name:    name,
		})
	}
	if len(matches) <= retention {
		return 0, nil
	}
	sort.Slice(matches, func(i, j int) bool {
		if !matches[i].modTime.Equal(matches[j].modTime) {
			return matches[i].modTime.After(matches[j].modTime)
		}
		return matches[i].name > matches[j].name
	})
	removed := 0
	for _, old := range matches[retention:] {
		if err := os.Remove(old.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// runVolumeBackupNow exports a single volume immediately. If the volume has an
// enabled schedule, its retention is applied and the schedule metadata is
// updated so the panel shows the manual run.
func (a *Agent) runVolumeBackupNow(ctx context.Context, volume string) (map[string]any, error) {
	name := strings.TrimSpace(volume)
	if !validVolumeNameRe.MatchString(name) {
		return nil, fmt.Errorf("invalid volume name %q", name)
	}
	exists, err := a.Podman.VolumeExists(ctx, name)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("volume %q not found", name)
	}
	a.backupMu.Lock()
	schedules, err := a.loadBackupSchedulesLocked()
	if err != nil {
		a.backupMu.Unlock()
		return nil, err
	}
	retention := 0
	for _, s := range schedules {
		if s.Volume == name && s.Enabled {
			retention = s.Retention
		}
	}
	a.backupMu.Unlock()

	backup, err := a.exportVolumeBackup(ctx, name)
	if err != nil {
		return nil, err
	}
	pruned := 0
	if retention > 0 {
		pruned, err = a.pruneVolumeBackupsCount(name, retention)
		if err != nil {
			return nil, fmt.Errorf("prune backups: %w", err)
		}
	}
	now := time.Now().UTC()
	a.backupMu.Lock()
	schedules, loadErr := a.loadBackupSchedulesLocked()
	if loadErr == nil {
		changed := false
		for i := range schedules {
			if schedules[i].Volume != name || !schedules[i].Enabled {
				continue
			}
			schedules[i].LastRunAt = now.Unix()
			schedules[i].LastFile = backup.File
			schedules[i].LastError = ""
			if schedules[i].NextRunAt > 0 {
				schedules[i].NextRunAt = now.Add(time.Duration(schedules[i].IntervalHours) * time.Hour).Unix()
			}
			changed = true
		}
		if changed {
			if saveErr := a.saveBackupSchedulesLocked(schedules); saveErr != nil {
				a.logf("yantr: save backup schedules: %v", saveErr)
			}
		}
	}
	a.backupMu.Unlock()
	return map[string]any{"backup": backup, "pruned": pruned, "retention": retention}, nil
}
