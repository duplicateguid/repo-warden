package git

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// stashLockWait is far more than recoverStashes takes. It is a variable only for
// tests.
var stashLockWait = 30 * time.Second

const stashLockPoll = 20 * time.Millisecond

var errStashBusy = errors.New("another sync of this repository is recovering a stash")

// holdStashes says that an auto-stash of this repository is in use, in whichever
// worktree, until release is called or the process ends. Any number of syncs can
// say so at once.
func holdStashes(ctx context.Context, repoPath string) (release func(), err error) {
	dir, err := gitCommonDir(ctx, repoPath)
	if err != nil {
		// Where git finds no repository, what the lock is for fails by itself.
		return func() {}, onlyInterrupted(err)
	}
	for deadline := time.Now().Add(stashLockWait); ; time.Sleep(stashLockPoll) {
		release, busy := tryLockDir(dir, false)
		if !busy {
			return release, nil
		}
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("waiting for the stash: %w", err)
		}
		if time.Now().After(deadline) {
			return nil, errStashBusy
		}
	}
}
