package server

// With assisted_rebase on, a sync of the server leaves a rebase that stops on a
// conflict where it is (see git.KeepConflict) and hands it to the Resolver of
// package rebaseassist. When the agent has ended, the server accepts the result
// and pushes it, or rolls the rebase back: see rebase_assist_settle.go.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/background"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/rebaseassist"
)

const (
	routeRebaseAssist = "/repos/{id}/rebase-assist"

	// Under the configuration directory: the jobs of the Resolver, and the
	// conflicts that no agent is to have again.
	rebaseAssistDir   = "rebase-assist"
	rebaseGivenUpFile = "rebase-assist-given-up.json"

	// settleRetryEvery is how long the end of a job waits before it tries again
	// to hold a repository that is busy.
	settleRetryEvery = time.Second
	// settleStopWait is how long it goes on trying once the server is stopped.
	settleStopWait = 30 * time.Second

	errNoRebaseAgent = "no agent is at work on a rebase of this repository"

	// detailNotHandedOver takes why no agent was given the rebase.
	detailNotHandedOver = "not handed to an agent, since %s"
	reasonGivenUp       = "an agent did not resolve this conflict before"
)

// errAgentAtWork is why a checkout with a rebase that an agent has is not
// changed or removed.
var errAgentAtWork = errors.New("an agent is resolving a rebase in this repository; cancel that first")

// rebaseAssist is the part of the server that has an agent resolve the rebases
// that its syncs leave stopped.
type rebaseAssist struct {
	resolver *rebaseassist.Resolver
	givenUp  *givenUpStore
	retry    time.Duration
	stopWait time.Duration
}

// syncFunc is git.SyncRepo, or what stands in for it.
type syncFunc func(ctx context.Context, repoPath string, options ...git.SyncOption) (*git.SyncResult, error)

// initRebaseAssist sets up the assisted rebase, which keeps its files in
// configDir.
func (s *Server) initRebaseAssist(configDir string) {
	logf := func(format string, args ...any) { s.logf("rebase assist: "+format+"\n", args...) }
	s.assist = rebaseAssist{
		givenUp:  &givenUpStore{path: filepath.Join(configDir, rebaseGivenUpFile), logf: logf},
		retry:    settleRetryEvery,
		stopWait: settleStopWait,
	}
	s.assist.resolver = rebaseassist.New(rebaseassist.Options{
		Dir:    filepath.Join(configDir, rebaseAssistDir),
		Agent:  func() rebaseassist.Agent { return rebaseassist.Agent(s.resolveFixAgent()) },
		Settle: s.settleRebase,
		Logf:   logf,
	})
}

// RecoverRebases rolls back, in the background, the rebases that an agent had
// when the daemon last stopped. Call it once, after New.
func (s *Server) RecoverRebases() { s.assist.resolver.Recover() }

// noMoreChanges reports whether the process is about to end.
func (s *Server) noMoreChanges() bool { return s.draining.Load() || s.locks.Closed() }

// assistedRebaseOn reports whether a sync may keep a conflict for an agent.
func (s *Server) assistedRebaseOn() (on bool) {
	if s.assist.resolver == nil || s.noMoreChanges() {
		return false
	}
	s.reloadConfigIfChanged()
	s.readConfig(func() { on = s.cfg.AssistedRebase })
	return on
}

// scheduledSync is what the scheduler syncs a repository with.
func (s *Server) scheduledSync(ctx context.Context, repoPath string) (*git.SyncResult, error) {
	return s.assistedSync(ctx, repoPath, git.SyncRepo, false)
}

// assistedSync is sync for every sync that the server runs, the scheduled ones
// included. The caller holds the repository. With assisted_rebase on, a rebase
// that stops on a conflict is handed to an agent, which works on it in the
// background. retry hands over also a conflict that an agent failed at before.
func (s *Server) assistedSync(ctx context.Context, repoPath string, sync syncFunc, retry bool) (*git.SyncResult, error) {
	if !s.assistedRebaseOn() {
		return sync(ctx, repoPath)
	}
	result, err := sync(ctx, repoPath, git.KeepConflict())
	if err != nil || result == nil || result.Kept == nil {
		return result, err
	}
	return s.handOver(ctx, result, retry)
}

// handOver gives the kept rebase of result to an agent. One that no agent gets
// is rolled back at once, while the sync still holds the repository.
func (s *Server) handOver(ctx context.Context, result *git.SyncResult, retry bool) (*git.SyncResult, error) {
	kept := result.Kept
	switch {
	case s.noMoreChanges():
		return s.notHandedOver(ctx, kept, errStopping.Error())
	// What failed can have been the agent and not the conflict, one that is not
	// logged in for example, so a request can have it tried again.
	case !retry && s.assist.givenUp.holds(kept):
		return s.notHandedOver(ctx, kept, reasonGivenUp)
	}
	if err := s.assist.resolver.Start(kept); err != nil {
		return s.notHandedOver(ctx, kept, err.Error())
	}
	notification.PublishIfBus(s.eventBus, notification.RebaseHandedOver(
		git.PathToID(kept.RepoPath), filepath.Base(kept.RepoPath), kept.Branch, kept.Files))
	return result, nil
}

// notHandedOver rolls back a kept rebase that no agent gets, and says why in
// the result, which is that of a sync that aborted the conflict itself.
func (s *Server) notHandedOver(ctx context.Context, kept *git.KeptRebase, why string) (*git.SyncResult, error) {
	reason := fmt.Sprintf(detailNotHandedOver, why)
	result, err := kept.RollBack(ctx)
	if err != nil {
		s.publishRebaseEnd(kept, notification.RebaseStuck, notification.SeverityError, reason, err.Error())
		return nil, fmt.Errorf("%s: %w", reason, err)
	}
	result.Detail += "; " + reason
	return result, nil
}

// publishRebaseEnd tells the user that a rebase ended without a push.
func (s *Server) publishRebaseEnd(kept *git.KeptRebase, outcome notification.RebaseOutcome, severity notification.Severity, reasons ...string) {
	notification.PublishIfBus(s.eventBus, notification.RebaseRolledBack(
		git.PathToID(kept.RepoPath), filepath.Base(kept.RepoPath), kept.Branch, outcome, severity, reasons...))
}

// stopRebaseAgents stops the agents and waits up to grace for their rebases to
// be settled: rolled back, or pushed when the agent had ended. One whose
// repository cannot be held is left for the next start.
func (s *Server) stopRebaseAgents(grace time.Duration) {
	if s.assist.resolver == nil {
		return
	}
	stopping, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if !background.Wait(stopping, s.assist.resolver.Stop()) {
		s.logf("WARNING: a rebase that an agent had was not settled within %s of being stopped\n", grace)
	}
}

// agentAt reports whether the working tree at path has a rebase that is with an
// agent, or waits to be settled. Nothing holds the repository for that, so
// whatever removes a worktree has to ask.
func (s *Server) agentAt(path string) bool {
	return s.assist.resolver != nil && s.assist.resolver.Holds(path)
}

// rebaseAssistResponse is the JSON payload for GET and DELETE
// /api/repos/{id}/rebase-assist.
type rebaseAssistResponse struct {
	// Job is the job of the repository: the one that waits for an agent or has
	// one, or the last one that ended. It is absent when there has been none
	// since the daemon started.
	Job *rebaseassist.Job `json:"job,omitempty"`
}

func (s *Server) handleGetRebaseAssist(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if s.findRepoByID(id) == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	var resp rebaseAssistResponse
	if job, ok := s.assist.resolver.Job(id); ok {
		resp.Job = &job
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleCancelRebaseAssist stops the agent of a repository, or takes its job
// out of the queue. It answers before the rebase is rolled back.
func (s *Server) handleCancelRebaseAssist(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if s.findRepoByID(id) == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	job, ok := s.assist.resolver.Job(id)
	if !ok || !s.assist.resolver.Cancel(id) {
		writeJSON(w, http.StatusNotFound, errorBody(errNoRebaseAgent))
		return
	}
	writeJSON(w, http.StatusAccepted, rebaseAssistResponse{Job: &job})
}
