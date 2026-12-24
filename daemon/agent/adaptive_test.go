package agent

import (
	"testing"
	"time"
)

func TestAdaptivePollBackoffAndRecovery(t *testing.T) {
	var p adaptivePolicy
	if got := p.nextPoll(true, nil); got != pollActiveInterval {
		t.Fatalf("active poll = %v, want %v", got, pollActiveInterval)
	}
	wantIdle := []time.Duration{
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		10 * time.Second,
		10 * time.Second,
	}
	for i, want := range wantIdle {
		if got := p.nextPoll(false, nil); got != want {
			t.Fatalf("idle poll %d = %v, want %v", i, got, want)
		}
	}
	if got := p.nextPoll(true, nil); got != pollActiveInterval {
		t.Fatalf("activity did not reset idle poll: got %v", got)
	}
	wantErr := []time.Duration{
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		16 * time.Second,
		30 * time.Second,
		30 * time.Second,
	}
	for i, want := range wantErr {
		if got := p.nextPoll(false, errTest); got != want {
			t.Fatalf("error poll %d = %v, want %v", i, got, want)
		}
	}
	if got := p.nextPoll(false, nil); got != 2*time.Second {
		t.Fatalf("poll after error recovery = %v, want 2s", got)
	}
}

func TestAdaptiveStateBackoffAndRecovery(t *testing.T) {
	var p adaptivePolicy
	if got := p.nextState(true, nil); got != stateActiveInterval {
		t.Fatalf("changed state = %v, want %v", got, stateActiveInterval)
	}
	wantStable := []time.Duration{
		time.Minute,
		2 * time.Minute,
		4 * time.Minute,
		5 * time.Minute,
		5 * time.Minute,
	}
	for i, want := range wantStable {
		if got := p.nextState(false, nil); got != want {
			t.Fatalf("stable state %d = %v, want %v", i, got, want)
		}
	}
	if got := p.nextState(true, nil); got != stateActiveInterval {
		t.Fatalf("state change did not reset idle heartbeat: got %v", got)
	}
	wantErr := []time.Duration{
		time.Minute,
		2 * time.Minute,
		4 * time.Minute,
		8 * time.Minute,
		16 * time.Minute,
		32 * time.Minute,
		time.Hour,
		time.Hour,
	}
	for i, want := range wantErr {
		if got := p.nextState(false, errTest); got != want {
			t.Fatalf("state error %d = %v, want %v", i, got, want)
		}
	}
}

func TestStateFingerprintIgnoresVolatileData(t *testing.T) {
	base := &State{
		Host: HostInfo{CPUPercent: 10, MemAvailableKB: 100},
		Containers: []ContainerInfo{{
			ID: "c1", Name: "web", State: "running",
			Stats: &ContainerStats{CPUPerc: 1},
		}},
		Tunnels: []TunnelInfo{{
			StackID: "s1", Status: "active",
			Lines: []string{"line 1"},
		}},
	}
	first := stateChangeFingerprint(base)

	volatile := *base
	volatile.Host.CPUPercent = 99
	volatile.Host.MemAvailableKB = 5
	volatile.UpdatedAt = 12345
	volatile.Containers = append([]ContainerInfo(nil), base.Containers...)
	volatile.Containers[0].Status = "Up 99 minutes"
	volatile.Containers[0].Stats = &ContainerStats{CPUPerc: 88}
	volatile.Tunnels = append([]TunnelInfo(nil), base.Tunnels...)
	volatile.Tunnels[0].Lines = []string{"line 2", "line 3"}
	if got := stateChangeFingerprint(&volatile); got != first {
		t.Fatal("volatile vitals changed the structural fingerprint")
	}

	changed := *base
	changed.Containers = []ContainerInfo{{ID: "c1", Name: "web", State: "exited"}}
	if got := stateChangeFingerprint(&changed); got == first {
		t.Fatal("container state change did not alter the fingerprint")
	}
}

var errTest = testError("relay down")

type testError string

func (e testError) Error() string { return string(e) }
