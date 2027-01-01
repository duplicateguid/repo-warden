package security

import (
	"context"
	"errors"
	"fmt"
)

// RestartFixAsync starts a fix from its first step, and discards what the last
// one left: its worktree and its saved state. If a fix is running for repoID,
// the call is a no-op.
//
// The last run may have been cancelled a moment ago and still be stopping. It
// works in the worktree and saves its state when it ends, so both are discarded
// only once it has ended, as part of the new run. A restart that is cancelled
// while it waits discards nothing.
func (f *Fixer) RestartFixAsync(
	repoID, repoPath, branch string,
	cves []Vulnerability,
) {
	job, ok := f.claimFixSlot(repoID, "skipping restart")
	if !ok {
		return
	}
	job.restarts = true
	f.startRun(job, repoID, "security fix restart", func(ctx context.Context) {
		f.fix(ctx, job, repoID, repoPath, branch, cves)
	})
}

// ClearFix discards the last fix of a repository: its worktree and its saved
// state. A fix that is running is cancelled first.
//
// It returns once that is done. When ctx ends before, because the cancelled run
// takes long to stop, the error wraps that of ctx, and the fix is discarded all
// the same as soon as the run has ended. No fix can be started for the
// repository in between. Any other error is a refusal: nothing is discarded.
func (f *Fixer) ClearFix(ctx context.Context, repoID string) error {
	job := f.activeJob(repoID)
	// A second request to clear waits for the first.
	if job == nil || !job.isDiscarding() {
		if job != nil && !job.IsDone() {
			f.Cancel(repoID)
		}
		var ok bool
		job, ok = f.startDiscarding(repoID)
		// Another request to clear may have taken the slot since it was
		// looked at. Only a fix that holds it is a reason to refuse.
		if !ok && !job.isDiscarding() {
			return fmt.Errorf("a fix was started for %s meanwhile", repoID)
		}
	}
	select {
	case <-job.ended:
		// Set if the background job of the fix could not be stopped.
		if reason := job.refusal(); reason != "" {
			return errors.New(reason)
		}
		return nil
	case <-ctx.Done():
		return fmt.Errorf("the cancelled fix is still stopping, and is cleared once it has: %w", ctx.Err())
	}
}

// startDiscarding takes the slot of a repository whose fix has ended or was
// cancelled, and discards that fix once its run has ended. When the slot is
// held, it returns the job that holds it and false.
func (f *Fixer) startDiscarding(repoID string) (*FixJob, bool) {
	job, ok := f.claimFixSlot(repoID, "not clearing", func(job *FixJob) {
		job.status = FixIdle
		job.discarding = true
	})
	if !ok {
		return job, false
	}

	f.startRun(job, repoID, "security fix clear", func(context.Context) {
		// Deferred, so that a panic does not leave the repository clearing.
		defer f.removeActiveIfSame(repoID, job)
		if err := f.stopHostedFix(repoID); err != nil {
			f.log("not discarding the fix of %s: %v", repoID, err)
			job.refuse(fmt.Sprintf("the fix that runs could not be stopped: %v", err))
			return
		}
		f.discardLastFix(repoID)
	})
	return job, true
}

// IsClearing reports whether the last fix of a repository is being discarded.
// Only this process knows: a clear is never saved.
func (f *Fixer) IsClearing(repoID string) bool {
	job := f.activeJob(repoID)
	return job != nil && job.isDiscarding()
}

// activeJob returns the job registered for a repository, or nil.
func (f *Fixer) activeJob(repoID string) *FixJob {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active[repoID]
}

// discardLastFix removes the worktree and the saved state of the last fix. The
// caller holds the repository's slot and its run has started, so no other run
// works in the worktree or saves a state.
func (f *Fixer) discardLastFix(repoID string) {
	state, err := f.store.GetFixState(repoID)
	if err != nil {
		f.log("discarding the fix of %s: reading its state: %v", repoID, err)
	}
	if state != nil {
		f.cleanupWorktree(state.RepoPath, state.WorktreePath)
	}
	if err := f.store.DeleteFixState(repoID); err != nil {
		f.log("discarding the fix of %s: deleting its state: %v", repoID, err)
	}
}
