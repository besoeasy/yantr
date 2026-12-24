package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	dockectr "github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"

	"github.com/besoeasy/yantr/daemon/podman"
)

const (
	defaultExecTimeout = 150 * time.Second
	maxExecTimeout     = 150 * time.Second
	maxExecCommandLen  = 4096
	maxExecOutputBytes = 128 * 1024
)

var errExecOutputLimit = errors.New("exec output limit reached")

type limitedExecWriter struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (w *limitedExecWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	rem := w.limit - w.buf.Len()
	if rem <= 0 {
		w.truncated = true
		return 0, errExecOutputLimit
	}
	if len(p) > rem {
		w.buf.Write(p[:rem])
		w.truncated = true
		return rem, errExecOutputLimit
	}
	return w.buf.Write(p)
}

func (w *limitedExecWriter) snapshot() (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String(), w.truncated
}

func clampExecTimeout(d time.Duration) time.Duration {
	if d <= 0 {
		return defaultExecTimeout
	}
	if d < time.Second {
		return time.Second
	}
	if d > maxExecTimeout {
		return maxExecTimeout
	}
	return d
}

// Exec runs a non-interactive one-shot shell command inside a running container
// via `sh -c`, bounding both runtime and captured output.
func (p *SystemPodman) Exec(ctx context.Context, id string, command string, timeout time.Duration) (ExecResult, error) {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return ExecResult{}, errors.New("missing command")
	}
	if len(trimmed) > maxExecCommandLen {
		return ExecResult{}, fmt.Errorf("command exceeds %d bytes", maxExecCommandLen)
	}

	timeout = clampExecTimeout(timeout)
	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	created, err := podman.ContainerExecCreate(execCtx, id, dockectr.ExecOptions{
		AttachStdout: true,
		AttachStderr: true,
		Tty:          false,
		Cmd:          []string{"sh", "-c", trimmed},
	})
	if err != nil {
		return ExecResult{}, err
	}

	attach, err := podman.ContainerExecAttach(execCtx, created.ID, dockectr.ExecAttachOptions{Tty: false})
	if err != nil {
		return ExecResult{}, err
	}
	stopClose := context.AfterFunc(execCtx, func() {
		attach.Close()
	})
	defer func() {
		stopClose()
		attach.Close()
	}()

	writer := &limitedExecWriter{limit: maxExecOutputBytes}
	_, copyErr := stdcopy.StdCopy(writer, writer, attach.Reader)
	durationMs := time.Since(start).Milliseconds()

	output, truncated := writer.snapshot()
	timedOut := errors.Is(execCtx.Err(), context.DeadlineExceeded)
	if copyErr != nil && !timedOut && !errors.Is(copyErr, errExecOutputLimit) && !truncated {
		return ExecResult{}, copyErr
	}

	res := ExecResult{
		ID:         id,
		Command:    trimmed,
		Output:     output,
		Truncated:  truncated,
		TimedOut:   timedOut,
		DurationMs: durationMs,
	}
	if timedOut {
		res.ExitCode = -1
		return res, nil
	}

	inspectCtx, inspectCancel := context.WithTimeout(ctx, 3*time.Second)
	defer inspectCancel()
	if info, err := podman.ContainerExecInspect(inspectCtx, created.ID); err == nil {
		res.ExitCode = info.ExitCode
	}
	return res, nil
}
