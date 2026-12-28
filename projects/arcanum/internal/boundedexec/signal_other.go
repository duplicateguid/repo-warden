//go:build !unix

package boundedexec

import (
	"os"
	"os/exec"
	"syscall"
)

// setProcessGroup does nothing: there are no process groups here.
func setProcessGroup(_ *exec.Cmd) {}

// signalProcess kills process, the only signal every platform has.
func signalProcess(process *os.Process, _ syscall.Signal, _ bool) error {
	return process.Kill()
}
