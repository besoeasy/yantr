package rabta

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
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
