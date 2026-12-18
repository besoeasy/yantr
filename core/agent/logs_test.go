package agent

import (
	"context"
	"testing"
)

func TestContainerLogsTimestampsOption(t *testing.T) {
	e := newTestEnv(t)
	e.podman.logs = "2026-01-01T00:00:00Z hello\n"
	e.sendCommand(700, "cmd-logs-ts", "container.logs", map[string]any{
		"id":         "abc123",
		"tail":       50,
		"timestamps": true,
	})
	if err := e.agent.PollOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	res := resultByID(t, e, "cmd-logs-ts")
	if !res.OK {
		t.Fatalf("logs failed: %s", res.Error)
	}
	if !e.podman.logsTimestamps {
		t.Fatal("timestamps flag was not passed to Podman")
	}
	payload := decodeResult[map[string]any](t, res)
	if payload["logs"] != e.podman.logs {
		t.Fatalf("logs payload = %v", payload)
	}
}
