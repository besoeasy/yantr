package podman

import (
	"context"
	"os"
	"strings"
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

func TestInstallerQuadletWiresHostSocket(t *testing.T) {
	data, err := os.ReadFile("../../ui/public/install.sh")
	if err != nil {
		t.Fatalf("read install.sh: %v", err)
	}
	script := string(data)
	for _, want := range []string{
		"Volume=${HOST_SOCK}:" + SocketPath,
		"Environment=HOST_PODMAN_SOCKET=${HOST_SOCK}",
		"show podman.socket -p Listen --value",
		"podman info --format",
		"AutoUpdate=registry",
		"enable --now podman-auto-update.timer",
		"--no-auto-update",
		"hostname -f",
		"Environment=NAME=${NODE_NAME}",
		"HostName=${NODE_NAME}",
		"Environment=AUTO_UPDATE=${AUTO_UPDATE_MODE}",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("install.sh missing %q", want)
		}
	}
}
