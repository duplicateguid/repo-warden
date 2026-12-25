//go:build linux

package docserver

import (
	"os/exec"
	"syscall"
)

// setChildAttrs puts hugo in its own process group, so its helpers can be
// signalled together, and asks the kernel to end it if arc dies first.
func setChildAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
}

// terminate signals hugo's whole process group.
func terminate(cmd *exec.Cmd) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
}
