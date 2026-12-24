package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNodePageLiveStatus(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	if _, err := e.agent.Stacks.Deploy(ctx, "demo", demoCompose, nil, DeployOptions{}, nil); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://example.com:2468/", nil)
	Handler(e.agent).ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("page status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Live status",
		`id="lv-cpu"`,
		`id="lv-ram-bar"`,
		`id="lv-net-rx"`,
		`id="lv-containers"`,
		`id="lv-cpu-spark"`,
		"fetch('/api/node'",
		"setInterval(poll, 2000)",
		// Server-rendered first paint stays intact without JS.
		e.agent.ID.PubHex,
		"Web UI",
		"http://example.com:8080",
		"https://github.com/besoeasy/yantr",
		"besoeasy/yantr",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page missing %q", want)
		}
	}
	if strings.Contains(body, "/rabta") {
		t.Errorf("page still links to the removed bundled Rabta relay")
	}

	// The page ships its own copy of the panel typeface.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://example.com:2468/assets/geist.woff2", nil)
	Handler(e.agent).ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("font status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "font/woff2" {
		t.Errorf("font content-type = %q", ct)
	}
	if rec.Body.Len() == 0 {
		t.Error("font body is empty")
	}

	// The poll target returns the metrics the page renders from.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://example.com:2468/api/node", nil)
	Handler(e.agent).ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("api status = %d", rec.Code)
	}
	raw := rec.Body.String()
	for _, field := range []string{
		`"cpu_percent"`,
		`"mem_total_kb"`,
		`"mem_available_kb"`,
		`"net_rx_bytes"`,
		`"net_tx_bytes"`,
		`"disk_used_bytes"`,
		`"uptime_sec"`,
		`"load1"`,
	} {
		if !strings.Contains(raw, field) {
			t.Errorf("/api/node missing %s", field)
		}
	}
	var st State
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode /api/node: %v", err)
	}
	if len(st.Containers) != 1 {
		t.Fatalf("containers = %d, want 1", len(st.Containers))
	}
	if st.Containers[0].Stats == nil {
		t.Errorf("container stats missing from /api/node (page needs cpu_percent/mem per container)")
	}
}
