package git

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

// stashLockWait is for a push in another worktree that takes long. It is a
// variable only for tests.
var stashLockWait = 30 * time.Second

const stashLockPoll = 20 * time.Millisecond

var errStashBusy = errors.New("another sync of this repository is using the stash")

// lockStash keeps a push and a drop from running at once in the worktrees of a
// repository, whichever arc process runs them. `git stash drop` looks its entry
// up first and then deletes by position, so a push in between has it delete the
// new entry, with changes that are nowhere else by then.
//
// Pushes share the lock and a drop has it alone. The user's own git knows
// nothing of it.
func lockStash(ctx context.Context, repoPath string, alone bool) (release func(), err error) {
	dir, err := run(ctx, repoPath, gitSubcmdRevParse, "--git-common-dir")
	if err != nil {
		// Where git finds no repository, what the lock is for fails by itself.
		return func() {}, onlyInterrupted(err)
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(repoPath, dir)
	}
	for deadline := time.Now().Add(stashLockWait); ; time.Sleep(stashLockPoll) {
		release, busy := tryLockDir(dir, alone)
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
