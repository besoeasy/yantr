package rabta

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testRelayState struct {
	fail       atomic.Bool
	healthCode atomic.Int32
	posts      atomic.Int32
	attempts   atomic.Int32
	queries    atomic.Int32
	healthHits atomic.Int32
}

func newTestRelay(id string, st *testRelayState) *httptest.Server {
	if st == nil {
		st = &testRelayState{}
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/health":
			st.healthHits.Add(1)
			code := int(st.healthCode.Load())
			if code == 0 {
				code = http.StatusOK
			}
			w.WriteHeader(code)
		case "/api/v1/events":
			st.attempts.Add(1)
			if st.fail.Load() {
				http.Error(w, "down", http.StatusBadGateway)
				return
			}
			switch r.Method {
			case http.MethodPost:
				st.posts.Add(1)
				w.WriteHeader(http.StatusCreated)
			case http.MethodGet:
				st.queries.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"events":      []Event{{ID: id}},
					"next_cursor": nil,
				})
			default:
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestPoolReplicatesPublishAndMergesQueriesFromAllRelays(t *testing.T) {
	var stA, stB testRelayState
	a := newTestRelay("a", &stA)
	defer a.Close()
	b := newTestRelay("b", &stB)
	defer b.Close()

	pool := NewPool([]string{a.URL, b.URL})
	ctx := context.Background()
	if err := pool.Publish(ctx, Event{ID: "e1", ExpiresAt: time.Now().Add(time.Minute).Unix()}); err != nil {
		t.Fatal(err)
	}
	if stA.posts.Load() != 1 || stB.posts.Load() != 1 {
		t.Fatalf("publish hits = a:%d b:%d, want 1 and 1", stA.posts.Load(), stB.posts.Load())
	}
	events, err := pool.Query(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, ev := range events {
		ids[ev.ID] = true
		if ev.SourceRelay == "" {
			t.Errorf("event %q missing SourceRelay", ev.ID)
		}
	}
	if !ids["a"] || !ids["b"] || len(events) != 2 {
		t.Fatalf("merged events = %+v, want a and b", events)
	}
	if stA.queries.Load() != 1 || stB.queries.Load() != 1 {
		t.Fatalf("query hits = a:%d b:%d, want 1 and 1", stA.queries.Load(), stB.queries.Load())
	}
}

func TestPoolQueryDedupesEventsByID(t *testing.T) {
	shared := Event{ID: "shared", CreatedAt: 10}
	handler := func(events []Event) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/health" {
				w.WriteHeader(http.StatusOK)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"events": events, "next_cursor": nil})
		})
	}
	a := httptest.NewServer(handler([]Event{shared, {ID: "only-a", CreatedAt: 20}}))
	defer a.Close()
	b := httptest.NewServer(handler([]Event{shared, {ID: "only-b", CreatedAt: 30}}))
	defer b.Close()

	events, err := NewPool([]string{a.URL, b.URL}).Query(context.Background(), Filter{})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, ev := range events {
		ids = append(ids, ev.ID)
	}
	if !reflect.DeepEqual(ids, []string{"shared", "only-a", "only-b"}) {
		t.Fatalf("merged ids = %v", ids)
	}
}

func TestPoolOutboxRetriesFailedRelaysAndNewRelays(t *testing.T) {
	var stA, stB, stC testRelayState
	a := newTestRelay("a", &stA)
	defer a.Close()
	b := newTestRelay("b", &stB)
	defer b.Close()
	c := newTestRelay("c", &stC)
	defer c.Close()
	stB.fail.Store(true)

	pool := newPool([]string{a.URL, b.URL}, time.Second)
	ctx := context.Background()
	ev := Event{ID: "queued", ExpiresAt: time.Now().Add(time.Minute).Unix()}
	if err := pool.Publish(ctx, ev); err != nil {
		t.Fatalf("publish with one healthy relay failed: %v", err)
	}
	if stB.posts.Load() != 0 {
		t.Fatalf("failed relay posts = %d, want 0", stB.posts.Load())
	}
	// Recover B and flush: the queued event reaches it.
	stB.fail.Store(false)
	if err := pool.FlushOutbox(ctx); err != nil {
		t.Fatal(err)
	}
	if stB.posts.Load() != 1 {
		t.Fatalf("recovered relay posts = %d, want 1", stB.posts.Load())
	}
	// A newly added relay receives retained events on the next flush.
	pool.SetRelays([]string{a.URL, b.URL, c.URL})
	if err := pool.FlushOutbox(ctx); err != nil {
		t.Fatal(err)
	}
	if stC.posts.Load() != 1 {
		t.Fatalf("new relay posts = %d, want 1", stC.posts.Load())
	}
}

func TestPoolAllRelayPublishFailureQueuesAndFlushRecovers(t *testing.T) {
	var st testRelayState
	st.fail.Store(true)
	srv := newTestRelay("x", &st)
	defer srv.Close()

	pool := newPool([]string{srv.URL}, time.Second)
	ev := Event{ID: "e1", ExpiresAt: time.Now().Add(time.Minute).Unix()}
	if err := pool.Publish(context.Background(), ev); err == nil {
		t.Fatal("Publish = nil, want error when every relay fails")
	}
	if pool.OutboxLen() == 0 {
		t.Fatal("failed publish was not queued in outbox")
	}
	st.fail.Store(false)
	if err := pool.FlushOutbox(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st.posts.Load() != 1 {
		t.Fatalf("posts = %d, want 1 after recovery", st.posts.Load())
	}
}

func TestPoolScorePrefersFastRelay(t *testing.T) {
	var stA, stB testRelayState
	a := newTestRelay("a", &stA)
	defer a.Close()
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/health" {
			w.WriteHeader(http.StatusOK)
			return
		}
		time.Sleep(35 * time.Millisecond)
		stB.queries.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"events": []Event{{ID: "b"}}, "next_cursor": nil})
	}))
	defer slow.Close()

	pool := NewPool([]string{slow.URL, a.URL})
	if _, err := pool.Query(context.Background(), Filter{}); err != nil {
		t.Fatal(err)
	}
	if pool.ActiveRelay() != a.URL {
		t.Fatalf("active = %q, want fast relay %q", pool.ActiveRelay(), a.URL)
	}
	health := pool.Health()
	if len(health) != 2 {
		t.Fatalf("health = %+v", health)
	}
}

func TestPoolQueryKeepsHealthyRelayAndOpensBreaker(t *testing.T) {
	var good, bad testRelayState
	goodSrv := newTestRelay("good", &good)
	defer goodSrv.Close()
	badSrv := newTestRelay("bad", &bad)
	defer badSrv.Close()
	bad.fail.Store(true)

	var nowMu sync.Mutex
	now := time.Unix(1000, 0)
	pool := newPool([]string{goodSrv.URL, badSrv.URL}, time.Second)
	pool.now = func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	pool.jitterFn = func(d time.Duration) time.Duration { return d }
	advance := func(d time.Duration) {
		nowMu.Lock()
		now = now.Add(d)
		nowMu.Unlock()
	}

	ctx := context.Background()
	for i := 0; i < 3; i++ {
		events, err := pool.Query(ctx, Filter{})
		if err != nil {
			t.Fatalf("query %d = %v, healthy relay should still answer", i+1, err)
		}
		if len(events) != 1 || events[0].ID != "good" {
			t.Fatalf("query %d events = %+v, want good", i+1, events)
		}
	}
	if bad.attempts.Load() != 3 {
		t.Fatalf("bad relay attempts = %d, want 3 before breaker opens", bad.attempts.Load())
	}
	if _, err := pool.Query(ctx, Filter{}); err != nil {
		t.Fatal(err)
	}
	if bad.attempts.Load() != 3 {
		t.Fatalf("open breaker relay was still queried: %d", bad.attempts.Load())
	}

	advance(10 * time.Second)
	bad.fail.Store(false)
	events, err := pool.Query(ctx, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if bad.healthHits.Load() != 1 {
		t.Fatalf("half-open health probes = %d, want 1", bad.healthHits.Load())
	}
	ids := map[string]bool{}
	for _, ev := range events {
		ids[ev.ID] = true
	}
	if !ids["good"] || !ids["bad"] {
		t.Fatalf("events after recovery = %+v", events)
	}
}

func TestPoolPublishAllOpenReturnsErrorAndRecoversAfterProbe(t *testing.T) {
	var st testRelayState
	st.fail.Store(true)
	srv := newTestRelay("x", &st)
	defer srv.Close()

	var nowMu sync.Mutex
	now := time.Unix(2000, 0)
	pool := newPool([]string{srv.URL}, time.Second)
	pool.now = func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	pool.jitterFn = func(d time.Duration) time.Duration { return d }
	for i := 0; i < 3; i++ {
		if err := pool.Publish(context.Background(), Event{ID: "e"}); err == nil {
			t.Fatalf("attempt %d = nil error", i+1)
		}
	}
	// Breaker open: publish fails without touching the relay.
	before := st.attempts.Load()
	if err := pool.Publish(context.Background(), Event{ID: "e"}); err == nil {
		t.Fatal("publish with open breaker = nil error")
	}
	if st.attempts.Load() != before {
		t.Fatalf("open breaker still hit relay: %d -> %d", before, st.attempts.Load())
	}
	// Probe fails too: breaker stays open.
	nowMu.Lock()
	now = now.Add(10 * time.Second)
	nowMu.Unlock()
	st.fail.Store(false)
	st.healthCode.Store(http.StatusServiceUnavailable)
	if err := pool.Publish(context.Background(), Event{ID: "e"}); err == nil {
		t.Fatal("publish after failed probe = nil error")
	}
	if st.healthHits.Load() != 1 || st.posts.Load() != 0 {
		t.Fatalf("health hits/posts = %d/%d, want 1/0", st.healthHits.Load(), st.posts.Load())
	}
	// Probe succeeds and the queued events drain.
	nowMu.Lock()
	now = now.Add(2 * time.Minute)
	nowMu.Unlock()
	st.healthCode.Store(0)
	if err := pool.FlushOutbox(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st.posts.Load() == 0 {
		t.Fatal("outbox did not drain after recovery")
	}
}

func TestPoolFallsBackToBootstrapRelays(t *testing.T) {
	var primary, fallback testRelayState
	primarySrv := newTestRelay("primary", &primary)
	defer primarySrv.Close()
	fallbackSrv := newTestRelay("fallback", &fallback)
	defer fallbackSrv.Close()
	primary.fail.Store(true)

	pool := NewPool([]string{primarySrv.URL})
	pool.SetFallbackRelays([]string{fallbackSrv.URL})
	if err := pool.Publish(context.Background(), Event{ID: "e", ExpiresAt: time.Now().Add(time.Minute).Unix()}); err != nil {
		t.Fatal(err)
	}
	if fallback.posts.Load() != 1 {
		t.Fatalf("fallback posts = %d, want 1", fallback.posts.Load())
	}
	events, err := pool.Query(context.Background(), Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].ID != "fallback" {
		t.Fatalf("events = %+v, want fallback", events)
	}
	if pool.ActiveRelay() != fallbackSrv.URL {
		t.Fatalf("active = %q, want fallback %q", pool.ActiveRelay(), fallbackSrv.URL)
	}
	if pool.Relays()[0] != primarySrv.URL {
		t.Errorf("fallback replaced configured relays: %v", pool.Relays())
	}
}

func TestPoolQueryFailsWhenEveryRelayFails(t *testing.T) {
	var good testRelayState
	goodSrv := newTestRelay("a", &good)
	defer goodSrv.Close()
	events, err := NewPool([]string{goodSrv.URL}).Query(context.Background(), Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %+v, want 1", events)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer bad.Close()
	if _, err := NewPool([]string{bad.URL}).Query(context.Background(), Filter{}); err == nil {
		t.Fatal("Query = nil error, want failure when every relay fails")
	}
}

func TestPoolNormalizesAndDeduplicatesRelays(t *testing.T) {
	pool := NewPool([]string{" https://a.example/ ", "https://a.example", "", "https://b.example"})
	got := pool.Relays()
	want := []string{"https://a.example", "https://b.example"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Relays = %v, want %v", got, want)
	}
	empty := NewPool(nil)
	if empty.Enabled() {
		t.Error("empty pool Enabled = true")
	}
	if _, err := empty.Query(context.Background(), Filter{}); err == nil {
		t.Error("empty pool Query = nil error, want error")
	}
}

func TestPoolPublishRejectsOversizedEventWithoutHittingRelay(t *testing.T) {
	var st testRelayState
	srv := newTestRelay("r0", &st)
	defer srv.Close()

	pool := NewPool([]string{srv.URL})
	big := strings.Repeat("x", MaxEventBytes)
	err := pool.Publish(context.Background(), Event{
		ID:   "big",
		Data: map[string]any{"ciphertext": big},
	})
	if err == nil {
		t.Fatal("expected oversized event publish to fail")
	}
	if st.posts.Load() != 0 || st.attempts.Load() != 0 {
		t.Fatalf("oversized publish hit relay: posts=%d attempts=%d", st.posts.Load(), st.attempts.Load())
	}
}

func TestPoolETagCacheIsBounded(t *testing.T) {
	pool := NewPool([]string{"https://relay.test"})
	for i := 0; i < maxETagEntries+25; i++ {
		pool.setETag("https://relay.test/api/v1/events?i="+string(rune('0'+i%10))+string(rune('a'+i%26))+string(rune('A'+i/26)), `"etag"`)
	}
	pool.etagMu.Lock()
	got := len(pool.etags)
	pool.etagMu.Unlock()
	if got > maxETagEntries {
		t.Fatalf("etags cache size = %d, exceeds max %d", got, maxETagEntries)
	}
}

func TestPoolHealthReportsRelayState(t *testing.T) {
	var st testRelayState
	srv := newTestRelay("x", &st)
	defer srv.Close()
	pool := NewPool([]string{srv.URL})
	if _, err := pool.Query(context.Background(), Filter{}); err != nil {
		t.Fatal(err)
	}
	health := pool.Health()
	if len(health) != 1 || health[0].Relay != srv.URL {
		t.Fatalf("health = %+v", health)
	}
	// Ensure stable output ordering helper does not panic on empty pools.
	if got := sort.StringSlice(pool.AllRelays()); len(got) != 1 {
		t.Fatalf("AllRelays = %v", got)
	}
}
