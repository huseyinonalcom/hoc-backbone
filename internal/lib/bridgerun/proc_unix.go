//go:build !windows

package bridgerun

import (
	"os/exec"
	"syscall"
)

// killTree makes cancelling cmd kill its whole process group, so the
// payload the bridge spawned dies with it.
func killTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
