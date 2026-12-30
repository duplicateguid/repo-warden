package server

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/rebaseassist"
	"udit.ca/arcanum/internal/repolock"
)

// detailNotAgain follows a failure after which the same conflict is not handed
// over again.
const detailNotAgain = "No agent gets this conflict again until the branch or what it is rebased onto changes, " +
	"unless you sync the repository from its card."

// settleRebase is the rebaseassist.Settle of the server: with the repository
// held, it accepts what the agent made of the rebase and pushes it, or rolls
// the rebase back, and tells the user. It returns false only when the
// repository cannot be held because the process is stopping.
func (s *Server) settleRebase(ctx context.Context, job rebaseassist.Job) (settled bool) {
	// The user wants no agent on this conflict, also not after the next sync.
	// Noted first, so that it holds when the rebase is left for the next start.
	if job.Cancelled() {
		s.assist.givenUp.add(job.Kept)
	}
	release, err := s.holdToSettle(ctx, job.Kept.RepoPath)
	if err != nil {
		s.logf("rebase assist: %s: left for the next start: %v\n", job.RepoID, err)
		return false
	}
	defer release()
	// Under the server's context, which outlives ctx: a stop of the Resolver
	// must not cut off a push that origin may take all the same.
	s.followRebase(job, s.concludeRebase(s.changeContext(), job))
	return true
}

// holdToSettle holds the repository, however long it is busy. It fails when the
// repository cannot be held any more, or stays busy for long after ctx ended.
func (s *Server) holdToSettle(ctx context.Context, repoPath string) (release func(), err error) {
	// A stop of the process is what calls for the rollback of a job that was at
	// work, so the wait goes on for a while after ctx has ended.
	waiting, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	stop := context.AfterFunc(ctx, func() { time.AfterFunc(s.assist.stopWait, cancel) })
	defer stop()
	for {
		release, err = s.locks.Acquire(waiting, repoPath)
		if !errors.Is(err, repolock.ErrBusy) {
			return release, err
		}
		select {
		case <-waiting.Done():
			return nil, context.Cause(ctx)
		case <-time.After(s.assist.retry):
		}
	}
}

// concludeRebase accepts or rolls back the rebase of a job, and reports whether
// that left the repository changed.
func (s *Server) concludeRebase(ctx context.Context, job rebaseassist.Job) (changed bool) {
	var refused error
	// Only the agent of an ended job may have finished the rebase.
	if job.Status == rebaseassist.StatusEnded {
		result, err := job.Kept.Accept(ctx)
		if err == nil {
			return s.rebaseAccepted(ctx, job, result)
		}
		refused = err
	}
	return s.rollBackRebase(ctx, job, refused)
}

// rebaseAccepted reports what came of the push of an accepted rebase.
func (s *Server) rebaseAccepted(ctx context.Context, job rebaseassist.Job, result *git.SyncResult) (changed bool) {
	kept := job.Kept
	s.syncStates.Record(job.RepoID, result)
	if result.PushFailed() {
		// A push that a stop of the process cut off says nothing of the conflict.
		if ctx.Err() == nil {
			s.assist.givenUp.add(kept)
		}
		s.publishRebaseEnd(kept, notification.RebaseNotPushed, notification.SeverityError, result.Detail, s.notAgain(kept))
		return result.Changed
	}
	s.assist.givenUp.remove(kept)
	severity := notification.SeveritySuccess
	if result.Status != git.SyncStatusSynced {
		// Pushed, but the submodules did not follow.
		severity = notification.SeverityWarning
	}
	notification.PublishIfBus(s.eventBus, notification.RebaseResolved(
		job.RepoID, filepath.Base(kept.RepoPath), kept.Branch, job.Files, severity, result.Detail))
	return result.Changed
}

// rollBackRebase rolls back the rebase of a job whose result is not taken.
// refused is why Accept did not take it, when it was asked.
func (s *Server) rollBackRebase(ctx context.Context, job rebaseassist.Job, refused error) (changed bool) {
	kept, why := job.Kept, job.Error
	if refused != nil {
		why = refused.Error()
	}
	// A job that was stopped is not one that the agent failed at; settleRebase
	// has noted one that the user cancelled.
	if job.Status != rebaseassist.StatusStopped && ctx.Err() == nil {
		s.assist.givenUp.add(kept)
	}
	result, err := kept.RollBack(ctx)
	if err != nil {
		s.publishRebaseEnd(kept, notification.RebaseStuck, notification.SeverityError, why, err.Error())
		return false
	}
	s.publishRebaseEnd(kept, notification.RebaseNotResolved, notification.SeverityWarning, why, result.Detail, s.notAgain(kept))
	return result.Changed
}

// notAgain tells the user that no agent gets the conflict again, when that is so.
func (s *Server) notAgain(kept *git.KeptRebase) string {
	if s.assist.givenUp.holds(kept) {
		return detailNotAgain
	}
	return ""
}

// followRebase does what is due after a job: the worktrees are listed again,
// the dashboard reads the repository again, and one that changed is scanned, as
// after a sync.
func (s *Server) followRebase(job rebaseassist.Job, changed bool) {
	s.requestWorktrees(job.Kept.RepoPath)
	repoPath := s.findRepoByID(job.RepoID)
	if repoPath == "" {
		return
	}
	var scan []string
	if changed {
		scan = []string{repoPath}
	}
	s.followSyncs([]string{repoPath}, scan)
}
