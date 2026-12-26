package agent

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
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
	if mode == "named" {
		if err := a.setTunnelToken(stackID, token); err != nil {
			a.rollbackProxyLocked(info, origBytes, prevBinding)
			return nil, err
		}
	} else {
		a.dropTunnelToken(stackID)
	}
	if _, err := a.Stacks.Up(ctx, stackID, nil); err != nil {
		a.rollbackProxyLocked(info, origBytes, prevBinding)
		return nil, fmt.Errorf("compose up: %w", err)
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
	_, _ = a.Stacks.Up(ctx, info.ID, nil)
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
	if err := a.saveProxyBinding(stackID, nil); err != nil {
		return err
	}
	if _, err := a.Stacks.Up(ctx, stackID, nil); err != nil {
		return fmt.Errorf("compose up: %w", err)
	}
	return nil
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
