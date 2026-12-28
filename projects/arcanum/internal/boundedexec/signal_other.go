//go:build !unix

package boundedexec

import (
	"os"
	"os/exec"
	"syscall"
)

// setSession does nothing: there are no sessions here.
func setSession(_ *exec.Cmd) {}

// signalProcess kills process, the only signal every platform has.
func signalProcess(process *os.Process, _ syscall.Signal, _ bool) error {
	return process.Kill()
}

// groupGone is always true: only the command itself is stopped here.
func groupGone(_ *os.Process) bool { return true }
