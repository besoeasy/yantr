package podman

import (
	"context"
	"testing"
	"time"
)

func TestSocketPathIsContainerMount(t *testing.T) {
	if SocketPath != "/run/podman/podman.sock" {
		t.Fatalf("SocketPath = %q, want /run/podman/podman.sock", SocketPath)
	}
}

func TestHostSocketReadsEnv(t *testing.T) {
	t.Setenv("HOST_PODMAN_SOCKET", "  /run/user/1001/podman/podman.sock\n")
	if got := HostSocket(); got != "/run/user/1001/podman/podman.sock" {
		t.Fatalf("HostSocket() = %q, want trimmed host socket path", got)
	}
}

func TestHostSocketEmptyWhenUnset(t *testing.T) {
	t.Setenv("HOST_PODMAN_SOCKET", "")
	if got := HostSocket(); got != "" {
		t.Fatalf("HostSocket() = %q, want empty fallback", got)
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
