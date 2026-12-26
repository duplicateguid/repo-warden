//go:build !linux

package familiar

import (
	"errors"
	"os"
	"runtime"
	"syscall"
)

// Alive reports whether the process exists, whoever owns it.
func (systemProcesses) Alive(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	defer func() { _ = process.Release() }()
	// Windows has no signal 0, and FindProcess already fails there for a pid
	// that does not exist.
	if runtime.GOOS == "windows" {
		return true
	}
	err = process.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, os.ErrPermission)
}

// StartTime is not read outside Linux, so a live pid is taken at its word.
func (systemProcesses) StartTime(int) (string, bool) {
	return "", false
}
