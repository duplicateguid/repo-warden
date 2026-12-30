package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"udit.ca/arcanum/internal/repolock"
)

// whileHeld runs change with the repository at repoPath held. The error is
// repolock.ErrBusy, and change does not run, when it is being changed already.
//
// A request that has to wait its turn gives up when it ends, and change does not
// run then either. Once change runs, it does not end with the request. It is
// repolock.ErrClosed when the server is about to stop, and errAgentAtWork while
// an agent has a rebase of the checkout.
func (s *Server) whileHeld(r *http.Request, repoPath string, change func(ctx context.Context) error) error {
	return s.whileWorktreeHeld(r, repoPath, repoPath, func(ctx context.Context) error {
		// The rebase holds nothing, and what it made is not checked before it is
		// accepted: a commit or a push now would take it as it is.
		if s.agentAt(repoPath) {
			return errAgentAtWork
		}
		return change(ctx)
	})
}

// whileWorktreeHeld is whileHeld for a change that the repository at repoPath
// makes to its worktree at worktreePath. See repolock.Locks.AcquireWorktree.
func (s *Server) whileWorktreeHeld(r *http.Request, repoPath, worktreePath string, change func(ctx context.Context) error) error {
	release, err := s.locks.AcquireWorktree(r.Context(), repoPath, worktreePath)
	if err != nil {
		return err
	}
	defer release()
	return change(s.changeContext())
}

// readGrace is how long a repository may still be read, once the server has been
// stopped, for the answer to a change that was made.
const readGrace = 10 * time.Second

// afterChange is what the outcome of a change is read under. The change is made
// by then, so the server being stopped must not turn it into an error: the read
// gets readGrace from that moment on. Use it while the repository is still held,
// since Drain stops everything once none is, and cancel it when the read is done:
// that also lets go of ctx.
func afterChange(ctx context.Context) (context.Context, context.CancelFunc) {
	reading, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() { time.AfterFunc(readGrace, cancel) })
	return reading, func() {
		stop()
		cancel()
	}
}

// writeChangeError answers a change to a repository that failed, or that did not
// start because the repository is busy.
func writeChangeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, repolock.ErrBusy), errors.Is(err, errAgentAtWork):
		status = http.StatusConflict
	case errors.Is(err, repolock.ErrClosed):
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, errorBody(err.Error()))
}
