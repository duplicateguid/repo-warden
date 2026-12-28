//go:build unix

package boundedexec

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// setSession has cmd start as the leader of a new session, and so of a new
// process group.
func setSession(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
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

// groupGone reports whether no process is left in the group process leads.
func groupGone(process *os.Process) bool {
	return errors.Is(syscall.Kill(-process.Pid, 0), syscall.ESRCH)
}
