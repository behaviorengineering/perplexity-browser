//go:build !windows

package cdp

import (
	"os/exec"
	"syscall"
)

// ownProcessGroup starts the command in a new process group, so a signal to the parent's group misses it.
func ownProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
