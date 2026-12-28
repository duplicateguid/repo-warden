//go:build unix

package boundedexec

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// setProcessGroup has cmd start as the leader of a new process group.
func setProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// signalProcess signals process, or the group it leads. A process that has
// already gone is reported as os.ErrProcessDone, which os/exec ignores.
func signalProcess(process *os.Process, signal syscall.Signal, group bool) error {
	if !group {
		return process.Signal(signal)
	}
	if err := syscall.Kill(-process.Pid, signal); !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return os.ErrProcessDone
}
