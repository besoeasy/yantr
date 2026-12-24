package rabta

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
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

func TestDeterministicRelayOrder(t *testing.T) {
	relays := []string{"https://a.example", "https://b.example", "https://c.example"}
	got := deterministicRelayOrder("node-key", relays)
	if len(got) != 3 {
		t.Fatalf("order = %v", got)
	}
	permuted := deterministicRelayOrder("node-key", []string{relays[2], relays[0], relays[1]})
	if !reflect.DeepEqual(got, permuted) {
		t.Fatalf("order depends on input order: %v vs %v", got, permuted)
	}
	seen := map[string]bool{}
	for _, relay := range got {
		seen[relay] = true
	}
	for _, relay := range relays {
		if !seen[relay] {
			t.Errorf("order missing %q: %v", relay, got)
		}
	}
}

func TestPoolSelectsStickyActiveRelay(t *testing.T) {
	relays := []string{"https://a.example", "https://b.example", "https://c.example"}
	pool := NewPool(relays)
	pool.SetNodeKey("node-key")
	order := deterministicRelayOrder("node-key", relays)
	if pool.ActiveRelay() != order[0] {
		t.Fatalf("active = %q, want deterministic first %q", pool.ActiveRelay(), order[0])
	}
	if pool.SetActiveRelay("https://unknown.example") {
		t.Fatal("SetActiveRelay accepted an unconfigured relay")
	}
	if !pool.SetActiveRelay(order[1]) || pool.ActiveRelay() != order[1] {
		t.Fatalf("SetActiveRelay did not restore %q", order[1])
	}
	pool.SetRelays(relays)
	if pool.ActiveRelay() != order[1] {
		t.Errorf("active relay not sticky across unchanged config: %q", pool.ActiveRelay())
	}
	pool.SetRelays([]string{order[0], order[2]})
	if pool.ActiveRelay() != order[0] {
		t.Errorf("active relay after removal = %q, want %q", pool.ActiveRelay(), order[0])
	}
}

func TestPoolUsesOnlyActiveRelay(t *testing.T) {
	var stA, stB testRelayState
	a := newTestRelay("a", &stA)
	defer a.Close()
	b := newTestRelay("b", &stB)
	defer b.Close()

	pool := newPool([]string{a.URL, b.URL}, time.Second)
	pool.SetNodeKey("node-key")
	order := deterministicRelayOrder("node-key", []string{a.URL, b.URL})
	wantID := "a"
	if order[0] == b.URL {
		wantID = "b"
	}

	events, err := pool.Query(context.Background(), Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].ID != wantID {
		t.Fatalf("events = %+v, want only active relay %q", events, wantID)
	}
	if err := pool.Publish(context.Background(), Event{ID: "e1"}); err != nil {
		t.Fatal(err)
	}
	active := &stA
	inactive := &stB
	if wantID == "b" {
		active, inactive = &stB, &stA
	}
	if active.queries.Load() != 1 || inactive.queries.Load() != 0 {
		t.Errorf("query hits = active:%d inactive:%d, want 1 and 0", active.queries.Load(), inactive.queries.Load())
	}
	if active.posts.Load() != 1 || inactive.posts.Load() != 0 {
		t.Errorf("publish hits = active:%d inactive:%d, want 1 and 0", active.posts.Load(), inactive.posts.Load())
	}
}

func TestPoolPublishFailsWhenAllRelaysFail(t *testing.T) {
	var st testRelayState
	st.fail.Store(true)
	srv := newTestRelay("x", &st)
	defer srv.Close()

	pool := NewPool([]string{srv.URL})
	if err := pool.Publish(context.Background(), Event{ID: "e1"}); err == nil {
		t.Fatal("Publish = nil, want error")
	}
}

func TestPoolFailsOverAfterBreakerOpensAndProbesRecovery(t *testing.T) {
	var st0, st1 testRelayState
	s0 := newTestRelay("relay0", &st0)
	defer s0.Close()
	s1 := newTestRelay("relay1", &st1)
	defer s1.Close()

	var nowMu sync.Mutex
	now := time.Unix(1000, 0)
	pool := newPool([]string{s0.URL, s1.URL}, time.Second)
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
	pool.SetNodeKey("node-key")
	order := deterministicRelayOrder("node-key", []string{s0.URL, s1.URL})
	primaryURL, secondaryURL := order[0], order[1]
	primary, secondary := &st0, &st1
	if primaryURL == s1.URL {
		primary, secondary = &st1, &st0
	}
	primary.fail.Store(true)

	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := pool.Publish(ctx, Event{ID: "e"}); err == nil {
			t.Fatalf("attempt %d = nil error, want error before breaker opens", i+1)
		}
	}
	if pool.ActiveRelay() != primaryURL {
		t.Fatalf("active switched too early: %q", pool.ActiveRelay())
	}
	if err := pool.Publish(ctx, Event{ID: "e"}); err != nil {
		t.Fatalf("third publish = %v, want failover to healthy relay", err)
	}
	if pool.ActiveRelay() != secondaryURL {
		t.Fatalf("active = %q, want secondary %q", pool.ActiveRelay(), secondaryURL)
	}
	if primary.attempts.Load() != 3 || secondary.posts.Load() != 1 {
		t.Fatalf("requests = primary:%d secondary posts:%d, want 3 and 1", primary.attempts.Load(), secondary.posts.Load())
	}

	// A recovered relay is not preferred automatically: the active relay stays
	// sticky until it fails and the old relay is probed half-open.
	advance(10 * time.Second)
	primary.fail.Store(false)
	if err := pool.Publish(ctx, Event{ID: "e"}); err != nil {
		t.Fatal(err)
	}
	if pool.ActiveRelay() != secondaryURL || primary.attempts.Load() != 3 {
		t.Fatalf("recovered relay was used automatically: active=%q primaryAttempts=%d", pool.ActiveRelay(), primary.attempts.Load())
	}

	secondary.fail.Store(true)
	for i := 0; i < 2; i++ {
		if err := pool.Publish(ctx, Event{ID: "e"}); err == nil {
			t.Fatalf("secondary attempt %d = nil error, want error before breaker opens", i+1)
		}
	}
	if err := pool.Publish(ctx, Event{ID: "e"}); err != nil {
		t.Fatalf("publish after secondary breaker opened = %v, want half-open probe and recovery", err)
	}
	if pool.ActiveRelay() != primaryURL {
		t.Fatalf("active = %q, want probed primary %q", pool.ActiveRelay(), primaryURL)
	}
	if primary.healthHits.Load() != 1 {
		t.Errorf("primary health probes = %d, want 1", primary.healthHits.Load())
	}
}

func TestPoolFallsBackToBootstrapRelays(t *testing.T) {
	var primary, fallback testRelayState
	primarySrv := newTestRelay("primary", &primary)
	defer primarySrv.Close()
	fallbackSrv := newTestRelay("fallback", &fallback)
	defer fallbackSrv.Close()
	primary.fail.Store(true)

	pool := newPool([]string{primarySrv.URL}, time.Second)
	pool.jitterFn = func(d time.Duration) time.Duration { return d }
	pool.SetNodeKey("node-key")
	pool.SetFallbackRelays([]string{fallbackSrv.URL})

	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := pool.Publish(ctx, Event{ID: "e"}); err == nil {
			t.Fatalf("attempt %d = nil error, want failure before breaker opens", i+1)
		}
	}
	if err := pool.Publish(ctx, Event{ID: "e"}); err != nil {
		t.Fatalf("publish = %v, want fallback relay", err)
	}
	if pool.ActiveRelay() != fallbackSrv.URL {
		t.Fatalf("active = %q, want bootstrap fallback %q", pool.ActiveRelay(), fallbackSrv.URL)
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
	const etag = `"etag-1"`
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

func TestPoolQueryFailsOverAfterBreakerOpens(t *testing.T) {
	var st0, st1 testRelayState
	s0 := newTestRelay("relay0", &st0)
	defer s0.Close()
	s1 := newTestRelay("relay1", &st1)
	defer s1.Close()

	var nowMu sync.Mutex
	now := time.Unix(2000, 0)
	pool := newPool([]string{s0.URL, s1.URL}, time.Second)
	pool.now = func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	pool.jitterFn = func(d time.Duration) time.Duration { return d }
	pool.SetNodeKey("node-key")
	order := deterministicRelayOrder("node-key", []string{s0.URL, s1.URL})
	primary, secondary := &st0, &st1
	primaryID, secondaryID := "relay0", "relay1"
	if order[0] == s1.URL {
		primary, secondary = &st1, &st0
		primaryID, secondaryID = "relay1", "relay0"
	}
	primary.fail.Store(true)

	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := pool.Query(ctx, Filter{}); err == nil {
			t.Fatalf("query %d = nil error, want failure before breaker opens", i+1)
		}
	}
	events, err := pool.Query(ctx, Filter{})
	if err != nil {
		t.Fatalf("third query = %v, want failover to healthy relay", err)
	}
	if len(events) != 1 || events[0].ID != secondaryID {
		t.Fatalf("events = %+v, want event from healthy relay %q", events, secondaryID)
	}
	if pool.ActiveRelay() != order[1] {
		t.Fatalf("active = %q, want %q", pool.ActiveRelay(), order[1])
	}
	if events[0].ID == primaryID {
		t.Fatalf("query used failed primary %q", primaryID)
	}
	if secondary.queries.Load() != 1 {
		t.Errorf("secondary queries = %d, want 1; events=%+v", secondary.queries.Load(), events)
	}
}

func TestPoolFailedHealthProbeKeepsBreakerOpenAndRejectsPublish(t *testing.T) {
	var st0, st1 testRelayState
	s0 := newTestRelay("relay0", &st0)
	defer s0.Close()
	s1 := newTestRelay("relay1", &st1)
	defer s1.Close()

	var nowMu sync.Mutex
	now := time.Unix(3000, 0)
	pool := newPool([]string{s0.URL, s1.URL}, time.Second)
	pool.now = func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	pool.jitterFn = func(d time.Duration) time.Duration { return d }
	pool.SetNodeKey("node-key")
	order := deterministicRelayOrder("node-key", []string{s0.URL, s1.URL})
	primary, secondary := &st0, &st1
	if order[0] == s1.URL {
		primary, secondary = &st1, &st0
	}
	primary.fail.Store(true)

	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := pool.Publish(ctx, Event{ID: "e"}); err == nil {
			t.Fatalf("attempt %d = nil error, want failure before breaker opens", i+1)
		}
	}
	if err := pool.Publish(ctx, Event{ID: "e"}); err != nil {
		t.Fatalf("publish opening breaker = %v", err)
	}
	if pool.ActiveRelay() != order[1] {
		t.Fatalf("active = %q, want secondary %q", pool.ActiveRelay(), order[1])
	}

	// Advance past primary's open window, mark it recovered at the HTTP layer
	// but failing its health probe, then break the secondary.
	nowMu.Lock()
	now = now.Add(24 * time.Hour)
	nowMu.Unlock()
	primary.fail.Store(false)
	primary.healthCode.Store(http.StatusServiceUnavailable)
	secondary.fail.Store(true)

	for i := 0; i < 3; i++ {
		if err := pool.Publish(ctx, Event{ID: "e2"}); err == nil {
			t.Fatalf("attempt %d = nil error, want failed probe/failover rejection", i+1)
		}
	}
	if primary.healthHits.Load() != 1 {
		t.Errorf("primary health probes = %d, want 1", primary.healthHits.Load())
	}
	if primary.posts.Load() != 0 || primary.attempts.Load() != 3 {
		t.Errorf("primary event posts/requests = %d/%d, want 0/3", primary.posts.Load(), primary.attempts.Load())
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
