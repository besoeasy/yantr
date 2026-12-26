package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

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
	meta.Revision++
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
	if _, err := a.Stacks.Up(upCtx, stackID, nil); err != nil {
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
