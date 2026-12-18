// Package podman provides a shared Podman API client and helper utilities.
package podman

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	dockerclient "github.com/docker/docker/client"
)

// Client is the shared Podman API client instance.
var Client *dockerclient.Client

// SocketPath is where install.sh bind-mounts the host rootless Podman socket
// inside the yantr container.
const SocketPath = "/run/podman/podman.sock"

// libpodHTTPClient makes raw HTTP requests over the Podman unix socket. It has
// no global Timeout so long-lived streams (exports, events) are safe; callers
// must provide a context with a deadline for one-shot requests.
var libpodHTTPClient *http.Client

func init() {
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

// HostSocket returns the rootless Podman socket path as seen on the host.
// App templates interpolate it to mount the host socket into their containers;
// inside the yantr container the host filesystem is mounted at /host, so the
// host path is derived from the mounted runtime directory rather than env.
func HostSocket() string {
	if sock := detectHostSocket("/host"); sock != "" {
		return sock
	}
	userSock := fmt.Sprintf("/run/user/%d/podman/podman.sock", os.Getuid())
	if isSocket(userSock) {
		return userSock
	}
	return SocketPath
}

func detectHostSocket(hostRoot string) string {
	if hostRoot == "" {
		return ""
	}
	matches, _ := filepath.Glob(filepath.Join(hostRoot, "run", "user", "*", "podman", "podman.sock"))
	sort.Strings(matches)
	for _, match := range matches {
		if !isSocket(match) {
			continue
		}
		rel, err := filepath.Rel(hostRoot, match)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "run/user/") {
			return "/" + rel
		}
	}
	return ""
}

func isSocket(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode()&os.ModeSocket != 0
}
