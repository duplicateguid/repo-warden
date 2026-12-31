//go:build !unix

package jobs

import "sync"

var dirLock sync.Mutex

// lockDir holds off the other writers of this process only: there are no
// advisory locks on directories here.
func lockDir(string) (func(), error) {
	dirLock.Lock()
	return dirLock.Unlock, nil
}
