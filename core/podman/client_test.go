package podman

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestHostSocketPrefersEnv is the regression guard for the install.sh
// contract: HOST_PODMAN_SOCKET is set by the installer and must win, so no
// runtime discovery (and no cached value) is involved.
func TestHostSocketPrefersEnv(t *testing.T) {
	t.Setenv("HOST_PODMAN_SOCKET", "/run/user/1000/podman/podman.sock")
	if got := HostSocket(); got != "/run/user/1000/podman/podman.sock" {
		t.Fatalf("HostSocket() = %q, want the HOST_PODMAN_SOCKET value", got)
	}
}

// A value copied straight out of `podman info` arrives URI-prefixed.
func TestHostSocketStripsUnixPrefix(t *testing.T) {
	t.Setenv("HOST_PODMAN_SOCKET", "unix:///run/user/1000/podman/podman.sock")
	if got := HostSocket(); got != "/run/user/1000/podman/podman.sock" {
		t.Fatalf("HostSocket() = %q, want the unix:// prefix stripped", got)
	}
}

// Without the env var there is no fallback discovery — guessing from inside
// the container can only yield the in-container mount point, which does not
// exist on a rootless host. The value is still returned rather than empty so
// callers fail with a clear path, and the omission is reported on stderr.
func TestHostSocketFallsBackToSocketPath(t *testing.T) {
	t.Setenv("HOST_PODMAN_SOCKET", "")
	if got := HostSocket(); got != SocketPath {
		t.Fatalf("HostSocket() = %q, want fallback %q", got, SocketPath)
	}
}

// The value must be re-read on every call. Caching it once (as an earlier
// sync.Once did) is what let a single transient failure pin a wrong path for
// the whole process lifetime.
func TestHostSocketIsNotCached(t *testing.T) {
	t.Setenv("HOST_PODMAN_SOCKET", "/first.sock")
	if got := HostSocket(); got != "/first.sock" {
		t.Fatalf("HostSocket() = %q, want /first.sock", got)
	}
	t.Setenv("HOST_PODMAN_SOCKET", "/second.sock")
	if got := HostSocket(); got != "/second.sock" {
		t.Fatalf("HostSocket() = %q, want the updated /second.sock", got)
	}
}

func TestResolveSocketPathPrefersExistingContainerHost(t *testing.T) {
	// A path that exists on disk must win, even when it is not the default.
	dir := t.TempDir()
	sock := dir + "/podman.sock"
	f, err := os.Create(sock)
	if err != nil {
		t.Fatalf("create temp socket: %v", err)
	}
	_ = f.Close()

	t.Setenv("CONTAINER_HOST", "unix://"+sock)
	if got := resolveSocketPath(); got != sock {
		t.Fatalf("resolveSocketPath() = %q, want %q", got, sock)
	}
}

// A CONTAINER_HOST that does not exist is ignored rather than adopted,
// otherwise a stale value would point the client at a dead socket.
func TestResolveSocketPathIgnoresMissingContainerHost(t *testing.T) {
	t.Setenv("CONTAINER_HOST", "unix:///nonexistent/yantr-test.sock")
	t.Setenv("PODMAN_SOCKET", "")
	t.Setenv("DOCKER_SOCKET", "")
	got := resolveSocketPath()
	if got == "/nonexistent/yantr-test.sock" || got == "unix:///nonexistent/yantr-test.sock" {
		t.Fatalf("resolveSocketPath() adopted the missing CONTAINER_HOST: %q", got)
	}
	allowed := map[string]bool{"/run/podman/podman.sock": true}
	if xdg := os.Getenv("XDG_RUNTIME_DIR"); xdg != "" {
		allowed[xdg+"/podman/podman.sock"] = true
	}
	allowed[fmt.Sprintf("/run/user/%d/podman/podman.sock", os.Getuid())] = true
	if !allowed[got] {
		t.Fatalf("resolveSocketPath() = %q, want the default or rootless socket", got)
	}
}

func TestWithCtxHasDeadline(t *testing.T) {
	ctx := WithCtx(context.Background())
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("WithCtx context has no deadline")
	}
	if time.Until(deadline) > DefaultCallTimeout || time.Until(deadline) <= 0 {
		t.Fatalf("deadline not within DefaultCallTimeout: %v", time.Until(deadline))
	}
}
