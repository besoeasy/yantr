package agent

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/besoeasy/yantr/daemon/rabta"
)

func TestRelaySetCommandUpdatesStateAndPersists(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	rev := time.Now().Unix() * 1_000_000

	e.sendCommand(100, "cmd-relay", "relay.set", map[string]any{
		"rev":    rev,
		"relays": []string{e.rt.URL + "/"},
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	results := e.results()
	if len(results) != 1 {
		t.Fatalf("results = %+v, want 1", results)
	}
	res := results[0]
	if !res.OK {
		t.Fatalf("relay.set failed: %s", res.Error)
	}
	if res.Result == nil {
		t.Fatal("relay.set result is nil")
	}

	snap := e.agent.Snapshot(ctx)
	if snap.RelayRev != rev {
		t.Errorf("snapshot relay_rev = %d, want %d", snap.RelayRev, rev)
	}
	if !reflect.DeepEqual(snap.Relays, []string{e.rt.URL}) {
		t.Errorf("snapshot relays = %v, want [%s]", snap.Relays, e.rt.URL)
	}
	if snap.ActiveRelay != e.rt.URL {
		t.Errorf("snapshot active_relay = %q, want %q", snap.ActiveRelay, e.rt.URL)
	}

	cfg, err := rabta.LoadConfig(filepath.Join(e.dir, "relays.json"))
	if err != nil {
		t.Fatalf("load persisted relays.json: %v", err)
	}
	if cfg.RelayRev != rev || !reflect.DeepEqual(cfg.Relays, []string{e.rt.URL}) || cfg.ActiveRelay != e.rt.URL {
		t.Errorf("persisted config = %+v", cfg)
	}

	// A lower revision is rejected and must not overwrite the accepted list.
	e.sendCommand(101, "cmd-relay-stale", "relay.set", map[string]any{
		"rev":    rev - 1,
		"relays": []string{"https://old.example"},
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	byID := map[string]CommandResult{}
	for _, r := range e.results() {
		byID[r.ID] = r
	}
	if byID["cmd-relay-stale"].OK {
		t.Fatal("stale relay.set succeeded, want error")
	}
	if got := e.agent.Snapshot(ctx).Relays; !reflect.DeepEqual(got, []string{e.rt.URL}) {
		t.Errorf("stale relay.set changed relays: %v", got)
	}
}

func TestRelaySetSameRevisionUpdatesListAndRejectsInvalid(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	rev := time.Now().Unix() * 1_000_000

	e.sendCommand(200, "cmd-relay-one", "relay.set", map[string]any{
		"rev":    rev,
		"relays": []string{e.rt.URL},
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	results := e.results()
	if len(results) != 1 || !results[0].OK {
		t.Fatalf("initial relay.set results = %+v", results)
	}

	// Same revision with a changed list is accepted: the panel may edit the
	// list without bumping more than once per committed change.
	e.sendCommand(201, "cmd-relay-invalid", "relay.set", map[string]any{
		"rev":    rev + 1,
		"relays": []string{"not-a-url"},
	})
	e.sendCommand(202, "cmd-relay-two", "relay.set", map[string]any{
		"rev":    rev + 1,
		"relays": []string{e.rt.URL + "/", "https://second.example/"},
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	byID := map[string]CommandResult{}
	for _, r := range e.results() {
		if r.ID == "cmd-relay-one" {
			continue
		}
		byID[r.ID] = r
	}
	if byID["cmd-relay-invalid"].OK {
		t.Fatal("invalid relay list was accepted")
	}
	if !byID["cmd-relay-two"].OK {
		t.Fatalf("valid relay.set failed: %+v", byID["cmd-relay-two"])
	}
	snap := e.agent.Snapshot(ctx)
	if snap.RelayRev != rev+1 || !reflect.DeepEqual(snap.Relays, []string{e.rt.URL, "https://second.example"}) {
		t.Fatalf("snapshot relay fields = rev:%d relays:%v", snap.RelayRev, snap.Relays)
	}
}

func TestRelayConfigBeaconUpdatesStatePersistsAndReplicates(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	secondRelay := newFakeRelay()
	secondSrv := httptest.NewServer(secondRelay.handler())
	defer secondSrv.Close()

	rev := time.Now().Unix() * 1_000_000
	now := time.Now().Unix()
	beacon, err := rabta.Sign(e.admin.PrivateKey, rabta.Event{
		Collection: ConfigCollection,
		CreatedAt:  now,
		ExpiresAt:  now + 300,
		Labels:     []string{protocolVersion, "admin:" + e.admin.PubHex},
		Data: map[string]any{
			"kind":      "relay_config",
			"relay_rev": rev,
			"relays":    []string{e.rt.URL, secondSrv.URL},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.relay.add(beacon)

	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	snap := e.agent.Snapshot(ctx)
	if snap.RelayRev != rev || !reflect.DeepEqual(snap.Relays, []string{e.rt.URL, secondSrv.URL}) {
		t.Fatalf("relay config not applied: rev=%d relays=%v", snap.RelayRev, snap.Relays)
	}
	cfg, err := rabta.LoadConfig(filepath.Join(e.dir, "relays.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RelayRev != rev || !reflect.DeepEqual(cfg.Relays, []string{e.rt.URL, secondSrv.URL}) {
		t.Fatalf("persisted relay config = %+v", cfg)
	}

	// Newly added relay receives replicated state events.
	if err := e.agent.PublishState(ctx); err != nil {
		t.Fatal(err)
	}
	secondRelay.mu.Lock()
	found := false
	for _, ev := range secondRelay.events {
		if ev.Collection == StateTipCollection {
			found = true
			break
		}
	}
	secondRelay.mu.Unlock()
	if !found {
		t.Fatal("newly configured relay did not receive replicated state tip")
	}

	// Stale beacon is ignored.
	stale, err := rabta.Sign(e.admin.PrivateKey, rabta.Event{
		Collection: ConfigCollection,
		CreatedAt:  now + 1,
		ExpiresAt:  now + 301,
		Labels:     []string{protocolVersion, "admin:" + e.admin.PubHex},
		Data: map[string]any{
			"kind":      "relay_config",
			"relay_rev": rev - 1,
			"relays":    []string{"https://old.example"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.relay.add(stale)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.agent.Snapshot(ctx).Relays; !reflect.DeepEqual(got, []string{e.rt.URL, secondSrv.URL}) {
		t.Fatalf("stale beacon changed relays: %v", got)
	}
}
