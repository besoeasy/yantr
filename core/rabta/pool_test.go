package rabta

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestPoolPublishFansOutAndToleratesFailures(t *testing.T) {
	var okHits, failHits atomic.Int32
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		okHits.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer okSrv.Close()
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		failHits.Add(1)
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer failSrv.Close()

	pool := NewPool([]string{okSrv.URL, failSrv.URL})
	if err := pool.Publish(context.Background(), Event{ID: "e1"}); err != nil {
		t.Fatalf("Publish = %v, want success with one healthy relay", err)
	}
	if okHits.Load() != 1 || failHits.Load() != 1 {
		t.Errorf("hits = ok:%d fail:%d, want 1 and 1", okHits.Load(), failHits.Load())
	}
}

func TestPoolPublishFailsWhenAllRelaysFail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer srv.Close()

	pool := NewPool([]string{srv.URL})
	if err := pool.Publish(context.Background(), Event{ID: "e1"}); err == nil {
		t.Fatal("Publish = nil, want error")
	}
}

func TestPoolQueryMergesAndDeduplicates(t *testing.T) {
	serve := func(ids ...string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			events := make([]Event, len(ids))
			for i, id := range ids {
				events[i] = Event{ID: id}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"events": events})
		}))
	}
	a := serve("1", "2")
	defer a.Close()
	b := serve("2", "3")
	defer b.Close()

	pool := NewPool([]string{a.URL, b.URL})
	events, err := pool.Query(context.Background(), Filter{Collection: "yantr/cmd"})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 {
		t.Fatalf("events = %+v, want 3 deduplicated", events)
	}
	seen := map[string]bool{}
	for _, ev := range events {
		seen[ev.ID] = true
	}
	for _, id := range []string{"1", "2", "3"} {
		if !seen[id] {
			t.Errorf("missing event %q", id)
		}
	}
}

func TestPoolQueryFailsOnlyWhenEveryRelayFails(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"events": []Event{{ID: "a"}}})
	}))
	defer good.Close()

	pool := NewPool([]string{bad.URL, good.URL})
	events, err := pool.Query(context.Background(), Filter{})
	if err != nil {
		t.Fatalf("Query = %v, want success with one healthy relay", err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %+v, want 1", events)
	}

	onlyBad := NewPool([]string{bad.URL})
	if _, err := onlyBad.Query(context.Background(), Filter{}); err == nil {
		t.Fatal("Query = nil error, want failure when every relay fails")
	}
}

func TestPoolNormalizesAndDeduplicatesRelays(t *testing.T) {
	pool := NewPool([]string{" https://a.example/ ", "https://a.example", "", "https://b.example"})
	got := pool.Relays()
	want := []string{"https://a.example", "https://b.example"}
	if len(got) != len(want) {
		t.Fatalf("Relays = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Relays = %v, want %v", got, want)
		}
	}
	empty := NewPool(nil)
	if empty.Enabled() {
		t.Error("empty pool Enabled = true")
	}
	if _, err := empty.Query(context.Background(), Filter{}); err == nil {
		t.Error("empty pool Query = nil error, want error")
	}
}

func TestQueryFollowsPagination(t *testing.T) {
	var cursors []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/events" {
			http.NotFound(w, r)
			return
		}
		cursor := r.URL.Query().Get("cursor")
		cursors = append(cursors, cursor)
		w.Header().Set("Content-Type", "application/json")
		switch cursor {
		case "":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"events":      []Event{{ID: "a"}, {ID: "b"}},
				"next_cursor": "c1",
			})
		case "c1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"events":      []Event{{ID: "c"}},
				"next_cursor": nil,
			})
		default:
			t.Errorf("unexpected cursor %q", cursor)
		}
	}))
	defer srv.Close()

	c := NewPool([]string{srv.URL})
	events, err := c.Query(context.Background(), Filter{Collection: "yantr/cmd", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 {
		t.Fatalf("events = %d, want 3: %+v", len(events), events)
	}
	if len(cursors) != 2 || cursors[0] != "" || cursors[1] != "c1" {
		t.Errorf("cursors = %v", cursors)
	}
}

func TestQuerySendsETag(t *testing.T) {
	const etag = `"v1"`
	var conditional []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conditional = append(conditional, r.Header.Get("If-None-Match"))
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"events":      []Event{{ID: "a"}},
			"next_cursor": nil,
		})
	}))
	defer srv.Close()

	c := NewPool([]string{srv.URL})
	if _, err := c.Query(context.Background(), Filter{Collection: "yantr/cmd"}); err != nil {
		t.Fatal(err)
	}
	events, err := c.Query(context.Background(), Filter{Collection: "yantr/cmd"})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Errorf("events = %+v, want none on 304", events)
	}
	if len(conditional) != 2 || conditional[0] != "" || conditional[1] != etag {
		t.Errorf("If-None-Match headers = %v", conditional)
	}
}

func TestQueryStopsOnRepeatedCursor(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"events":      []Event{{ID: "a"}},
			"next_cursor": "same",
		})
	}))
	defer srv.Close()

	c := NewPool([]string{srv.URL})
	events, err := c.Query(context.Background(), Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Errorf("events = %d", len(events))
	}
	if calls > 2 {
		t.Errorf("repeated cursor caused %d calls", calls)
	}
}

func TestRelayTransportAvoidsMultiplexedStall(t *testing.T) {
	pool := NewPool([]string{"https://rabta.space"})
	if pool.http.Timeout != relayTimeout {
		t.Errorf("client timeout = %v, want %v", pool.http.Timeout, relayTimeout)
	}
	tr, ok := pool.http.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", pool.http.Transport)
	}
	if tr.ForceAttemptHTTP2 {
		t.Error("relay transport enables HTTP/2; a stale multiplexed connection can wedge every poll")
	}
	if tr.DialContext == nil {
		t.Error("relay transport has no dial timeout")
	}
	if tr.TLSHandshakeTimeout <= 0 || tr.ExpectContinueTimeout <= 0 {
		t.Error("relay transport is missing handshake bounds")
	}
	if tr.IdleConnTimeout <= 0 || tr.IdleConnTimeout > time.Minute {
		t.Errorf("IdleConnTimeout = %v, want a bounded refresh window", tr.IdleConnTimeout)
	}
	if tr.MaxIdleConnsPerHost <= 0 {
		t.Errorf("MaxIdleConnsPerHost = %d, want positive", tr.MaxIdleConnsPerHost)
	}
}

func TestQueryRecoversAfterTimedOutConnection(t *testing.T) {
	var hits atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			select {
			case <-r.Context().Done():
			case <-release:
			}
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"events": []Event{{ID: "ok"}}})
	}))
	defer srv.Close()

	pool := newPool([]string{srv.URL}, 250*time.Millisecond)
	if _, err := pool.Query(context.Background(), Filter{}); err == nil {
		t.Fatal("first query = nil error, want timeout")
	}
	close(release)
	events, err := pool.Query(context.Background(), Filter{})
	if err != nil {
		t.Fatalf("second query = %v, want recovery on a fresh connection", err)
	}
	if len(events) != 1 || events[0].ID != "ok" {
		t.Fatalf("events = %+v, want [ok]", events)
	}
}
