package agent

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

type tunnelProc struct {
	stop func()

	mu    sync.Mutex
	lines []string
}

const maxTunnelLogLines = 40

// appendLine keeps the last cloudflared output lines, cleaned the same way
// deploy output is, for the panel's tunnel log view.
func (p *tunnelProc) appendLine(line string) {
	line = cleanComposeLine(line)
	if line == "" {
		return
	}
	if len(line) > 500 {
		line = line[:500]
	}
	p.mu.Lock()
	p.lines = append(p.lines, line)
	if len(p.lines) > maxTunnelLogLines {
		p.lines = p.lines[len(p.lines)-maxTunnelLogLines:]
	}
	p.mu.Unlock()
}

func (p *tunnelProc) snapshotLines() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.lines...)
}

// tunnelRetryState remembers a dropped tunnel's backoff and last lines after
// its process is gone, until it either comes back or the binding ends.
type tunnelRetryState struct {
	attempts int
	nextAt   int64
	lines    []string
}

var tunnelRetryDelays = []int64{10, 30, 60, 120, 300}

func (a *Agent) recordTunnelFailure(stackID string, lines []string) (int, int64) {
	a.tunnelRetryMu.Lock()
	defer a.tunnelRetryMu.Unlock()
	if a.tunnelRetry == nil {
		a.tunnelRetry = map[string]*tunnelRetryState{}
	}
	st := a.tunnelRetry[stackID]
	if st == nil {
		st = &tunnelRetryState{}
		a.tunnelRetry[stackID] = st
	}
	st.attempts++
	idx := st.attempts - 1
	if idx >= len(tunnelRetryDelays) {
		idx = len(tunnelRetryDelays) - 1
	}
	st.nextAt = nowUnix() + tunnelRetryDelays[idx]
	if len(lines) > 0 {
		st.lines = append([]string(nil), lines...)
	}
	return st.attempts, st.nextAt
}

func (a *Agent) resetTunnelRetry(stackID string) {
	a.tunnelRetryMu.Lock()
	defer a.tunnelRetryMu.Unlock()
	delete(a.tunnelRetry, stackID)
}

func (a *Agent) tunnelRetryInfo(stackID string) (int, int64, []string) {
	a.tunnelRetryMu.Lock()
	defer a.tunnelRetryMu.Unlock()
	st := a.tunnelRetry[stackID]
	if st == nil {
		return 0, 0, nil
	}
	return st.attempts, st.nextAt, append([]string(nil), st.lines...)
}

// tunnelSpec is one tunnel run: a quick tunnel to upstreamURL, or a named
// tunnel that cloudflared runs from a token (upstreamURL is unused then,
// because the ingress rules live in the Cloudflare dashboard).
type tunnelSpec struct {
	StackID     string
	UpstreamURL string
	Email       string
	Token       string
}

// tunnelStarterFunc runs one tunnel for a binding. onURL fires when the
// public URL appears in its output, onLine for every output line, and onExit
// when it ends on its own (not after an intentional stop).
type tunnelStarterFunc func(ctx context.Context, spec tunnelSpec, onURL func(string), onLine func(string), onExit func(error)) (stop func(), err error)

var tunnelEmailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
var tunnelURLRe = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)
var tunnelHostnameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// tunnelMode normalises the sharing mode; quick is the default.
func tunnelMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "named") {
		return "named"
	}
	return "quick"
}

// normalizeHostname accepts what people copy from the dashboard: a full URL,
// a hostname with a trailing dot, or plain host.
func normalizeHostname(host string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.TrimPrefix(h, "https://")
	h = strings.TrimPrefix(h, "http://")
	if i := strings.IndexAny(h, "/?#"); i >= 0 {
		h = h[:i]
	}
	return strings.TrimSuffix(h, ".")
}

func validateProxySet(service string, containerPort, ttlHours int, email, hostname string, named bool) error {
	if strings.TrimSpace(service) == "" {
		return fmt.Errorf("service is required")
	}
	if containerPort < 1 || containerPort > 65535 {
		return fmt.Errorf("port %d out of range", containerPort)
	}
	if ttlHours < 1 {
		return fmt.Errorf("ttl_hours must be at least 1")
	}
	if ttlHours > MaxTunnelTTLHours {
		return fmt.Errorf("ttl_hours must be at most %d", MaxTunnelTTLHours)
	}
	if named {
		// A named tunnel is authenticated in Cloudflare (Access or your own
		// rules), so no PIN email is involved.
		if !tunnelHostnameRe.MatchString(hostname) {
			return fmt.Errorf("a hostname like app.example.com is required for a named tunnel")
		}
		return nil
	}
	email = strings.TrimSpace(email)
	if email != "" && !tunnelEmailRe.MatchString(email) {
		return fmt.Errorf("a valid email is required for the tunnel PIN")
	}
	return nil
}

func extractTunnelURL(text string) string {
	return tunnelURLRe.FindString(text)
}

// defaultTunnelStarter summons the cloudflared container through the node's
// Podman socket. The agent image ships no cloudflared binary; the image is
// pulled on demand, exactly like the volume browser image.
func defaultTunnelStarter(p Podman, logf func(format string, args ...any)) tunnelStarterFunc {
	return func(ctx context.Context, spec tunnelSpec, onURL func(string), onLine func(string), onExit func(error)) (func(), error) {
		onReady := func(url string) {
			logf("yantr: cloudflared tunnel ready at %s", url)
			if onURL != nil {
				onURL(url)
			}
		}
		return p.StartTunnel(ctx, TunnelSpec{
			StackID:     spec.StackID,
			Image:       defaultTunnelImage,
			UpstreamURL: spec.UpstreamURL,
			Email:       spec.Email,
			Token:       spec.Token,
		}, onReady, onLine, onExit)
	}
}

// --- binding persistence ---------------------------------------------------
