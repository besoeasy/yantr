package agent

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

func TestHandlerRabtaRedirect(t *testing.T) {
	e := newTestEnv(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://example.com:2468/rabta?tab=events", nil)
	Handler(e.agent).ServeHTTP(rec, req)
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMovedPermanently)
	}
	if got := rec.Header().Get("Location"); got != "/rabta/?tab=events" {
		t.Fatalf("Location = %q", got)
	}
}

type seenRabtaRequest struct {
	method string
	path   string
	query  string
	host   string
	ae     string
}

func TestRabtaProxyRewritesPrefixAndPreservesPayload(t *testing.T) {
	var mu sync.Mutex
	var seen []seenRabtaRequest
	record := func(r *http.Request) {
		mu.Lock()
		seen = append(seen, seenRabtaRequest{
			method: r.Method,
			path:   r.URL.Path,
			query:  r.URL.RawQuery,
			host:   r.Host,
			ae:     r.Header.Get("Accept-Encoding"),
		})
		mu.Unlock()
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = io.WriteString(w, `<link href="/ui/styles.css"><link href="/api/v1/openapi.json"><a href="/api/v1">`)
		case "/ui/app.js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = io.WriteString(w, `import "/ui/lib/store.js"; fetch('/api/v1/node')`)
		case "/api/v1/events":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"events":[{"data":{"link":"/api/v1/keep"}}]}`)
		case "/api/v1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"base_path":"/api/v1","routes":{"GET /api/v1/events":"list"}}`)
		case "/api/v1/openapi.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"servers":[{"url":"/api/v1"}]}`)
		case "/api/v1/blobs":
			if r.Method != http.MethodPut {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Location", "/api/v1/blobs/abc123")
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"hash":"abc123"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)

	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mountRabtaProxy(mux, target)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	noRedirect := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := noRedirect.Get(srv.URL + "/rabta?tab=events")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("redirect status = %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Location"); got != "/rabta/?tab=events" {
		t.Fatalf("redirect Location = %q", got)
	}

	readBody := func(method, path, body string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, string(b)
	}

	resp, body := readBody(http.MethodGet, "/rabta/?tab=events", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("shell status = %d", resp.StatusCode)
	}
	for _, want := range []string{`/rabta/ui/styles.css`, `/rabta/api/v1/openapi.json`, `href="/rabta/api/v1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("shell missing %q in %q", want, body)
		}
	}

	resp, body = readBody(http.MethodGet, "/rabta/ui/app.js?v=1", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("asset status = %d", resp.StatusCode)
	}
	for _, want := range []string{`/rabta/ui/lib/store.js`, `/rabta/api/v1/node`} {
		if !strings.Contains(body, want) {
			t.Errorf("asset missing %q in %q", want, body)
		}
	}

	resp, body = readBody(http.MethodGet, "/rabta/api/v1/events?limit=1", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("events status = %d", resp.StatusCode)
	}
	if !strings.Contains(body, `"/api/v1/keep"`) || strings.Contains(body, `/rabta/api/v1/keep`) {
		t.Errorf("event payload was rewritten: %q", body)
	}

	_, body = readBody(http.MethodGet, "/rabta/api/v1", "")
	if !strings.Contains(body, `/rabta/api/v1`) || strings.Contains(body, `"/api/v1`) {
		t.Errorf("api index body = %q", body)
	}
	_, body = readBody(http.MethodGet, "/rabta/api/v1/openapi.json", "")
	if !strings.Contains(body, `"url":"/rabta/api/v1"`) {
		t.Errorf("openapi body = %q", body)
	}

	resp, _ = readBody(http.MethodPut, "/rabta/api/v1/blobs", `{}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("blob status = %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Location"); got != "/rabta/api/v1/blobs/abc123" {
		t.Fatalf("blob Location = %q", got)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 {
		t.Fatal("upstream saw no requests")
	}
	wantSeen := map[string]bool{
		"/":                    false,
		"/ui/app.js":           false,
		"/api/v1/events":       false,
		"/api/v1":              false,
		"/api/v1/openapi.json": false,
		"/api/v1/blobs":        false,
	}
	for _, r := range seen {
		if _, ok := wantSeen[r.path]; ok {
			wantSeen[r.path] = true
		}
		if r.host != target.Host {
			t.Errorf("upstream Host = %q, want %q", r.host, target.Host)
		}
		if r.ae != "identity" {
			t.Errorf("upstream Accept-Encoding = %q, want identity", r.ae)
		}
	}
	for path, ok := range wantSeen {
		if !ok {
			t.Errorf("upstream did not receive path %q", path)
		}
	}
	for _, r := range seen {
		if r.path == "/" && r.query != "tab=events" {
			t.Errorf("upstream shell query = %q", r.query)
		}
		if r.path == "/api/v1/events" && r.query != "limit=1" {
			t.Errorf("upstream events query = %q", r.query)
		}
	}
}

func TestRabtaProxyUnavailableReturnsBadGateway(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	upstream.Close()

	mux := http.NewServeMux()
	mountRabtaProxy(mux, target)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://example.com/rabta/ui/app.js", nil)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadGateway)
	}
	if !strings.Contains(rec.Body.String(), "rabta relay unavailable") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}
