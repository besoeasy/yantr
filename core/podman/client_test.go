package podman

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSocketPathIsContainerMount(t *testing.T) {
	if SocketPath != "/run/podman/podman.sock" {
		t.Fatalf("SocketPath = %q, want /run/podman/podman.sock", SocketPath)
	}
}

func TestDetectHostSocketFromMountedHostRoot(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "run", "user", "1000", "podman")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "podman.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("unix socket unavailable in temp dir: %v", err)
	}
	defer ln.Close()

	if got := detectHostSocket(root); got != "/run/user/1000/podman/podman.sock" {
		t.Fatalf("detectHostSocket() = %q, want host socket path", got)
	}
}

func TestDetectHostSocketIgnoresRegularFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "run", "user", "1000", "podman")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "podman.sock"), []byte("not a socket"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := detectHostSocket(root); got != "" {
		t.Fatalf("detectHostSocket() = %q, want empty for non-socket", got)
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
