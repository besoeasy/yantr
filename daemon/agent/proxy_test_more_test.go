package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestProxySetExpireAndRemove(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	if _, err := e.agent.Stacks.Deploy(ctx, "demo", demoCompose, nil, DeployOptions{}, nil); err != nil {
		t.Fatal(err)
	}

	fake := &fakeTunnelStarter{url: "https://demo-tunnel.trycloudflare.com"}
	e.agent.tunnelStarter = fake.starter()
	e.agent.cloudflaredOK = true

	// Validation failures must not touch the stack.
	if _, err := e.agent.setProxy(ctx, proxySetArgs{ID: "demo", Service: "web", Port: 3000, Email: "user@example.com", TTLHours: 7}); err == nil || !strings.Contains(err.Error(), "at most 6") {
		t.Fatalf("ttl>6 err = %v", err)
	}
	if _, err := e.agent.setProxy(ctx, proxySetArgs{ID: "demo", Service: "web", Port: 9999, Email: "user@example.com", TTLHours: 1}); err == nil {
		t.Fatalf("undeclared port should fail")
	}
	if b, _ := e.agent.proxyBinding("demo"); b != nil {
		t.Fatalf("binding created on validation failure: %+v", b)
	}

	info, err := e.agent.setProxy(ctx, proxySetArgs{ID: "demo", Service: "web", Port: 3000, Email: "User@Example.com", TTLHours: 6})
	if err != nil {
		t.Fatal(err)
	}
	if info.Status != tunnelStatusStarting {
		t.Fatalf("initial status = %q", info.Status)
	}
	b := waitForBinding(t, e.agent, "demo", func(b *ProxyBinding) bool { return b.PublicURL == fake.url })
	if b.Email != "user@example.com" {
		t.Errorf("email = %q, want normalized", b.Email)
	}
	if got := b.ExpiresAt - b.EnabledAt; got != 6*3600 {
		t.Errorf("ttl = %ds, want %ds", got, 6*3600)
	}
	wantUpstream := "http://127.0.0.1:" + strconv.Itoa(b.UpstreamPort)
	if fake.upstream != wantUpstream || fake.email != "user@example.com" {
		t.Errorf("starter got upstream=%q email=%q, want %q", fake.upstream, fake.email, wantUpstream)
	}
	composeBytes, err := os.ReadFile(filepath.Join(e.dir, "stacks", "demo", "compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(composeBytes), "127.0.0.1:"+strconv.Itoa(b.UpstreamPort)+":3000") {
		t.Fatalf("compose not loopback-bound:\n%s", composeBytes)
	}

	// Snapshot surfaces the tunnel per stack and at top level.
	snap := e.agent.Snapshot(ctx)
	if !snap.CloudflaredOK || len(snap.Stacks) != 1 || snap.Stacks[0].Proxy == nil {
		t.Fatalf("snapshot = %+v", snap)
	}
	if snap.Stacks[0].Proxy.Status != tunnelStatusActive || snap.Stacks[0].Proxy.PublicURL != fake.url {
		t.Fatalf("snapshot proxy = %+v", snap.Stacks[0].Proxy)
	}
	if len(snap.Tunnels) != 1 || snap.Tunnels[0].StackID != "demo" {
		t.Fatalf("snapshot tunnels = %+v", snap.Tunnels)
	}
	if len(snap.Tunnels[0].Lines) != 0 {
		t.Fatalf("snapshot tunnels duplicated log lines: %+v", snap.Tunnels[0].Lines)
	}

	// Expiry is enforced by the reconciler: process stopped, URL dropped.
	b.ExpiresAt = time.Now().Unix() - 1
	if err := e.agent.saveProxyBinding("demo", b); err != nil {
		t.Fatal(err)
	}
	e.agent.reconcileTunnels(ctx)
	expired := waitForBinding(t, e.agent, "demo", func(b *ProxyBinding) bool { return b.Status == tunnelStatusExpired })
	if expired.PublicURL != "" {
		t.Errorf("expired binding kept URL %q", expired.PublicURL)
	}
	fake.mu.Lock()
	stops := fake.stops
	fake.mu.Unlock()
	if stops < 1 {
		t.Errorf("tunnel process not stopped on expiry")
	}
	if ti := e.agent.tunnelInfoFor("demo", expired); ti.Status != tunnelStatusExpired {
		t.Errorf("effective status = %q, want expired", ti.Status)
	}

	// Re-sharing after expiry restarts cleanly with a fresh window.
	if _, err := e.agent.setProxy(ctx, proxySetArgs{ID: "demo", Service: "web", Port: 3000, Email: "user@example.com", TTLHours: 1}); err != nil {
		t.Fatal(err)
	}
	waitForBinding(t, e.agent, "demo", func(b *ProxyBinding) bool { return b.PublicURL == fake.url && b.Status == tunnelStatusActive })

	// Removal restores the original publish and clears the binding.
	if err := e.agent.removeProxy(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	if b, _ := e.agent.proxyBinding("demo"); b != nil {
		t.Fatalf("binding remains after remove: %+v", b)
	}
	composeBytes, err = os.ReadFile(filepath.Join(e.dir, "stacks", "demo", "compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(composeBytes), "127.0.0.1") || !strings.Contains(string(composeBytes), "8080:3000") {
		t.Fatalf("original port not restored:\n%s", composeBytes)
	}
}

func TestTunnelLogsAndAutoRetry(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	if _, err := e.agent.Stacks.Deploy(ctx, "demo", demoCompose, nil, DeployOptions{}, nil); err != nil {
		t.Fatal(err)
	}

	fake := &fakeTunnelStarter{
		url:       "https://demo-tunnel.trycloudflare.com",
		lines:     []string{"INF Starting tunnel", "\x1b[33mWRN Connection terminated\x1b[0m"},
		failFirst: 1,
	}
	e.agent.tunnelStarter = fake.starter()
	e.agent.cloudflaredOK = true

	if _, err := e.agent.setProxy(ctx, proxySetArgs{ID: "demo", Service: "web", Port: 3000, Email: "user@example.com", TTLHours: 1}); err != nil {
		t.Fatal(err)
	}

	// The first process dies: status error, backoff recorded, lines kept.
	var ti *TunnelInfo
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		b, err := e.agent.proxyBinding("demo")
		if err != nil || b == nil {
			t.Fatalf("binding: %v", err)
		}
		ti = e.agent.tunnelInfoFor("demo", b)
		if ti.Status == tunnelStatusError && ti.Attempts >= 1 && ti.RetryAt > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if ti == nil || ti.Status != tunnelStatusError {
		t.Fatalf("after exit: %+v", ti)
	}
	if ti.RetryAt <= time.Now().Unix()-5 {
		t.Errorf("retry_at = %d, want in the future", ti.RetryAt)
	}
	joined := strings.Join(ti.Lines, "\n")
	if !strings.Contains(joined, "INF Starting tunnel") || strings.Contains(joined, "\x1b[") {
		t.Errorf("kept lines = %#v", ti.Lines)
	}
	fake.mu.Lock()
	if fake.starts != 1 {
		t.Errorf("starts = %d, want 1 before retry is due", fake.starts)
	}
	fake.mu.Unlock()

	// Not due yet: reconcile leaves it alone. Due: it restarts and recovers.
	e.agent.reconcileTunnels(ctx)
	fake.mu.Lock()
	if fake.starts != 1 {
		t.Errorf("starts = %d after early reconcile, want 1", fake.starts)
	}
	fake.mu.Unlock()

	e.agent.tunnelRetryMu.Lock()
	e.agent.tunnelRetry["demo"].nextAt = time.Now().Unix() - 1
	e.agent.tunnelRetryMu.Unlock()
	e.agent.reconcileTunnels(ctx)

	waitForBinding(t, e.agent, "demo", func(b *ProxyBinding) bool { return b.PublicURL == fake.url })
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		b, _ := e.agent.proxyBinding("demo")
		ti = e.agent.tunnelInfoFor("demo", b)
		if ti.Status == tunnelStatusActive && ti.Attempts == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if ti.Status != tunnelStatusActive || ti.Attempts != 0 {
		t.Fatalf("after retry: %+v", ti)
	}
	if ti.RetryAt != 0 {
		t.Errorf("active tunnel retry_at = %d, want 0", ti.RetryAt)
	}
	if !strings.Contains(strings.Join(ti.Lines, "\n"), "INF Starting tunnel") {
		t.Errorf("active tunnel lines = %#v", ti.Lines)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.starts != 2 {
		t.Errorf("starts = %d, want 2", fake.starts)
	}
}

func TestNamedTunnelKeepsTokenOnNode(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	if _, err := e.agent.Stacks.Deploy(ctx, "demo", demoCompose, nil, DeployOptions{}, nil); err != nil {
		t.Fatal(err)
	}

	fake := &fakeTunnelStarter{url: "https://ignored.trycloudflare.com"}
	e.agent.tunnelStarter = fake.starter()
	e.agent.cloudflaredOK = true

	// A named tunnel needs a hostname and a token.
	if _, err := e.agent.setProxy(ctx, proxySetArgs{ID: "demo", Service: "web", Port: 3000, TTLHours: 3, Mode: "named"}); err == nil || !strings.Contains(err.Error(), "hostname") {
		t.Fatalf("named without hostname err = %v", err)
	}
	if _, err := e.agent.setProxy(ctx, proxySetArgs{ID: "demo", Service: "web", Port: 3000, TTLHours: 3, Mode: "named", Hostname: "app.example.com"}); !errors.Is(err, errNoTunnelToken) {
		t.Fatalf("named without token err = %v", err)
	}

	info, err := e.agent.setProxy(ctx, proxySetArgs{
		ID: "demo", Service: "web", Port: 3000, TTLHours: 3, Mode: "named",
		Hostname: "https://app.example.com/", Token: "tok_abc123",
	})
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode != "named" || info.Hostname != "app.example.com" {
		t.Errorf("info = %+v", info)
	}
	if info.PublicURL != "https://app.example.com" {
		t.Errorf("public url = %q, want the fixed hostname", info.PublicURL)
	}
	if fake.token != "tok_abc123" {
		t.Errorf("cloudflared token = %q", fake.token)
	}
	if fake.email != "" {
		t.Errorf("named tunnel should not pass a PIN email, got %q", fake.email)
	}
	if got := e.agent.tunnelToken("demo"); got != "tok_abc123" {
		t.Errorf("stored token = %q", got)
	}
	// The token must never reach the stack metadata the panel reads back.
	metaRaw, err := os.ReadFile(filepath.Join(e.dir, "stacks", "demo", "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(metaRaw), "tok_abc123") {
		t.Errorf("token leaked into meta.json: %s", metaRaw)
	}
	if b, _ := e.agent.proxyBinding("demo"); b == nil || b.Mode != "named" || b.Hostname != "app.example.com" {
		t.Fatalf("binding = %+v", b)
	}

	// Sharing again without pasting the token reuses the stored one.
	if _, err := e.agent.setProxy(ctx, proxySetArgs{
		ID: "demo", Service: "web", Port: 3000, TTLHours: 2, Mode: "named", Hostname: "app.example.com",
	}); err != nil {
		t.Fatalf("re-share without token: %v", err)
	}
	if fake.token != "tok_abc123" {
		t.Errorf("re-share token = %q", fake.token)
	}

	if err := e.agent.removeProxy(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	if got := e.agent.tunnelToken("demo"); got != "" {
		t.Errorf("token survived unshare: %q", got)
	}
}

func TestProxySetQuickWithoutEmail(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	if _, err := e.agent.Stacks.Deploy(ctx, "demo", demoCompose, nil, DeployOptions{}, nil); err != nil {
		t.Fatal(err)
	}

	fake := &fakeTunnelStarter{url: "https://public-tunnel.trycloudflare.com"}
	e.agent.tunnelStarter = fake.starter()
	e.agent.cloudflaredOK = true

	info, err := e.agent.setProxy(ctx, proxySetArgs{
		ID: "demo", Service: "web", Port: 3000, TTLHours: 1, Mode: "quick", Email: "   ",
	})
	if err != nil {
		t.Fatalf("setProxy quick without email: %v", err)
	}
	if info.Mode != "quick" {
		t.Errorf("mode = %q, want quick", info.Mode)
	}
	b := waitForBinding(t, e.agent, "demo", func(b *ProxyBinding) bool { return b.PublicURL == fake.url })
	if b.Email != "" {
		t.Errorf("binding email = %q, want empty", b.Email)
	}
	if fake.email != "" {
		t.Errorf("starter email = %q, want empty", fake.email)
	}
}
