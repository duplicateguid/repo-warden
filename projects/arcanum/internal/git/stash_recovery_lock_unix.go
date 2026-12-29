//go:build unix

package git

import (
	"errors"
	"os"
	"syscall"
)

// tryLockDir takes the exclusive advisory lock on dir without waiting, and
// reports whether someone else has it or a shared one. The lock ends with the
// returned function, or with the process.
func tryLockDir(dir string) (release func(), busy bool) {
	f, err := os.Open(dir)
	if err != nil {
		return func() {}, false
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		_ = f.Close()
		return func() {}, errors.Is(err, syscall.EWOULDBLOCK)
	}
	return func() { _ = f.Close() }, false
}
