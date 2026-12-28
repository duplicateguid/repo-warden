//go:build unix

package git

import (
	"errors"
	"os"
	"syscall"
)

// tryLockDir takes an advisory lock on dir without waiting, and reports whether
// someone else has it. The lock ends with the returned function, or with the
// process.
func tryLockDir(dir string, exclusive bool) (release func(), busy bool) {
	f, err := os.Open(dir)
	if err != nil {
		return func() {}, false
	}
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	err = syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
	if err != nil {
		_ = f.Close()
		return func() {}, errors.Is(err, syscall.EWOULDBLOCK)
	}
	return func() { _ = f.Close() }, false
}
