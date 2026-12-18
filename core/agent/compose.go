package agent

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/besoeasy/yantr/core/podman"
)

// ComposeRunner runs compose project actions.
type ComposeRunner interface {
	Run(ctx context.Context, dir, project, composePath string, action ...string) (string, error)
}

// StreamingCompose is an optional ComposeRunner that reports output lines as
// they arrive, so a deploy can show its progress while it runs.
type StreamingCompose interface {
	RunStream(ctx context.Context, dir, project, composePath string, onLine func(string), action ...string) (string, error)
}

// SystemCompose shells out to `podman compose` or `podman-compose`.
type SystemCompose struct {
	mu   sync.Mutex
	bin  string
	base []string
}

func NewSystemCompose() *SystemCompose { return &SystemCompose{} }

// podmanCLIEnv returns the process environment for podman CLI calls, with the
// remote socket overrides pointing at the node's Podman service.
func podmanCLIEnv() []string {
	socket := podman.SocketPath
	overrides := map[string]string{
		"CONTAINER_HOST": "unix://" + socket,
		"PODMAN_HOST":    "unix://" + socket,
		"DOCKER_HOST":    "unix://" + socket,
		"PODMAN_SOCKET":  socket,
	}
	env := os.Environ()
	out := make([]string, 0, len(env)+len(overrides))
	for _, kv := range env {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		if _, covered := overrides[key]; !covered {
			out = append(out, kv)
		}
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

func (s *SystemCompose) env() []string {
	return podmanCLIEnv()
}

func (s *SystemCompose) detect(ctx context.Context) (string, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// A found runner is kept; a failed lookup is retried on the next call so
	// installing compose no longer needs a node restart.
	if s.bin != "" {
		return s.bin, s.base, nil
	}
	if forced := strings.TrimSpace(os.Getenv("YANTR_COMPOSE_BIN")); forced != "" {
		if !strings.Contains(forced, " ") {
			if _, err := exec.LookPath(forced); err != nil {
				return "", nil, fmt.Errorf("YANTR_COMPOSE_BIN %q: %w", forced, err)
			}
		}
		s.bin = forced
		s.base = nil
		return s.bin, s.base, nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := probe(probeCtx, s.env(), "podman", "compose", "version"); err == nil {
		s.bin = "podman"
		s.base = []string{"compose"}
		return s.bin, s.base, nil
	}
	if err := probe(probeCtx, s.env(), "podman-compose", "version"); err == nil {
		s.bin = "podman-compose"
		return s.bin, nil, nil
	}
	return "", nil, fmt.Errorf("no compose runner found: install podman-compose or the podman compose provider")
}

func probe(ctx context.Context, env []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	return cmd.Run()
}

func (s *SystemCompose) Run(ctx context.Context, dir, project, composePath string, action ...string) (string, error) {
	return s.run(ctx, dir, project, composePath, nil, action...)
}

func (s *SystemCompose) RunStream(ctx context.Context, dir, project, composePath string, onLine func(string), action ...string) (string, error) {
	return s.run(ctx, dir, project, composePath, onLine, action...)
}

func (s *SystemCompose) run(ctx context.Context, dir, project, composePath string, onLine func(string), action ...string) (string, error) {
	bin, base, err := s.detect(ctx)
	if err != nil {
		return "", err
	}
	parts := []string{bin}
	parts = append(parts, base...)
	parts = append(parts, "-p", project, "-f", composePath)
	parts = append(parts, action...)

	var cmd *exec.Cmd
	if len(base) > 0 && bin == "podman" {
		// invoked through a shell-free exec so args with spaces stay intact
		cmdArgs := append(append([]string{}, base...), "-p", project, "-f", composePath)
		cmdArgs = append(cmdArgs, action...)
		cmd = exec.CommandContext(ctx, bin, cmdArgs...)
	} else if strings.Contains(bin, " ") {
		// YANTR_COMPOSE_BIN may be a full command line, e.g. "python3 -m podman_compose"
		full := append(strings.Fields(bin), "-p", project, "-f", composePath)
		full = append(full, action...)
		cmd = exec.CommandContext(ctx, full[0], full[1:]...)
	} else {
		cmdArgs := []string{"-p", project, "-f", composePath}
		cmdArgs = append(cmdArgs, action...)
		cmd = exec.CommandContext(ctx, bin, cmdArgs...)
	}
	cmd.Dir = dir
	cmd.Env = s.env()
	out := &lineWriter{onLine: onLine}
	cmd.Stdout = out
	cmd.Stderr = out
	err = cmd.Run()
	out.Flush()
	text := strings.TrimSpace(out.String())
	if err != nil {
		if text != "" {
			return text, fmt.Errorf("%s: %w: %s", strings.Join(parts, " "), err, text)
		}
		return text, fmt.Errorf("%s: %w", strings.Join(parts, " "), err)
	}
	return text, nil
}

// lineWriter keeps the whole output for the caller and hands complete lines to
// a callback as they are written.
type lineWriter struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	pending []byte
	onLine  func(string)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	if w.onLine != nil {
		w.pending = append(w.pending, p...)
		for {
			i := bytes.IndexByte(w.pending, '\n')
			if i < 0 {
				break
			}
			line := strings.TrimRight(string(w.pending[:i]), "\r")
			w.pending = w.pending[i+1:]
			if strings.TrimSpace(line) != "" {
				w.onLine(line)
			}
		}
	}
	return len(p), nil
}

func (w *lineWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func (w *lineWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.onLine == nil || len(w.pending) == 0 {
		return
	}
	line := strings.TrimSpace(string(w.pending))
	w.pending = nil
	if line != "" {
		w.onLine(line)
	}
}
