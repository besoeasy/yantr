package agent

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/besoeasy/yantr/daemon/compose"
)

var stackIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,48}$`)

const (
	MinExpiryHours     = 1
	MaxExpiryHours     = 720
	stackSuffixLen     = 8
	stackSuffixChars   = "abcdefghjkmnpqrstuvwxyz23456789"
	stackIDSuffixTries = 20
)

// stackRandRead is a variable so tests can force suffix collisions.
var stackRandRead = rand.Read

// StackStore owns the stack cache under <data>/stacks and rehydrates it from
// Podman container labels. The files are a disposable cache: container labels
// are the durable source of truth.
type StackStore struct {
	Dir     string
	Compose ComposeRunner
	Podman  Podman
	// TunnelToken resolves a stack's named-tunnel token when building the
	// label record. Optional.
	TunnelToken func(id string) string

	syncMu sync.Mutex
}

type stackMetaFile struct {
	ID        string           `json:"id"`
	Revision  int64            `json:"revision,omitempty"`
	Metadata  compose.Metadata `json:"metadata"`
	Proxy     *ProxyBinding    `json:"proxy,omitempty"`
	CreatedAt int64            `json:"created_at"`
	UpdatedAt int64            `json:"updated_at"`
	ExpiresAt int64            `json:"expires_at,omitempty"`
}

// DeployOptions are the per-deploy transformations applied to the compose
// file before it is stored and started.
type DeployOptions struct {
	ExpiresIn     int                    `json:"expires_in,omitempty"`
	PortOverrides []compose.PortOverride `json:"port_overrides,omitempty"`
}

func NewStackStore(dataDir string, runner ComposeRunner) *StackStore {
	return &StackStore{Dir: filepath.Join(dataDir, "stacks"), Compose: runner}
}

func ProjectName(id string) string { return "yantr-" + id }

func StackDir(dataDir, id string) string {
	return filepath.Join(dataDir, "stacks", id)
}

// Slug turns a display name into a stack id.
func Slug(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	return s
}

func (s *StackStore) stackPath(id string) (string, error) {
	if !stackIDRe.MatchString(id) {
		return "", fmt.Errorf("invalid stack id %q", id)
	}
	return filepath.Join(s.Dir, id), nil
}

func randomStackSuffix() (string, error) {
	var raw [stackSuffixLen]byte
	if _, err := stackRandRead(raw[:]); err != nil {
		return "", err
	}
	out := make([]byte, stackSuffixLen)
	for i, b := range raw {
		out[i] = stackSuffixChars[int(b)%len(stackSuffixChars)]
	}
	return string(out), nil
}

// createStackDir picks a fresh ID for a new deploy: the x-yantr display name
// only supplies a readable prefix, while the random suffix makes every deploy
// its own stack. os.Mkdir commits the choice atomically so concurrent deploys
// cannot claim the same directory.
func (s *StackStore) createStackDir(name string) (string, string, error) {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return "", "", err
	}
	base := Slug(name)
	if base == "" {
		base = "stack"
	}
	for attempt := 0; attempt < stackIDSuffixTries; attempt++ {
		suffix, err := randomStackSuffix()
		if err != nil {
			return "", "", err
		}
		id := base + "-" + suffix
		dir, err := s.stackPath(id)
		if err != nil {
			return "", "", err
		}
		if err := os.Mkdir(dir, 0o755); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", "", err
		}
		return id, dir, nil
	}
	return "", "", fmt.Errorf("could not allocate a unique stack id for %q", name)
}

func readMeta(dir string) (*stackMetaFile, error) {
	data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return nil, err
	}
	var m stackMetaFile
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *StackStore) toInfo(m *stackMetaFile, dir string) StackInfo {
	return StackInfo{
		ID:             m.ID,
		Metadata:       m.Metadata,
		Status:         "unknown",
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
		ExpiresAt:      m.ExpiresAt,
		ComposePath:    filepath.Join(dir, "compose.yml"),
		RunComposePath: filepath.Join(dir, "compose.run.yml"),
		Dir:            dir,
		ProjectName:    ProjectName(m.ID),
	}
}

func (s *StackStore) syncFromPodman(ctx context.Context) {
	if s.Podman == nil {
		return
	}
	containers, err := s.Podman.Containers(ctx)
	if err != nil {
		return
	}
	s.Sync(containers)
}

// Sync reconstructs any missing stack cache directories from the labels on
// Podman containers. The highest-revision record wins when containers
// disagree (for example while a redeploy is still rolling).
func (s *StackStore) Sync(containers []ContainerInfo) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	best := map[string]*stackRecord{}
	for _, c := range containers {
		if c.Labels == nil || c.Labels["yantr.system"] != "" {
			continue
		}
		if c.Labels[compose.StackManagedLabel] != "true" {
			continue
		}
		id := c.Labels[compose.StackIDLabel]
		if !stackIDRe.MatchString(id) {
			continue
		}
		encoded := c.Labels[compose.StackRecordLabel]
		if encoded == "" {
			continue
		}
		rec, err := decodeStackRecord(encoded)
		if err != nil || rec.ID != id {
			continue
		}
		if cur := best[id]; cur == nil || rec.Revision > cur.Revision {
			best[id] = rec
		}
	}
	ids := make([]string, 0, len(best))
	for id := range best {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		rec := best[id]
		dir := filepath.Join(s.Dir, id)
		if existing, err := readMeta(dir); err == nil && existing.Revision >= rec.Revision {
			if _, statErr := os.Stat(filepath.Join(dir, "compose.run.yml")); statErr != nil {
				_, _ = s.writeRuntimeFromRecord(dir, rec)
			}
			continue
		}
		if err := s.writeRecordCache(dir, rec); err != nil {
			continue
		}
	}
}

func (s *StackStore) writeRecordCache(dir string, rec *stackRecord) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	meta := &stackMetaFile{
		ID:        rec.ID,
		Revision:  rec.Revision,
		Metadata:  rec.Metadata,
		Proxy:     rec.Proxy,
		CreatedAt: rec.CreatedAt,
		UpdatedAt: rec.UpdatedAt,
		ExpiresAt: rec.ExpiresAt,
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
		Schema:      stackRecordSchema,
		Revision:    meta.Revision,
		ID:          meta.ID,
		Metadata:    meta.Metadata,
		Compose:     string(content),
		Env:         env,
		Proxy:       meta.Proxy,
		TunnelToken: token,
		CreatedAt:   meta.CreatedAt,
		UpdatedAt:   meta.UpdatedAt,
		ExpiresAt:   meta.ExpiresAt,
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
func (s *StackStore) List() ([]StackInfo, error) {
	s.syncFromPodman(context.Background())
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return []StackInfo{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []StackInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(s.Dir, e.Name())
		m, err := readMeta(dir)
		if err != nil {
			continue
		}
		out = append(out, s.toInfo(m, dir))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if out == nil {
		out = []StackInfo{}
	}
	return out, nil
}

// Get returns one stack.
func (s *StackStore) Get(id string) (StackInfo, error) {
	s.syncFromPodman(context.Background())
	dir, err := s.stackPath(id)
	if err != nil {
		return StackInfo{}, err
	}
	m, err := readMeta(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return StackInfo{}, fmt.Errorf("stack %q not found", id)
		}
		return StackInfo{}, err
	}
	return s.toInfo(m, dir), nil
}

// Deploy validates a compose file, applies requested port overrides and
// temporary-install labels, writes it into the stack directory and runs
// `up -d`.
func (s *StackStore) Deploy(ctx context.Context, id, content string, env map[string]string, opts DeployOptions, onLine func(string)) (StackInfo, error) {
	file, err := compose.Parse([]byte(content))
	if err != nil {
		return StackInfo{}, err
	}
	if opts.ExpiresIn < 0 || opts.ExpiresIn > MaxExpiryHours {
		return StackInfo{}, fmt.Errorf("expires_in must be between %d and %d hours", MinExpiryHours, MaxExpiryHours)
	}
	overrides := compose.NormalizePortOverrides(opts.PortOverrides)
	if len(overrides) > 0 {
		if err := validatePortOverrides(overrides); err != nil {
			return StackInfo{}, err
		}
		rewritten, err := compose.ApplyPortOverrides([]byte(content), overrides)
		if err != nil {
			return StackInfo{}, err
		}
		content = string(rewritten)
	}

	id = strings.TrimSpace(id)
	var dir string
	if id == "" {
		id, dir, err = s.createStackDir(file.Metadata.Name)
		if err != nil {
			return StackInfo{}, err
		}
	} else {
		s.syncFromPodman(ctx)
		dir, err = s.stackPath(id)
		if err != nil {
			return StackInfo{}, err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return StackInfo{}, err
		}
	}
	now := time.Now().Unix()
	meta := &stackMetaFile{ID: id, Revision: 1, Metadata: file.Metadata, CreatedAt: now, UpdatedAt: now}
	if prev, err := readMeta(dir); err == nil {
		meta.CreatedAt = prev.CreatedAt
		meta.Revision = prev.Revision + 1
		// Keep an internet-sharing binding and temporary expiry across
		// redeploys unless the new deploy explicitly sets another lifetime.
		meta.Proxy = prev.Proxy
		meta.ExpiresAt = prev.ExpiresAt
	}
	if opts.ExpiresIn > 0 {
		meta.ExpiresAt = now + int64(opts.ExpiresIn)*3600
	}
	if meta.ExpiresAt > 0 {
		stamped, err := compose.ApplyExpirationLabels([]byte(content), meta.ExpiresAt)
		if err != nil {
			return StackInfo{}, err
		}
		content = string(stamped)
	} else {
		cleared, err := compose.ClearExpirationLabels([]byte(content))
		if err != nil {
			return StackInfo{}, err
		}
		content = string(cleared)
	}

	metaPath := filepath.Join(dir, "meta.json")
	// Write meta before compose so a failed compose up still leaves the stack
	// listed with its metadata and error surfaced to the caller.
	if err := writeJSONAtomic(metaPath, meta); err != nil {
		return StackInfo{}, err
	}
	composePath := filepath.Join(dir, "compose.yml")
	if err := writeFileAtomic(composePath, []byte(content), 0o644); err != nil {
		return StackInfo{}, err
	}
	if err := writeEnvFile(filepath.Join(dir, ".env"), env); err != nil {
		return StackInfo{}, err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		return StackInfo{}, err
	}
	info := s.toInfo(meta, dir)
	_, runErr := s.runCompose(ctx, dir, ProjectName(id), runtimePath, onLine, "up", "-d")
	if runErr != nil {
		return info, fmt.Errorf("compose up: %w", runErr)
	}
	return info, nil
}

// Validate parses a compose file and reports its metadata without writing or
// deploying anything.
func (s *StackStore) Validate(content string) (StackValidation, error) {
	file, err := compose.Parse([]byte(content))
	if err != nil {
		return StackValidation{}, err
	}
	return StackValidation{
		Valid:    true,
		Name:     file.Metadata.Name,
		Services: len(file.Services),
	}, nil
}

// Files returns the stored compose text and environment for one stack.
func (s *StackStore) Files(id string) (StackDetail, error) {
	info, err := s.Get(id)
	if err != nil {
		return StackDetail{}, err
	}
	content, err := os.ReadFile(info.ComposePath)
	if err != nil {
		return StackDetail{}, err
	}
	env, err := readEnvFile(filepath.Join(info.Dir, ".env"))
	if err != nil {
		return StackDetail{}, err
	}
	return StackDetail{ID: info.ID, Compose: string(content), Env: env}, nil
}

// Update redeploys the stored compose file and environment in place under the
// same stack ID (for example after editing the stack's .env file).
func (s *StackStore) Update(ctx context.Context, id string, onLine func(string)) (StackInfo, error) {
	detail, err := s.Files(id)
	if err != nil {
		return StackInfo{}, err
	}
	return s.Deploy(ctx, detail.ID, detail.Compose, detail.Env, DeployOptions{}, onLine)
}

// Duplicate deploys the stored compose file and environment as a new stack
// with a freshly generated ID. The copy keeps the display metadata but not the
// original's internet-sharing binding or temporary-install expiry.
func (s *StackStore) Duplicate(ctx context.Context, id string, onLine func(string)) (StackInfo, error) {
	info, err := s.Get(id)
	if err != nil {
		return StackInfo{}, err
	}
	content, err := os.ReadFile(info.ComposePath)
	if err != nil {
		return StackInfo{}, err
	}
	cleared, err := compose.ClearExpirationLabels(content)
	if err != nil {
		return StackInfo{}, err
	}
	env, err := readEnvFile(filepath.Join(info.Dir, ".env"))
	if err != nil {
		return StackInfo{}, err
	}
	return s.Deploy(ctx, "", string(cleared), env, DeployOptions{}, onLine)
}

func (s *StackStore) Rename(id, name string) (StackInfo, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return StackInfo{}, errors.New("stack name is required")
	}
	if len(name) > 120 {
		return StackInfo{}, errors.New("stack name must be 120 characters or fewer")
	}
	id = strings.TrimSpace(id)
	s.syncFromPodman(context.Background())
	dir, err := s.stackPath(id)
	if err != nil {
		return StackInfo{}, err
	}
	m, err := readMeta(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return StackInfo{}, fmt.Errorf("stack %q not found", id)
		}
		return StackInfo{}, err
	}
	prev := *m
	m.Metadata.Name = name
	m.UpdatedAt = time.Now().Unix()
	m.Revision++
	if err := writeJSONAtomic(filepath.Join(dir, "meta.json"), m); err != nil {
		return StackInfo{}, err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		_ = writeJSONAtomic(filepath.Join(dir, "meta.json"), &prev)
		return StackInfo{}, err
	}
	if _, err := s.runCompose(context.Background(), dir, ProjectName(id), runtimePath, nil, "up", "-d"); err != nil {
		_ = writeJSONAtomic(filepath.Join(dir, "meta.json"), &prev)
		_, _ = s.writeRuntimeCompose(id)
		return StackInfo{}, fmt.Errorf("apply stack labels: %w", err)
	}
	return s.toInfo(m, dir), nil
}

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
func (s *StackStore) runCompose(ctx context.Context, dir, project, composePath string, onLine func(string), action ...string) (string, error) {
	if onLine != nil {
		if streaming, ok := s.Compose.(StreamingCompose); ok {
			return streaming.RunStream(ctx, dir, project, composePath, onLine, action...)
		}
	}
	return s.Compose.Run(ctx, dir, project, composePath, action...)
}

// Up starts an existing stack again and refreshes its container labels from
// the current stack record.
func (s *StackStore) Up(ctx context.Context, id string, onLine func(string)) (string, error) {
	info, err := s.Get(id)
	if err != nil {
		return "", err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		return "", err
	}
	return s.runCompose(ctx, info.Dir, info.ProjectName, runtimePath, onLine, "up", "-d")
}

// Down stops the stack's containers while keeping them (and their labels) so
// the stack remains discoverable after a restart or reinstall. Delete removes
// containers.
func (s *StackStore) Down(ctx context.Context, id string, onLine func(string)) (string, error) {
	info, err := s.Get(id)
	if err != nil {
		return "", err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		return "", err
	}
	return s.runCompose(ctx, info.Dir, info.ProjectName, runtimePath, onLine, "stop")
}

// Pull downloads the latest images referenced by the stack's compose file
// without recreating containers, so a following update/restart uses them.
func (s *StackStore) Pull(ctx context.Context, id string, onLine func(string)) (string, error) {
	info, err := s.Get(id)
	if err != nil {
		return "", err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		return "", err
	}
	return s.runCompose(ctx, info.Dir, info.ProjectName, runtimePath, onLine, "pull")
}

// Restart restarts the stack's containers.
func (s *StackStore) Restart(ctx context.Context, id string, onLine func(string)) (string, error) {
	info, err := s.Get(id)
	if err != nil {
		return "", err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		return "", err
	}
	return s.runCompose(ctx, info.Dir, info.ProjectName, runtimePath, onLine, "restart")
}

// Delete runs down and removes the stack directory.
func (s *StackStore) Delete(ctx context.Context, id string, onLine func(string)) (string, error) {
	info, err := s.Get(id)
	if err != nil {
		return "", err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		return "", err
	}
	out, downErr := s.runCompose(ctx, info.Dir, info.ProjectName, runtimePath, onLine, "down")
	if downErr != nil {
		// Keep the cache when containers could not be removed: their labels
		// still describe a live stack and will rehydrate it anyway.
		return out, fmt.Errorf("compose down: %w", downErr)
	}
	if err := os.RemoveAll(info.Dir); err != nil {
		return out, err
	}
	return out, nil
}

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
