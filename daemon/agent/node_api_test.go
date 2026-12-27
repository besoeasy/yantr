package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNodeAPILiveStatus(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	if _, err := e.agent.Stacks.Deploy(ctx, "demo", demoCompose, nil, DeployOptions{}, nil); err != nil {
		t.Fatal(err)
	}

	// The root and /api/node both serve the same JSON payload.
	for _, path := range []string{"/", "/api/node"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://example.com:2468"+path, nil)
		Handler(e.agent).ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s status = %d", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("%s content-type = %q", path, ct)
		}
		raw := rec.Body.String()
		for _, field := range []string{
			`"node_id"`,
			`"cpu_percent"`,
			`"mem_total_kb"`,
			`"mem_available_kb"`,
			`"net_rx_bytes"`,
			`"net_tx_bytes"`,
			`"disk_used_bytes"`,
			`"uptime_sec"`,
			`"load1"`,
			`"links"`,
			"http://example.com:8080",
		} {
			if !strings.Contains(raw, field) {
				t.Errorf("%s missing %s", path, field)
			}
		}
		var st struct {
			State
			Links []Link `json:"links"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		if st.NodeID != e.agent.ID.PubHex {
			t.Errorf("%s node_id = %q, want %q", path, st.NodeID, e.agent.ID.PubHex)
		}
		if len(st.Containers) != 1 {
			t.Fatalf("%s containers = %d, want 1", path, len(st.Containers))
		}
		if st.Containers[0].Stats == nil {
			t.Errorf("%s container stats missing (needs cpu_percent/mem per container)", path)
		}
		if len(st.Links) != 1 || st.Links[0].URL != "http://example.com:8080" {
			t.Errorf("%s links = %+v", path, st.Links)
		}
	}

	// The removed HTML page and font are no longer served.
	for _, path := range []string{"/assets/geist.woff2", "/nope"} {
		rec := httptest.NewRecorder()
		Handler(e.agent).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.com:2468"+path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", path, rec.Code)
		}
	}
}
