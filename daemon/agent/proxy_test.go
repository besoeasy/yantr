package agent

import (
	"context"
	"errors"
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
