package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNetworkSetCommandUpdatesStateAndPersists(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	e.sendCommand(300, "cmd-network", "network.set", map[string]any{
		"hostname":    "Node.Example.COM",
		"lan_ip":      "192.168.1.50",
		"internet_ip": "mynode.duckdns.org",
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	results := e.results()
	if len(results) != 1 || !results[0].OK {
		t.Fatalf("network.set results = %+v", results)
	}

	host := e.agent.Snapshot(ctx).Host
	if host.Hostname != "node.example.com" || host.HostnameOverride != "node.example.com" {
		t.Errorf("hostname = %q override = %q", host.Hostname, host.HostnameOverride)
	}
	if host.LANIP != "192.168.1.50" {
		t.Errorf("lan_ip = %q", host.LANIP)
	}
	if host.InternetIP != "mynode.duckdns.org" {
		t.Errorf("internet_ip = %q", host.InternetIP)
	}
	if host.DetectedHostname == "" {
		t.Error("detected_hostname should always be reported")
	}

	raw, err := os.ReadFile(filepath.Join(e.dir, "network.json"))
	if err != nil {
		t.Fatalf("read network.json: %v", err)
	}
	var stored NetworkSettings
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Hostname != "node.example.com" || stored.LANIP != "192.168.1.50" || stored.InternetIP != "mynode.duckdns.org" {
		t.Errorf("persisted settings = %+v", stored)
	}

	// Clearing the override restores the configured node name.
	e.sendCommand(301, "cmd-network-clear", "network.set", map[string]any{})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	byID := map[string]CommandResult{}
	for _, r := range e.results() {
		byID[r.ID] = r
	}
	if !byID["cmd-network-clear"].OK {
		t.Fatalf("clear network.set failed: %+v", byID["cmd-network-clear"])
	}
	host = e.agent.Snapshot(ctx).Host
	if host.Hostname != "test-node" || host.HostnameOverride != "" || host.LANIP != "" || host.InternetIP != "" {
		t.Errorf("cleared host = %+v", host)
	}
}

func TestNetworkSetValidatesInputs(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	bad := []map[string]any{
		{"hostname": "http://node.example.com"},
		{"hostname": "bad host"},
		{"hostname": "-bad.example"},
		{"lan_ip": "not-an-ip"},
		{"internet_ip": "https://node.example.com"},
		{"internet_ip": "host:8080"},
	}
	for i, args := range bad {
		e.sendCommand(int64(400+i), "cmd-network-bad", "network.set", args)
	}
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	for _, r := range e.results() {
		if r.OK {
			t.Errorf("invalid args accepted: %+v", r)
		}
	}
	if host := e.agent.Snapshot(ctx).Host; host.HostnameOverride != "" || host.LANIP != "" || host.InternetIP != "" {
		t.Errorf("invalid input changed state: %+v", host)
	}

	// IPv6 addresses are accepted and normalized; DDNS names work too.
	e.sendCommand(500, "cmd-network-v6", "network.set", map[string]any{
		"lan_ip":      "fd00::1:5",
		"internet_ip": "203.0.113.10",
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	byID := map[string]CommandResult{}
	for _, r := range e.results() {
		byID[r.ID] = r
	}
	if !byID["cmd-network-v6"].OK {
		t.Fatalf("valid IPv6 failed: %+v", byID["cmd-network-v6"])
	}
	host := e.agent.Snapshot(ctx).Host
	if host.LANIP != "fd00::1:5" || host.InternetIP != "203.0.113.10" {
		t.Errorf("normalized host = %+v", host)
	}
}

func TestNodePageLinksUseHostnameOverride(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.sendCommand(600, "cmd-network-page", "network.set", map[string]any{
		"hostname": "node.example.com",
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.agent.Stacks.Deploy(ctx, "demo", demoCompose, nil, DeployOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	links := Links(e.agent.Snapshot(ctx), "192.168.1.9")
	found := false
	for _, l := range links {
		if l.URL == "http://node.example.com:8080" {
			found = true
		}
	}
	if !found {
		t.Errorf("links = %+v, want hostname override URL", links)
	}
}
