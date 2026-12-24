package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestValidateProxySet(t *testing.T) {
	cases := []struct {
		name    string
		service string
		port    int
		ttl     int
		email   string
		wantErr string
	}{
		{"ok", "web", 3000, 6, "user@example.com", ""},
		{"ok min ttl", "web", 3000, 1, "a@b.co", ""},
		{"ttl too long", "web", 3000, 7, "user@example.com", "at most 6"},
		{"ttl zero", "web", 3000, 0, "user@example.com", "at least 1"},
		{"bad email", "web", 3000, 2, "not-an-email", "valid email"},
		{"empty email allowed", "web", 3000, 2, "", ""},
		{"whitespace email allowed", "web", 3000, 2, "   ", ""},
		{"bad port", "web", 0, 2, "user@example.com", "out of range"},
		{"empty service", "", 3000, 2, "user@example.com", "service is required"},
	}
	for _, c := range cases {
		err := validateProxySet(c.service, c.port, c.ttl, c.email, "", false)
		if c.wantErr == "" && err != nil {
			t.Errorf("%s: unexpected error %v", c.name, err)
		}
		if c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)) {
			t.Errorf("%s: err = %v, want substring %q", c.name, err, c.wantErr)
		}
	}
}

func TestExtractTunnelURL(t *testing.T) {
	line := "2026-12-16T03:09:45Z INF |  https://dream-edwards-segments-hopkins.trycloudflare.com   |"
	if got := extractTunnelURL(line); got != "https://dream-edwards-segments-hopkins.trycloudflare.com" {
		t.Errorf("extractTunnelURL = %q", got)
	}
	if got := extractTunnelURL("no tunnel here"); got != "" {
		t.Errorf("unexpected URL %q", got)
	}
}

const syncthingCompose = `
services:
  syncthing:
    image: docker.io/syncthing/syncthing:latest
    ports:
      - "8384"
      - "22000/tcp"
      - "9999:21027/udp"
`

func TestRewriteAndRestoreLoopbackPort(t *testing.T) {
	out, rw, err := rewriteLoopbackPort([]byte(syncthingCompose), "syncthing", 8384, 20001)
	if err != nil {
		t.Fatal(err)
	}
	if !rw.Changed || rw.Original != "8384" {
		t.Fatalf("rewrite = %+v", rw)
	}
	if !strings.Contains(string(out), "127.0.0.1:20001:8384") {
		t.Fatalf("loopback form missing:\n%s", out)
	}
	if !strings.Contains(string(out), "22000/tcp") || !strings.Contains(string(out), "9999:21027/udp") {
		t.Fatalf("other ports disturbed:\n%s", out)
	}

	// Idempotent: rewriting again reports already-loopback and changes nothing.
	out2, rw2, err := rewriteLoopbackPort(out, "syncthing", 8384, 20001)
	if err != nil {
		t.Fatal(err)
	}
	if rw2.Changed || !rw2.AlreadyLoopback || string(out2) != string(out) {
		t.Fatalf("second rewrite = %+v", rw2)
	}

	// Restore puts the original publish back.
	b := &ProxyBinding{Service: "syncthing", ContainerPort: 8384, UpstreamPort: 20001, OriginalPort: rw.Original}
	restored, changed, err := restoreLoopbackPort(out, "syncthing", 8384, 20001, b)
	if err != nil {
		t.Fatal(err)
	}
	if !changed || strings.Contains(string(restored), "127.0.0.1:20001") {
		t.Fatalf("restore changed=%v:\n%s", changed, restored)
	}
	// And it is direct again: a fresh rewrite must report a change.
	if _, rw3, err := rewriteLoopbackPort(restored, "syncthing", 8384, 20002); err != nil || !rw3.Changed {
		t.Fatalf("rewrite after restore = %+v err=%v", rw3, err)
	}

	// Unknown port / service are errors for rewrite.
	if _, _, err := rewriteLoopbackPort([]byte(syncthingCompose), "syncthing", 1234, 20001); err == nil {
		t.Errorf("expected error for unpublished port")
	}
	if _, _, err := rewriteLoopbackPort([]byte(syncthingCompose), "nope", 8384, 20001); err == nil {
		t.Errorf("expected error for unknown service")
	}
}

func TestRewriteLongSyntaxPort(t *testing.T) {
	src := `
services:
  web:
    image: nginx:alpine
    ports:
      - target: 3000
        published: 8080
        protocol: tcp
`
	out, rw, err := rewriteLoopbackPort([]byte(src), "web", 3000, 20000)
	if err != nil {
		t.Fatal(err)
	}
	if !rw.Changed || !rw.LongSyntax || rw.OriginalPublished != "8080" {
		t.Fatalf("rewrite = %+v\n%s", rw, out)
	}
	if !strings.Contains(string(out), "127.0.0.1") {
		t.Fatalf("host_ip missing:\n%s", out)
	}
	b := &ProxyBinding{Service: "web", ContainerPort: 3000, UpstreamPort: 20000, LongSyntax: true, OriginalPublished: rw.OriginalPublished, OriginalHostIP: rw.OriginalHostIP}
	restored, changed, err := restoreLoopbackPort(out, "web", 3000, 20000, b)
	if err != nil {
		t.Fatal(err)
	}
	if !changed || strings.Contains(string(restored), "host_ip") || !strings.Contains(string(restored), "8080") {
		t.Fatalf("restore changed=%v:\n%s", changed, restored)
	}
}

// fakeTunnelStarter records tunnel runs and reports a fixed public URL.
type fakeTunnelStarter struct {
	mu        sync.Mutex
	starts    int
	stops     int
	upstream  string
	email     string
	token     string
	url       string
	lines     []string
	failFirst int
}

func (f *fakeTunnelStarter) starter() tunnelStarterFunc {
	return func(ctx context.Context, spec tunnelSpec, onURL func(string), onLine func(string), onExit func(error)) (func(), error) {
		f.mu.Lock()
		f.starts++
		start := f.starts
		f.upstream = spec.UpstreamURL
		f.email = spec.Email
		f.token = spec.Token
		f.mu.Unlock()
		emit := func() {
			for _, line := range f.lines {
				if onLine != nil {
					onLine(line)
				}
			}
		}
		if start <= f.failFirst {
			go func() {
				// Give the agent time to register the process before exiting.
				time.Sleep(50 * time.Millisecond)
				emit()
				onExit(errors.New("cloudflared exited: signal killed"))
			}()
			return func() {}, nil
		}
		go func() {
			emit()
			onURL(f.url)
		}()
		var once sync.Once
		return func() {
			once.Do(func() {
				f.mu.Lock()
				f.stops++
				f.mu.Unlock()
				onExit(nil)
			})
		}, nil
	}
}

func waitForBinding(t *testing.T, a *Agent, stackID string, ok func(*ProxyBinding) bool) *ProxyBinding {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		b, err := a.proxyBinding(stackID)
		if err == nil && b != nil && ok(b) {
			return b
		}
		time.Sleep(20 * time.Millisecond)
	}
	b, _ := a.proxyBinding(stackID)
	t.Fatalf("binding never reached expected state: %+v", b)
	return b
}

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
