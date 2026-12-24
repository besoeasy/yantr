package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/besoeasy/yantr/daemon/compose"
)

func TestSuggestPortsSkipsUsedAndKeepsAnonymous(t *testing.T) {
	used := map[int]bool{5255: true, 5256: true, 5258: true}
	reqs := []PortSuggestionRequest{
		{IsNamed: true},
		{IsNamed: false},
		{IsNamed: true},
		{IsNamed: true},
	}
	got := SuggestPorts(used, reqs)
	if len(got) != 4 {
		t.Fatalf("suggestions = %+v", got)
	}
	want := []PortSuggestion{
		{IsNamed: true, SuggestedPort: 5257, IsOriginal: false},
		{IsNamed: false, IsOriginal: true},
		{IsNamed: true, SuggestedPort: 5259, IsOriginal: false},
		{IsNamed: true, SuggestedPort: 5260, IsOriginal: false},
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("suggestion %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if SuggestPorts(nil, nil) == nil {
		t.Error("empty result should be an empty slice, not nil")
	}
}

func TestPortSuggestCommandAndHTTP(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	// fakePodman already binds 8080; add 5255 so the suggestion must skip it.
	e.podman.containers = append(e.podman.containers, ContainerInfo{
		ID:    "other",
		Name:  "other",
		State: "running",
		Ports: []PortMapping{{ContainerPort: 80, HostPort: 5255, Protocol: "tcp"}},
	})
	e.sendCommand(700, "cmd-ports", "ports.suggest", map[string]any{
		"ports": []map[string]any{{"is_named": true}, {"is_named": false}},
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	res := resultByID(t, e, "cmd-ports")
	if !res.OK {
		t.Fatalf("ports.suggest failed: %s", res.Error)
	}
	got := decodeResult[PortSuggestResult](t, res)
	if len(got.Suggestions) != 2 || got.Suggestions[0].SuggestedPort != 5256 ||
		!got.Suggestions[1].IsOriginal {
		t.Fatalf("suggestions = %+v", got.Suggestions)
	}
	if len(got.UsedPorts) != 2 || got.UsedPorts[0] != 5255 || got.UsedPorts[1] != 8080 {
		t.Fatalf("used ports = %v", got.UsedPorts)
	}

	// HTTP surface mirrors the command.
	srv := httptest.NewServer(Handler(e.agent))
	defer srv.Close()

	body := bytes.NewBufferString(`{"ports":[{"is_named":true}]}`)
	httpRes, err := http.Post(srv.URL+"/api/ports/suggest", "application/json", body)
	if err != nil {
		t.Fatal(err)
	}
	defer httpRes.Body.Close()
	if httpRes.StatusCode != http.StatusOK {
		t.Fatalf("suggest status = %d", httpRes.StatusCode)
	}
	var httpSuggest PortSuggestResult
	if err := json.NewDecoder(httpRes.Body).Decode(&httpSuggest); err != nil {
		t.Fatal(err)
	}
	if len(httpSuggest.Suggestions) != 1 || httpSuggest.Suggestions[0].SuggestedPort != 5256 {
		t.Fatalf("http suggestions = %+v", httpSuggest)
	}

	usedRes, err := http.Get(srv.URL + "/api/ports/used")
	if err != nil {
		t.Fatal(err)
	}
	defer usedRes.Body.Close()
	var used PortsUsedResult
	if err := json.NewDecoder(usedRes.Body).Decode(&used); err != nil {
		t.Fatal(err)
	}
	if used.Count != 2 || len(used.Ports) != 2 {
		t.Fatalf("used = %+v", used)
	}
}

func TestDeployTemporaryExpiryAndOverrides(t *testing.T) {
	store := NewStackStore(t.TempDir(), &fakeCompose{})
	ctx := context.Background()
	before := time.Now().Unix()
	info, err := store.Deploy(ctx, "demo", demoCompose, nil, DeployOptions{
		ExpiresIn: 6,
		PortOverrides: []compose.PortOverride{
			{Service: "web", ContainerPort: 3000, Protocol: "tcp", HostPort: 5300},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	after := time.Now().Unix()
	if info.ExpiresAt < before+6*3600 || info.ExpiresAt > after+6*3600 {
		t.Fatalf("expires_at = %d (before=%d after=%d)", info.ExpiresAt, before, after)
	}
	composeData, err := os.ReadFile(info.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(composeData)
	for _, want := range []string{`5300:3000`, `yantr.expireAt: "` + strconv.FormatInt(info.ExpiresAt, 10) + `"`, `yantr.temporary: "true"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("stored compose missing %q:\n%s", want, text)
		}
	}

	// Update/redeploy keeps the existing expiry and labels.
	updated, err := store.Update(ctx, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ExpiresAt != info.ExpiresAt {
		t.Fatalf("update changed expiry: got %d want %d", updated.ExpiresAt, info.ExpiresAt)
	}

	// Duplicate is a fresh permanent stack with expiry labels removed.
	dup, err := store.Duplicate(ctx, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if dup.ExpiresAt != 0 {
		t.Fatalf("duplicate expiry = %d, want 0", dup.ExpiresAt)
	}
	dupData, err := os.ReadFile(dup.ComposePath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(dupData), "yantr.expireAt") || strings.Contains(string(dupData), "yantr.temporary") {
		t.Fatalf("duplicate kept expiry labels:\n%s", dupData)
	}

	if _, err := store.Deploy(ctx, "", demoCompose, nil, DeployOptions{ExpiresIn: MaxExpiryHours + 1}, nil); err == nil {
		t.Fatal("out-of-range expires_in should fail")
	}
}

func TestDeployRejectsDuplicateOverrideHostPorts(t *testing.T) {
	store := NewStackStore(t.TempDir(), &fakeCompose{})
	ctx := context.Background()
	_, err := store.Deploy(ctx, "", demoCompose, nil, DeployOptions{
		PortOverrides: []compose.PortOverride{
			{Service: "web", ContainerPort: 3000, Protocol: "tcp", HostPort: 5300},
			{Service: "web", ContainerPort: 3001, Protocol: "tcp", HostPort: 5300},
		},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "5300/tcp") {
		t.Fatalf("deploy error = %v, want duplicate host port rejection", err)
	}
	if stacks, err := store.List(); err != nil {
		t.Fatal(err)
	} else if len(stacks) != 0 {
		t.Fatalf("stacks = %+v, rejected deploy should not create a stack", stacks)
	}
}

func TestSweepExpiredStacksReapsOnlyExpired(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	store := e.agent.Stacks
	expired, err := store.Deploy(ctx, "old", demoCompose, nil, DeployOptions{ExpiresIn: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := store.Deploy(ctx, "fresh", demoCompose, nil, DeployOptions{ExpiresIn: 24}, nil)
	if err != nil {
		t.Fatal(err)
	}
	permanent, err := store.Deploy(ctx, "permanent", demoCompose, nil, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Move the expired stack's stamp into the past.
	meta, err := readMeta(expired.Dir)
	if err != nil {
		t.Fatal(err)
	}
	meta.ExpiresAt = time.Now().Add(-time.Minute).Unix()
	if err := writeJSONAtomic(filepath.Join(expired.Dir, "meta.json"), meta); err != nil {
		t.Fatal(err)
	}

	// A busy node skips the tick and leaves everything alone.
	e.agent.mutMu.Lock()
	e.agent.mutRunning = true
	e.agent.mutMu.Unlock()
	if removed := e.agent.sweepExpiredStacks(ctx, time.Now()); len(removed) != 0 {
		t.Fatalf("busy sweep removed %v", removed)
	}
	if _, err := store.Get(expired.ID); err != nil {
		t.Fatalf("expired stack removed while node busy: %v", err)
	}
	e.agent.mutMu.Lock()
	e.agent.mutRunning = false
	e.agent.mutMu.Unlock()

	removed := e.agent.sweepExpiredStacks(ctx, time.Now())
	if len(removed) != 1 || removed[0] != expired.ID {
		t.Fatalf("removed = %v, want [%s]", removed, expired.ID)
	}
	if _, err := store.Get(expired.ID); err == nil {
		t.Fatal("expired stack still listed after sweep")
	}
	for _, keep := range []StackInfo{fresh, permanent} {
		if _, err := store.Get(keep.ID); err != nil {
			t.Errorf("stack %s should have survived: %v", keep.ID, err)
		}
	}
	calls := strings.Join(e.compose.calls, "\n")
	if !strings.Contains(calls, "yantr-old:down") {
		t.Fatalf("compose down not called for expired stack: %v", e.compose.calls)
	}
	if strings.Contains(calls, "yantr-fresh:down") {
		t.Fatalf("fresh stack was torn down: %v", e.compose.calls)
	}
}
