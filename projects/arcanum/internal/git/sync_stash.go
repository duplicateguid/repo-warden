package git

import (
	"context"
	"errors"
	"fmt"
)

// workTree is the checked-out files of a repository during a sync.
//
// What a sync does before it knows that HEAD has to move leaves the files alone.
// Whatever moves HEAD calls setAside first.
type workTree struct {
	repoPath string
	// asked says that setAside has been called, and err what came of it.
	asked bool
	err   error
	// stash is nil when there was nothing to put aside.
	stash *autoStash
}

// setAsideError says that the uncommitted changes could not be put aside, so the
// sync did not go on.
type setAsideError struct{ err error }

func (e *setAsideError) Error() string { return fmt.Sprintf("stash failed: %s", e.err) }

// setAside puts the uncommitted changes to tracked files aside, the first time
// it is called. A caller that gets an error must not move HEAD.
//
// Untracked files stay where they are: git refuses to move HEAD onto one, and
// takes nothing away from it. nothingInTheWay covers the exception.
func (w *workTree) setAside(ctx context.Context) error {
	if w.asked {
		return w.err
	}
	w.asked = true
	stash, err := newAutoStash(ctx, w.repoPath)
	if err == nil && stash != nil {
		w.stash = stash
		err = stash.clear(context.WithoutCancel(ctx), w.repoPath)
	}
	if err != nil {
		w.err = &setAsideError{err: err}
	}
	return w.err
}

// giveBack restores the uncommitted changes at the end of a sync, however it
// ended, and returns what the sync is to return. When not all of them went
// back, that is what the user has to hear, whatever else became of the sync.
func (w *workTree) giveBack(ctx context.Context, result *SyncResult, err error) (*SyncResult, error) {
	if w.stash == nil {
		return result, err
	}
	defer w.stash.release()
	ctx = context.WithoutCancel(ctx)
	restoreErr := w.stash.restore(ctx, w.repoPath)
	if restoreErr == nil {
		w.stash.drop(ctx, w.repoPath)
		return result, err
	}
	var outcome string
	if err != nil {
		outcome = err.Error()
	} else {
		outcome = result.Detail
	}
	return &SyncResult{
		Status: SyncStatusUnrestored,
		Detail: fmt.Sprintf("%s, but your uncommitted changes are not all back: %s. A stash has all of them: git stash apply %s",
			outcome, restoreErr, w.stash.keep(ctx, w.repoPath)),
	}, nil
}

// skippedUnstashed turns the error of a sync that stopped because the changes
// could not be put aside into its result.
func skippedUnstashed(result *SyncResult, err error) (*SyncResult, error) {
	if failed := (*setAsideError)(nil); errors.As(err, &failed) {
		return &SyncResult{Status: SyncStatusSkipped, Detail: failed.Error()}, nil
	}
	return result, err
}
