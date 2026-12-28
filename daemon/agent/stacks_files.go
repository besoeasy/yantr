package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/besoeasy/yantr/daemon/compose"
)

func (s *StackStore) writeRecordCache(dir string, rec *stackRecord) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	meta := &stackMetaFile{
		ID:              rec.ID,
		Revision:        rec.Revision,
		Metadata:        rec.Metadata,
		Proxy:           rec.Proxy,
		Desired:         rec.Desired,
		StoppedServices: append([]string(nil), rec.StoppedServices...),
		CreatedAt:       rec.CreatedAt,
		UpdatedAt:       rec.UpdatedAt,
		ExpiresAt:       rec.ExpiresAt,
	}
	if err := writeJSONAtomic(filepath.Join(dir, "meta.json"), meta); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(dir, "compose.yml"), []byte(rec.Compose), 0o644); err != nil {
		return err
	}
	if err := writeEnvFile(filepath.Join(dir, ".env"), rec.Env); err != nil {
		return err
	}
	if _, err := s.writeRuntimeFromRecord(dir, rec); err != nil {
		return err
	}
	tokenPath := filepath.Join(dir, ".tunnel-token")
	if rec.TunnelToken != "" {
		_ = writeFileAtomic(tokenPath, []byte(rec.TunnelToken), 0o600)
	} else {
		_ = os.Remove(tokenPath)
	}
	return nil
}

func writeEnvFile(path string, env map[string]string) error {
	if len(env) == 0 {
		_ = os.Remove(path)
		return nil
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%s\n", k, env[k])
	}
	return writeFileAtomic(path, []byte(b.String()), 0o600)
}

// writeRuntimeCompose materializes the compose file passed to the compose
// runner. It carries the identity labels and the current stack record; the
// user-facing compose.yml stays clean.

func (s *StackStore) writeRuntimeCompose(id string) (string, error) {
	dir, err := s.stackPath(id)
	if err != nil {
		return "", err
	}
	meta, err := readMeta(dir)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(filepath.Join(dir, "compose.yml"))
	if err != nil {
		return "", err
	}
	env, err := readEnvFile(filepath.Join(dir, ".env"))
	if err != nil {
		return "", err
	}
	token := ""
	if s.TunnelToken != nil {
		token = s.TunnelToken(id)
	}
	rec := &stackRecord{
		Schema:          stackRecordSchema,
		Revision:        meta.Revision,
		ID:              meta.ID,
		Metadata:        meta.Metadata,
		Compose:         string(content),
		Env:             env,
		Proxy:           meta.Proxy,
		Desired:         desiredRecordValue(meta.Desired),
		StoppedServices: append([]string(nil), meta.StoppedServices...),
		TunnelToken:     token,
		CreatedAt:       meta.CreatedAt,
		UpdatedAt:       meta.UpdatedAt,
		ExpiresAt:       meta.ExpiresAt,
	}
	return s.writeRuntimeFromRecord(dir, rec)
}

func (s *StackStore) writeRuntimeFromRecord(dir string, rec *stackRecord) (string, error) {
	encoded, err := encodeStackRecord(rec)
	if err != nil {
		return "", err
	}
	common := map[string]string{
		compose.StackManagedLabel: "true",
		compose.StackIDLabel:      rec.ID,
		compose.StackSchemaLabel:  strconv.Itoa(stackRecordSchema),
		compose.StackRecordLabel:  encoded,
	}
	labeled, err := compose.ApplyStackLabels([]byte(rec.Compose), common)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "compose.run.yml")
	if err := writeFileAtomic(path, labeled, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// List returns all stacks with their x-yantr metadata.

func readEnvFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	env := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		env[strings.TrimSpace(line[:idx])] = line[idx+1:]
	}
	if len(env) == 0 {
		return nil, nil
	}
	return env, nil
}

// runCompose streams output when the runner supports it and a caller asked
// for progress.

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data, 0o644)
}
