// Package podman provides a shared Podman API client and helper utilities.
package podman

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	dockerclient "github.com/docker/docker/client"
)

// Client is the shared Podman API client instance.
var Client *dockerclient.Client

// SocketPath is the Podman socket path used by the client.
var SocketPath string

// libpodHTTPClient makes raw HTTP requests over the Podman unix socket. It has
// no global Timeout so long-lived streams (exports, events) are safe; callers
// must provide a context with a deadline for one-shot requests.
var libpodHTTPClient *http.Client

func resolveSocketPath() string {
	for _, key := range []string{"CONTAINER_HOST", "PODMAN_SOCKET", "DOCKER_SOCKET"} {
		s := os.Getenv(key)
		if s == "" {
			continue
		}
		s = strings.TrimPrefix(s, "unix://")
		if _, err := os.Stat(s); err == nil {
			return s
		}
		if key != "CONTAINER_HOST" {
			return s
		}
	}

	// Rootless local socket: XDG_RUNTIME_DIR is the usual location when
	// running the agent directly on a workstation or as a user service.
	if xdg := os.Getenv("XDG_RUNTIME_DIR"); xdg != "" {
		p := xdg + "/podman/podman.sock"
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p := fmt.Sprintf("/run/user/%d/podman/podman.sock", os.Getuid()); func() bool {
		_, err := os.Stat(p)
		return err == nil
	}() {
		return p
	}

	// Fallback: the path install.sh bind-mounts the socket to inside the
	// container (install.sh).
	return "/run/podman/podman.sock"
}

func init() {
	SocketPath = resolveSocketPath()

	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "unix", SocketPath)
	}

	httpClient := &http.Client{Transport: &http.Transport{DialContext: dial}}
	libpodHTTPClient = &http.Client{Transport: &http.Transport{DialContext: dial}}

	var err error
	Client, err = dockerclient.NewClientWithOpts(
		dockerclient.WithHost("unix://"+SocketPath),
		dockerclient.WithHTTPClient(httpClient),
		dockerclient.WithAPIVersionNegotiation(),
	)
	if err != nil {
		panic("failed to create Podman client: " + err.Error())
	}
}

// DefaultCallTimeout bounds one-shot Podman API calls. Do not use it for
// streams (events, logs follow, stats stream) that must outlive a single request.
const DefaultCallTimeout = 30 * time.Second

// WithCtx returns a child context bounded by DefaultCallTimeout.
// The cancel is discarded; the deadline still releases resources after the
// timeout. Use it for one-shot Podman API calls where deferring cancel is
// awkward; for long-lived streams use the caller's context directly.
func WithCtx(parent context.Context) context.Context {
	ctx, cancel := context.WithTimeout(parent, DefaultCallTimeout)
	_ = cancel
	return ctx
}

// Background returns a context suitable for one-shot Podman API calls.
func Background() context.Context {
	return WithCtx(context.Background())
}

var warnHostSocketOnce sync.Once

// HostSocket returns the Podman socket path on the host system.
//
// install.sh pins this in the Quadlet as HOST_PODMAN_SOCKET, so the normal
// path is a plain environment read. There is deliberately no fallback
// discovery: guessing the host path from inside the container can only ever
// produce /run/podman/podman.sock, which does not exist on a rootless host —
// so a silent wrong answer is worse than an explicit complaint.
func HostSocket() string {
	if s := os.Getenv("HOST_PODMAN_SOCKET"); s != "" {
		return strings.TrimPrefix(s, "unix://")
	}
	warnHostSocketOnce.Do(func() {
		fmt.Fprintln(os.Stderr, "yantr: HOST_PODMAN_SOCKET is not set, so the host Podman socket "+
			"cannot be identified. Apps mounting /var/run/docker.sock will not deploy correctly. "+
			"install.sh sets it for you.")
	})
	return SocketPath
}
