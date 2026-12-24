package agent

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/besoeasy/yantr/daemon/rabta"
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

func TestContainerLogsTrimmedUnderRabtaLimit(t *testing.T) {
	e := newTestEnv(t)
	raw := make([]byte, 120*1024)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	tailMarker := "\nTAIL-MARKER-END\n"
	e.podman.logs = base64.StdEncoding.EncodeToString(raw) + tailMarker
	e.sendCommand(701, "cmd-logs-big", "container.logs", map[string]any{
		"id":   "abc123",
		"tail": 500,
	})
	if err := e.agent.PollOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, ev := range e.relay.events {
		if ev.Collection != ResultCollection {
			continue
		}
		b, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		if len(b) > rabta.MaxEventBytes {
			t.Fatalf("result event = %d bytes, exceeds limit %d", len(b), rabta.MaxEventBytes)
		}
	}
	res := resultByID(t, e, "cmd-logs-big")
	if !res.OK {
		t.Fatalf("logs failed: %s", res.Error)
	}
	payload := decodeResult[map[string]any](t, res)
	logs, _ := payload["logs"].(string)
	if !strings.HasPrefix(logs, logsTruncatedPrefix) {
		t.Fatalf("expected truncated prefix, got start %q", logs[:min(40, len(logs))])
	}
	if !strings.HasSuffix(logs, tailMarker) {
		t.Fatalf("expected newest tail marker to be preserved")
	}
}
