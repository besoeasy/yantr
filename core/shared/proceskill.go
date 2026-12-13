package shared

import (
	"os/exec"
	"syscall"
	"time"
)

// ConfigureProcessGroupKill makes ctx expiry actually bound a command whose
// children inherit its stdout/stderr pipes (podman-compose and its provider
// subprocesses do). CommandContext kills only the direct child; without a
// process-group kill, cmd.Wait blocks until every grandchild holding the
// pipe closes it — a hung grandchild wedges the caller (and whatever lock
// it holds) forever. WaitDelay is the backstop: if pipes are still open
// that long after cancellation, Wait returns and the copies are cut.
func ConfigureProcessGroupKill(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			// Negative pid targets the whole group created above.
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.WaitDelay = 10 * time.Second
}
