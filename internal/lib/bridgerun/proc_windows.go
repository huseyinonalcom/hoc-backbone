//go:build windows

package bridgerun

import (
	"os/exec"
	"strconv"
	"syscall"
)

// killTree makes cancelling cmd kill its whole process tree, so the
// payload the bridge spawned dies with it.
func killTree(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
