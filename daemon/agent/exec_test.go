package agent

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/besoeasy/yantr/daemon/rabta"
)

func TestContainerExecCommand(t *testing.T) {
	e := newTestEnv(t)
	e.podman.execResult = ExecResult{
		Output:     "hello world\n",
		ExitCode:   0,
		DurationMs: 12,
	}

	e.sendCommand(800, "cmd-exec-ok", "container.exec", map[string]any{
		"id":          "abc123",
		"command":     "  echo hello world  ",
		"timeout_sec": 10,
	})
	if err := e.agent.PollOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.waitIdle()

	if e.podman.execCommand != "echo hello world" {
		t.Fatalf("exec command = %q, want trimmed command", e.podman.execCommand)
	}
	if e.podman.execTimeout != 10*time.Second {
		t.Fatalf("exec timeout = %v, want 10s", e.podman.execTimeout)
	}
	res := resultByID(t, e, "cmd-exec-ok")
	if !res.OK {
		t.Fatalf("expected ok result, got error: %s", res.Error)
	}
	got := decodeResult[ExecResult](t, res)
	if got.Output != "hello world\n" || got.ExitCode != 0 {
		t.Fatalf("unexpected exec result: %+v", got)
	}
}

func TestContainerExecValidation(t *testing.T) {
	e := newTestEnv(t)

	e.sendCommand(801, "cmd-exec-empty", "container.exec", map[string]any{
		"id":      "abc123",
		"command": "   ",
	})
	if err := e.agent.PollOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.waitIdle()
	if res := resultByID(t, e, "cmd-exec-empty"); res.OK || !strings.Contains(res.Error, "missing command") {
		t.Fatalf("expected missing command error, got %+v", res)
	}

	e.sendCommand(802, "cmd-exec-noid", "container.exec", map[string]any{
		"command": "ls",
	})
	if err := e.agent.PollOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.waitIdle()
	if res := resultByID(t, e, "cmd-exec-noid"); res.OK {
		t.Fatalf("expected missing id error, got %+v", res)
	}
}

func TestContainerExecFitsLargeOutputWithinRabtaLimit(t *testing.T) {
	e := newTestEnv(t)
	raw := make([]byte, 120*1024)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	headMarker := "HEAD-MARKER-START\n"
	e.podman.execResult = ExecResult{
		Output:   headMarker + base64.StdEncoding.EncodeToString(raw),
		ExitCode: 0,
	}

	e.sendCommand(803, "cmd-exec-big", "container.exec", map[string]any{
		"id":      "abc123",
		"command": "cat big.bin",
	})
	if err := e.agent.PollOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.waitIdle()

	for _, ev := range e.relay.events {
		if ev.Collection != ResultCollection {
			continue
		}
		b, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		if len(b) > rabta.MaxEventBytes {
			t.Fatalf("encoded event size %d exceeds %d", len(b), rabta.MaxEventBytes)
		}
	}
	res := resultByID(t, e, "cmd-exec-big")
	if !res.OK {
		t.Fatalf("expected ok result, got %s", res.Error)
	}
	got := decodeResult[ExecResult](t, res)
	if !got.Truncated {
		t.Fatal("expected truncated=true")
	}
	if !strings.HasPrefix(got.Output, headMarker) {
		t.Fatalf("expected head marker to be preserved, got start %q", got.Output[:min(40, len(got.Output))])
	}
	if !strings.HasSuffix(got.Output, execTruncatedSuffix) {
		t.Fatalf("expected truncation suffix, got tail %q", got.Output[len(got.Output)-min(48, len(got.Output)):])
	}
}

func TestLimitedExecWriter(t *testing.T) {
	w := &limitedExecWriter{limit: 5}
	n, err := w.Write([]byte("abc"))
	if err != nil || n != 3 {
		t.Fatalf("first write: n=%d err=%v", n, err)
	}
	n, err = w.Write([]byte("defgh"))
	if !errors.Is(err, errExecOutputLimit) || n != 2 {
		t.Fatalf("second write: n=%d err=%v", n, err)
	}
	out, trunc := w.snapshot()
	if out != "abcde" || !trunc {
		t.Fatalf("snapshot = (%q, %v), want (abcde, true)", out, trunc)
	}
}

func TestClampExecTimeout(t *testing.T) {
	if got := clampExecTimeout(0); got != defaultExecTimeout {
		t.Fatalf("0 -> %v, want %v", got, defaultExecTimeout)
	}
	if got := clampExecTimeout(100 * time.Millisecond); got != time.Second {
		t.Fatalf("100ms -> %v, want 1s", got)
	}
	if got := clampExecTimeout(10 * time.Minute); got != maxExecTimeout {
		t.Fatalf("10m -> %v, want %v", got, maxExecTimeout)
	}
	if got := clampExecTimeout(10 * time.Second); got != 10*time.Second {
		t.Fatalf("10s -> %v, want 10s", got)
	}
	if got := commandTimeout("container.exec"); got <= maxExecTimeout {
		t.Fatalf("commandTimeout(container.exec) = %v, want > %v", got, maxExecTimeout)
	}
}
