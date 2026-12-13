package shared

import (
	"os/exec"
	"testing"
)

func TestConfigureProcessGroupKill(t *testing.T) {
	cmd := exec.Command("true")
	ConfigureProcessGroupKill(cmd)
	if cmd.Cancel == nil {
		t.Fatal("Cancel must be set so ctx expiry kills the process group, not just the direct child")
	}
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		t.Fatal("Setpgid must be true so the group exists for Cancel to target")
	}
	if cmd.WaitDelay <= 0 {
		t.Fatalf("WaitDelay must be positive as a backstop, got %v", cmd.WaitDelay)
	}
	// Cancel before start (no Process) must not panic.
	if err := cmd.Cancel(); err != nil {
		t.Fatalf("Cancel with no process should be a no-op, got %v", err)
	}
}
