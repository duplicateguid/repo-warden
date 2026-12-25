//go:build unix

package plugin

import (
	"os"
	"syscall"
)

// lockDir takes an exclusive lock on dir without waiting. The lock is dropped by
// the returned function, or by the kernel if the process dies.
func lockDir(dir string) (func(), error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}
