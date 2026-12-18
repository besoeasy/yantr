package agent

import (
	"testing"

	"github.com/besoeasy/yantr/core/podman"
)

func TestPodmanCLIEnvInjectsSocketAndHostSocket(t *testing.T) {
	env := map[string]string{}
	for _, kv := range podmanCLIEnv() {
		for i := 0; i < len(kv); i++ {
			if kv[i] == '=' {
				env[kv[:i]] = kv[i+1:]
				break
			}
		}
	}
	if got := env["CONTAINER_HOST"]; got != "unix://"+podman.SocketPath {
		t.Fatalf("CONTAINER_HOST = %q, want unix://%s", got, podman.SocketPath)
	}
	if got := env["HOST_PODMAN_SOCKET"]; got != podman.HostSocket() {
		t.Fatalf("HOST_PODMAN_SOCKET = %q, want %q", got, podman.HostSocket())
	}
	for _, removed := range []string{"PODMAN_SOCKET", "PODMAN_HOST"} {
		if _, ok := env[removed]; ok {
			t.Errorf("%s should not be injected", removed)
		}
	}
}
