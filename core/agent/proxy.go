package agent

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// Internet sharing: a stack's web port can be exposed through a Cloudflare
// Quick Tunnel protected by an optional email PIN (--allowed-mail). The tunnel runs as
// a cloudflared container summoned through the node's Podman socket (see
// system_tunnel.go); the app port is rebound to loopback so the tunnel is the
// only public path. Every binding has a hard expiry (max MaxTunnelTTLHours)
// enforced here by stopping the tunnel container, regardless of visitor
// session cookies.

const (
	MaxTunnelTTLHours = 6

	tunnelStatusStarting = "starting"
	tunnelStatusActive   = "active"
	tunnelStatusExpired  = "expired"
	tunnelStatusError    = "error"

	tunnelPortBase = 20000
	tunnelPortEnd  = 21000
)

// ProxyBinding is the persisted sharing state of one stack (at most one web
// port per stack). It lives in the stack's meta.json next to the compose file.
type ProxyBinding struct {
	Service       string `json:"service"`
	ContainerPort int    `json:"container_port"`
	UpstreamPort  int    `json:"upstream_port"`
	// Original port entry, exactly as found in the compose file, so removing
	// the binding can restore the user's original publish verbatim.
	OriginalPort      string `json:"original_port,omitempty"`
	OriginalPublished string `json:"original_published,omitempty"`
	OriginalHostIP    string `json:"original_host_ip,omitempty"`
	LongSyntax        bool   `json:"long_syntax,omitempty"`
	// Mode is "quick" (a random trycloudflare.com link handed out by
	// cloudflared) or "named" (a Cloudflare tunnel token with a hostname the
	// user configured, so the link stays the same across restarts).
	Mode      string `json:"mode,omitempty"`
	Hostname  string `json:"hostname,omitempty"`
	Email     string `json:"email"`
	PublicURL string `json:"public_url,omitempty"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
	EnabledAt int64  `json:"enabled_at"`
	ExpiresAt int64  `json:"expires_at"`
}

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

func (a *Agent) proxyBinding(stackID string) (*ProxyBinding, error) {
	dir, err := a.Stacks.stackPath(stackID)
	if err != nil {
		return nil, err
	}
	meta, err := readMeta(dir)
	if err != nil {
		return nil, nil
	}
	if meta.Proxy == nil {
		return nil, nil
	}
	b := *meta.Proxy
	return &b, nil
}

func (a *Agent) saveProxyBinding(stackID string, b *ProxyBinding) error {
	dir, err := a.Stacks.stackPath(stackID)
	if err != nil {
		return err
	}
	meta, err := readMeta(dir)
	if err != nil {
		return err
	}
	meta.Proxy = b
	meta.UpdatedAt = time.Now().Unix()
	return writeJSONAtomic(filepath.Join(dir, "meta.json"), meta)
}

func (a *Agent) allProxyBindings() map[string]*ProxyBinding {
	out := map[string]*ProxyBinding{}
	stacks, err := a.Stacks.List()
	if err != nil {
		return out
	}
	for _, s := range stacks {
		if b, err := a.proxyBinding(s.ID); err == nil && b != nil {
			out[s.ID] = b
		}
	}
	return out
}

func (a *Agent) tunnelRunning(stackID string) bool {
	a.tunnelMu.Lock()
	defer a.tunnelMu.Unlock()
	_, ok := a.tunnelProcs[stackID]
	return ok
}

// tunnelInfoFor builds the panel view with the effective (time-aware) status.
func (a *Agent) tunnelInfoFor(stackID string, b *ProxyBinding) *TunnelInfo {
	mode := b.Mode
	if mode == "" {
		mode = "quick"
	}
	ti := &TunnelInfo{
		StackID:       stackID,
		Service:       b.Service,
		ContainerPort: b.ContainerPort,
		UpstreamPort:  b.UpstreamPort,
		Mode:          mode,
		Hostname:      b.Hostname,
		EnabledAt:     b.EnabledAt,
		ExpiresAt:     b.ExpiresAt,
	}
	switch {
	case time.Now().Unix() >= b.ExpiresAt:
		ti.Status = tunnelStatusExpired
	case !a.cloudflaredOK:
		ti.Status = tunnelStatusError
		ti.Error = "tunnel container support is unavailable"
	case b.Status == tunnelStatusError && b.Error != "" && !a.tunnelRunning(stackID):
		ti.Status = tunnelStatusError
		ti.Error = b.Error
	case b.PublicURL != "" && a.tunnelRunning(stackID):
		ti.Status = tunnelStatusActive
		ti.PublicURL = b.PublicURL
	default:
		ti.Status = tunnelStatusStarting
		// A named tunnel's address is known before it connects. For a quick
		// tunnel this stays empty until cloudflared prints its URL.
		ti.PublicURL = b.PublicURL
	}
	attempts, retryAt, lastLines := a.tunnelRetryInfo(stackID)
	ti.Attempts = attempts
	if ti.Status == tunnelStatusError {
		ti.RetryAt = retryAt
	}
	a.tunnelMu.Lock()
	proc := a.tunnelProcs[stackID]
	a.tunnelMu.Unlock()
	if proc != nil {
		ti.Lines = proc.snapshotLines()
	} else if len(lastLines) > 0 {
		ti.Lines = lastLines
	}
	return ti
}

// --- tunnel process lifecycle ----------------------------------------------

func (a *Agent) stopTunnelProc(stackID string) {
	a.tunnelMu.Lock()
	proc := a.tunnelProcs[stackID]
	delete(a.tunnelProcs, stackID)
	a.tunnelMu.Unlock()
	if proc != nil && proc.stop != nil {
		proc.stop()
	}
}

// startTunnelForBinding starts cloudflared for b. Caller must hold proxyMu.
func (a *Agent) startTunnelForBinding(stackID string, b *ProxyBinding) {
	proc := &tunnelProc{}
	email := b.Email
	expires := b.ExpiresAt
	mode := b.Mode
	upstreamURL := fmt.Sprintf("http://127.0.0.1:%d", b.UpstreamPort)
	spec := tunnelSpec{StackID: stackID, UpstreamURL: upstreamURL, Email: email}
	if mode == "named" {
		spec.Email = ""
		spec.Token = a.tunnelToken(stackID)
		if spec.Token == "" {
			b.Status = tunnelStatusError
			b.PublicURL = ""
			b.Error = errNoTunnelToken.Error()
			_ = a.saveProxyBinding(stackID, b)
			a.recordTunnelFailure(stackID, []string{b.Error})
			return
		}
	}
	onURL := func(url string) {
		a.proxyMu.Lock()
		defer a.proxyMu.Unlock()
		cur, err := a.proxyBinding(stackID)
		if err != nil || cur == nil {
			return
		}
		// Ignore URLs from a superseded tunnel run (email/expiry changed),
		// and never let a quick-tunnel URL replace a named tunnel's hostname.
		if cur.Email != email || cur.Mode != mode || cur.ExpiresAt != expires || time.Now().Unix() >= cur.ExpiresAt {
			return
		}
		cur.PublicURL = url
		cur.Status = tunnelStatusActive
		cur.Error = ""
		_ = a.saveProxyBinding(stackID, cur)
		a.resetTunnelRetry(stackID)
	}
	onExit := func(err error) {
		a.tunnelMu.Lock()
		current := a.tunnelProcs[stackID] == proc
		if current {
			delete(a.tunnelProcs, stackID)
		}
		a.tunnelMu.Unlock()
		if !current {
			return // intentional stop (remove / refresh / expiry): already handled
		}
		a.proxyMu.Lock()
		defer a.proxyMu.Unlock()
		cur, berr := a.proxyBinding(stackID)
		if berr != nil || cur == nil || time.Now().Unix() >= cur.ExpiresAt {
			return
		}
		cur.Status = tunnelStatusError
		cur.PublicURL = ""
		cur.Error = "cloudflared exited unexpectedly"
		if err != nil {
			cur.Error = fmt.Sprintf("cloudflared exited: %v", err)
		}
		_ = a.saveProxyBinding(stackID, cur)
		a.recordTunnelFailure(stackID, proc.snapshotLines())
		a.logf("yantr: cloudflared for stack %s exited: %v", stackID, err)
	}
	onLine := func(line string) {
		proc.appendLine(line)
	}
	stop, err := a.tunnelStarter(a.baseCtx, spec, onURL, onLine, onExit)
	if err != nil {
		a.logf("yantr: start cloudflared for stack %s: %v", stackID, err)
		b.Status = tunnelStatusError
		b.PublicURL = ""
		b.Error = fmt.Sprintf("start cloudflared: %v", err)
		_ = a.saveProxyBinding(stackID, b)
		a.recordTunnelFailure(stackID, []string{cleanComposeLine(b.Error)})
		return
	}
	proc.stop = stop
	a.tunnelMu.Lock()
	if a.tunnelProcs == nil {
		a.tunnelProcs = map[string]*tunnelProc{}
	}
	a.tunnelProcs[stackID] = proc
	a.tunnelMu.Unlock()
}

// reconcileTunnels enforces binding invariants: expiry stops the tunnel, the
// loopback rewrite is present in the compose file, and a live tunnel process
// exists for every unexpired binding. Runs on a ticker and at boot.
func (a *Agent) reconcileTunnels(ctx context.Context) {
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()
	bindings := a.allProxyBindings()
	now := time.Now().Unix()
	for stackID, b := range bindings {
		if now >= b.ExpiresAt {
			a.stopTunnelProc(stackID)
			if b.Status != tunnelStatusExpired || b.PublicURL != "" {
				b.Status = tunnelStatusExpired
				b.PublicURL = ""
				b.Error = ""
				_ = a.saveProxyBinding(stackID, b)
			}
			continue
		}
		if !a.cloudflaredOK {
			if b.Status != tunnelStatusError {
				b.Status = tunnelStatusError
				b.Error = "tunnel container support is unavailable"
				_ = a.saveProxyBinding(stackID, b)
			}
			continue
		}
		updated := a.ensureLoopbackApplied(ctx, stackID, b)
		if updated != nil {
			b = updated
		}
		if b.Status == tunnelStatusError {
			// Only process failures (recorded with a retry time) restart on
			// their own; other errors (compose rewrite, missing binary)
			// stay put until the user shares again.
			attempts, nextAt, _ := a.tunnelRetryInfo(stackID)
			if attempts == 0 || nextAt > now {
				continue
			}
		} else if a.tunnelRunning(stackID) {
			continue
		}
		b.Status = tunnelStatusStarting
		b.PublicURL = ""
		b.Error = ""
		_ = a.saveProxyBinding(stackID, b)
		a.startTunnelForBinding(stackID, b)
	}
}

func (a *Agent) tunnelLoop(ctx context.Context) {
	a.reconcileTunnels(ctx)
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.reconcileTunnels(ctx)
		}
	}
}

// ensureLoopbackApplied rewrites the compose port to loopback if a redeploy
// replaced the file, then brings the stack up. Returns the current binding.
func (a *Agent) ensureLoopbackApplied(ctx context.Context, stackID string, b *ProxyBinding) *ProxyBinding {
	info, err := a.Stacks.Get(stackID)
	if err != nil {
		return b
	}
	data, err := os.ReadFile(info.ComposePath)
	if err != nil {
		return b
	}
	out, rw, err := rewriteLoopbackPort(data, b.Service, b.ContainerPort, b.UpstreamPort)
	if err != nil {
		if cur, cerr := a.proxyBinding(stackID); cerr == nil && cur != nil && cur.Status != tunnelStatusError {
			cur.Status = tunnelStatusError
			cur.Error = err.Error()
			_ = a.saveProxyBinding(stackID, cur)
			return cur
		}
		return b
	}
	if !rw.Changed {
		return b
	}
	if rw.Original != "" {
		b.OriginalPort = rw.Original
	}
	if rw.LongSyntax {
		b.LongSyntax = true
		b.OriginalPublished = rw.OriginalPublished
		b.OriginalHostIP = rw.OriginalHostIP
	}
	if err := writeFileAtomic(info.ComposePath, out, 0o644); err != nil {
		a.logf("yantr: rewrite compose for tunnel %s: %v", stackID, err)
		return b
	}
	_ = a.saveProxyBinding(stackID, b)
	upCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if _, err := a.Stacks.Compose.Run(upCtx, info.Dir, info.ProjectName, info.ComposePath, "up", "-d"); err != nil {
		a.logf("yantr: compose up for tunnel %s: %v", stackID, err)
		if cur, cerr := a.proxyBinding(stackID); cerr == nil && cur != nil {
			cur.Status = tunnelStatusError
			cur.Error = fmt.Sprintf("compose up: %v", err)
			_ = a.saveProxyBinding(stackID, cur)
			return cur
		}
	}
	return b
}

// --- set / remove ------------------------------------------------------------

type proxySetArgs struct {
	ID       string `json:"id"`
	Service  string `json:"service"`
	Port     int    `json:"port"`
	Email    string `json:"email"`
	TTLHours int    `json:"ttl_hours"`
	// Mode is "quick" (default) or "named". A named tunnel needs a hostname
	// the user added in the Cloudflare dashboard and its tunnel token; the
	// token is kept on the node and never comes back through node state.
	Mode     string `json:"mode"`
	Hostname string `json:"hostname"`
	Token    string `json:"token"`
}

func (a *Agent) setProxy(ctx context.Context, args proxySetArgs) (*TunnelInfo, error) {
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()

	stackID := strings.TrimSpace(args.ID)
	service := strings.TrimSpace(args.Service)
	email := strings.TrimSpace(strings.ToLower(args.Email))
	mode := tunnelMode(args.Mode)
	hostname := normalizeHostname(args.Hostname)
	token := strings.TrimSpace(args.Token)
	if mode == "named" {
		email = ""
	}
	if err := validateProxySet(service, args.Port, args.TTLHours, email, hostname, mode == "named"); err != nil {
		return nil, err
	}
	if mode == "named" && token == "" {
		// Re-sharing a named tunnel with the token already on the node.
		token = a.tunnelToken(stackID)
		if token == "" {
			return nil, errNoTunnelToken
		}
	}
	info, err := a.Stacks.Get(stackID)
	if err != nil {
		return nil, err
	}
	declared := false
	for _, p := range info.Metadata.Ports {
		if p.Service == service && p.Port == args.Port {
			proto := strings.ToUpper(p.Protocol)
			if proto == "HTTP" || proto == "HTTPS" {
				declared = true
			}
		}
	}
	if !declared {
		return nil, fmt.Errorf("stack %s does not declare an HTTP/HTTPS port %d for service %s", stackID, args.Port, service)
	}

	origBytes, err := os.ReadFile(info.ComposePath)
	if err != nil {
		return nil, err
	}
	prevBinding, _ := a.proxyBinding(stackID)
	now := time.Now().Unix()
	expires := now + int64(args.TTLHours)*int64(time.Hour/time.Second)

	work := origBytes
	var binding *ProxyBinding
	composeChanged := false
	samePort := prevBinding != nil && prevBinding.Service == service && prevBinding.ContainerPort == args.Port

	if samePort {
		binding = prevBinding
		out, rw, rerr := rewriteLoopbackPort(work, service, args.Port, binding.UpstreamPort)
		if rerr != nil {
			return nil, rerr
		}
		if rw.Changed {
			work = out
			composeChanged = true
			if rw.Original != "" {
				binding.OriginalPort = rw.Original
			}
			if rw.LongSyntax {
				binding.LongSyntax = true
				binding.OriginalPublished = rw.OriginalPublished
				binding.OriginalHostIP = rw.OriginalHostIP
			}
		}
	} else {
		if prevBinding != nil {
			out, _, rerr := restoreLoopbackPort(work, prevBinding.Service, prevBinding.ContainerPort, prevBinding.UpstreamPort, prevBinding)
			if rerr != nil {
				return nil, rerr
			}
			work = out
			composeChanged = true
		}
		used := map[int]bool{}
		for _, b := range a.allProxyBindings() {
			used[b.UpstreamPort] = true
		}
		upstream, aerr := allocateUpstreamPort(used)
		if aerr != nil {
			return nil, aerr
		}
		out, rw, rerr := rewriteLoopbackPort(work, service, args.Port, upstream)
		if rerr != nil {
			return nil, rerr
		}
		work = out
		composeChanged = true
		binding = &ProxyBinding{
			Service:           service,
			ContainerPort:     args.Port,
			UpstreamPort:      upstream,
			OriginalPort:      rw.Original,
			OriginalPublished: rw.OriginalPublished,
			OriginalHostIP:    rw.OriginalHostIP,
			LongSyntax:        rw.LongSyntax,
		}
	}
	binding.Mode = mode
	binding.Email = email
	binding.EnabledAt = now
	binding.ExpiresAt = expires
	binding.PublicURL = ""
	binding.Status = tunnelStatusStarting
	binding.Error = ""
	if mode == "named" {
		// A named tunnel's address is fixed by its dashboard config, so the
		// link is known before cloudflared connects.
		binding.Hostname = hostname
		binding.PublicURL = "https://" + hostname
	} else {
		binding.Hostname = ""
	}

	a.stopTunnelProc(stackID)
	a.resetTunnelRetry(stackID)
	if composeChanged {
		if err := writeFileAtomic(info.ComposePath, work, 0o644); err != nil {
			return nil, err
		}
	}
	if err := a.saveProxyBinding(stackID, binding); err != nil {
		a.rollbackProxyLocked(info, origBytes, prevBinding)
		return nil, err
	}
	if composeChanged {
		if _, err := a.Stacks.Compose.Run(ctx, info.Dir, info.ProjectName, info.ComposePath, "up", "-d"); err != nil {
			a.rollbackProxyLocked(info, origBytes, prevBinding)
			return nil, fmt.Errorf("compose up: %w", err)
		}
	}
	if mode == "named" {
		if err := a.setTunnelToken(stackID, token); err != nil {
			a.rollbackProxyLocked(info, origBytes, prevBinding)
			return nil, err
		}
	} else {
		a.dropTunnelToken(stackID)
	}
	if a.cloudflaredOK {
		a.startTunnelForBinding(stackID, binding)
	} else {
		binding.Status = tunnelStatusError
		binding.Error = "tunnel container support is unavailable"
		_ = a.saveProxyBinding(stackID, binding)
	}
	return a.tunnelInfoFor(stackID, binding), nil
}

// rollbackProxyLocked restores the pre-set compose file and binding after a
// failed setProxy. Caller must hold proxyMu.
func (a *Agent) rollbackProxyLocked(info StackInfo, origBytes []byte, prevBinding *ProxyBinding) {
	_ = writeFileAtomic(info.ComposePath, origBytes, 0o644)
	if prevBinding == nil {
		_ = a.saveProxyBinding(info.ID, nil)
	} else {
		_ = a.saveProxyBinding(info.ID, prevBinding)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	_, _ = a.Stacks.Compose.Run(ctx, info.Dir, info.ProjectName, info.ComposePath, "up", "-d")
}

func (a *Agent) removeProxy(ctx context.Context, stackID string) error {
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()

	stackID = strings.TrimSpace(stackID)
	b, err := a.proxyBinding(stackID)
	if err != nil {
		return err
	}
	if b == nil {
		return nil
	}
	info, err := a.Stacks.Get(stackID)
	if err != nil {
		return err
	}
	a.stopTunnelProc(stackID)
	a.resetTunnelRetry(stackID)
	a.dropTunnelToken(stackID)
	data, err := os.ReadFile(info.ComposePath)
	if err != nil {
		return err
	}
	out, changed, err := restoreLoopbackPort(data, b.Service, b.ContainerPort, b.UpstreamPort, b)
	if err != nil {
		return err
	}
	if changed {
		if err := writeFileAtomic(info.ComposePath, out, 0o644); err != nil {
			return err
		}
	}
	if _, err := a.Stacks.Compose.Run(ctx, info.Dir, info.ProjectName, info.ComposePath, "up", "-d"); err != nil {
		return fmt.Errorf("compose up: %w", err)
	}
	return a.saveProxyBinding(stackID, nil)
}

func allocateUpstreamPort(used map[int]bool) (int, error) {
	for port := tunnelPortBase; port < tunnelPortEnd; port++ {
		if used[port] {
			continue
		}
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			continue
		}
		_ = ln.Close()
		return port, nil
	}
	return 0, fmt.Errorf("no free loopback port for tunnel upstream")
}

// --- compose port rewriting --------------------------------------------------

type portRewrite struct {
	Changed           bool
	AlreadyLoopback   bool
	Original          string
	OriginalPublished string
	OriginalHostIP    string
	LongSyntax        bool
}

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func setMappingValue(mapping *yaml.Node, key, value string) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1].Value = value
			mapping.Content[i+1].Tag = "!!str"
			return
		}
	}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value},
	)
}

func deleteMappingValue(mapping *yaml.Node, key string) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content = append(mapping.Content[:i], mapping.Content[i+2:]...)
			return
		}
	}
}

func servicePortsNode(doc *yaml.Node, service string) (*yaml.Node, error) {
	services := mappingValue(doc, "services")
	if services == nil {
		return nil, fmt.Errorf("compose file has no services")
	}
	svc := mappingValue(services, service)
	if svc == nil {
		return nil, fmt.Errorf("service %q not found in compose", service)
	}
	ports := mappingValue(svc, "ports")
	if ports == nil || ports.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("service %q publishes no ports in compose", service)
	}
	return ports, nil
}

func parseShortPort(s string) (parts []string, protoSuffix, containerPart string) {
	base := s
	if idx := strings.LastIndex(s, "/"); idx > 0 {
		suffix := s[idx+1:]
		switch strings.ToLower(suffix) {
		case "tcp", "udp", "sctp":
			base = s[:idx]
			protoSuffix = s[idx:]
		}
	}
	parts = strings.Split(base, ":")
	containerPart = parts[len(parts)-1]
	return parts, protoSuffix, containerPart
}

func encodeYAMLDoc(doc *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// rewriteLoopbackPort rebinds one service port to 127.0.0.1:<upstream> so only
// the tunnel (and local processes) can reach it. It is idempotent.
func rewriteLoopbackPort(data []byte, service string, containerPort, upstream int) ([]byte, portRewrite, error) {
	var rw portRewrite
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, rw, fmt.Errorf("parse compose: %w", err)
	}
	root := doc.Content[0]
	ports, err := servicePortsNode(root, service)
	if err != nil {
		return nil, rw, err
	}
	want := strconv.Itoa(containerPort)
	for _, entry := range ports.Content {
		switch entry.Kind {
		case yaml.ScalarNode:
			parts, protoSuffix, containerPart := parseShortPort(entry.Value)
			if containerPart != want {
				continue
			}
			if len(parts) == 3 && parts[0] == "127.0.0.1" && parts[1] == strconv.Itoa(upstream) {
				rw.AlreadyLoopback = true
				return data, rw, nil
			}
			rw.Original = entry.Value
			rw.Changed = true
			entry.Value = fmt.Sprintf("127.0.0.1:%d:%d%s", upstream, containerPort, protoSuffix)
			entry.Tag = "!!str"
			out, err := encodeYAMLDoc(&doc)
			return out, rw, err
		case yaml.MappingNode:
			target := mappingValue(entry, "target")
			if target == nil || target.Value != want {
				continue
			}
			published := mappingValue(entry, "published")
			hostIP := mappingValue(entry, "host_ip")
			pubVal, ipVal := "", ""
			if published != nil {
				pubVal = published.Value
			}
			if hostIP != nil {
				ipVal = hostIP.Value
			}
			if pubVal == strconv.Itoa(upstream) && ipVal == "127.0.0.1" {
				rw.AlreadyLoopback = true
				return data, rw, nil
			}
			rw.LongSyntax = true
			rw.OriginalPublished = pubVal
			rw.OriginalHostIP = ipVal
			rw.Changed = true
			setMappingValue(entry, "published", strconv.Itoa(upstream))
			setMappingValue(entry, "host_ip", "127.0.0.1")
			out, err := encodeYAMLDoc(&doc)
			return out, rw, err
		}
	}
	return nil, rw, fmt.Errorf("service %q does not publish container port %d in compose", service, containerPort)
}

// restoreLoopbackPort puts the original publish back. Lenient: if the entry
// is already restored, changed is false.
func restoreLoopbackPort(data []byte, service string, containerPort, upstream int, b *ProxyBinding) ([]byte, bool, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, false, fmt.Errorf("parse compose: %w", err)
	}
	root := doc.Content[0]
	ports, err := servicePortsNode(root, service)
	if err != nil {
		return nil, false, err
	}
	want := strconv.Itoa(containerPort)
	for _, entry := range ports.Content {
		if entry.Kind == yaml.ScalarNode {
			parts, _, containerPart := parseShortPort(entry.Value)
			if containerPart != want {
				continue
			}
			isLoopback := len(parts) == 3 && parts[0] == "127.0.0.1" && parts[1] == strconv.Itoa(upstream)
			if !isLoopback || b.OriginalPort == "" {
				return data, false, nil
			}
			if entry.Value == b.OriginalPort {
				return data, false, nil
			}
			entry.Value = b.OriginalPort
			entry.Tag = "!!str"
			out, err := encodeYAMLDoc(&doc)
			return out, true, err
		}
		if entry.Kind == yaml.MappingNode {
			target := mappingValue(entry, "target")
			if target == nil || target.Value != want {
				continue
			}
			published := mappingValue(entry, "published")
			hostIP := mappingValue(entry, "host_ip")
			pubVal, ipVal := "", ""
			if published != nil {
				pubVal = published.Value
			}
			if hostIP != nil {
				ipVal = hostIP.Value
			}
			if pubVal == b.OriginalPublished && ipVal == b.OriginalHostIP {
				return data, false, nil
			}
			if b.OriginalPublished == "" {
				deleteMappingValue(entry, "published")
			} else {
				setMappingValue(entry, "published", b.OriginalPublished)
			}
			if b.OriginalHostIP == "" {
				deleteMappingValue(entry, "host_ip")
			} else {
				setMappingValue(entry, "host_ip", b.OriginalHostIP)
			}
			out, err := encodeYAMLDoc(&doc)
			return out, true, err
		}
	}
	return data, false, nil
}
