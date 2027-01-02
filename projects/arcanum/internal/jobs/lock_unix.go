//go:build unix

package jobs

import (
	"os"
	"syscall"
)

// lockDir takes the exclusive advisory lock on dir, waiting for whoever has it.
// Every call opens dir itself, so it also holds off other callers in this
// process. The lock ends with the returned function, or with the process.
func lockDir(dir string) (func(), error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}
