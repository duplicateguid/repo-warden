package security

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/background"
	"udit.ca/arcanum/internal/notification"
)

// Fixer manages the AI-agent-driven CVE remediation workflow. The agent CLI
// (Claude or Copilot) is chosen per run through the agent provider.
type Fixer struct {
	scanner  *Scanner
	store    *Store
	mu       sync.Mutex
	active   map[string]*FixJob
	log      func(format string, args ...any)
	eventBus *notification.EventBus
	agentFn  func() FixAgent
	work     *background.Group         // runs the fixes; its context ends them
	stopJob  func(repoID string) error // see SetStopJob
}

// FixAgent names the AI CLI, and the model it should use, for a fix run.
type FixAgent struct {
	CLI   agentcli.CLI
	Model string
}

// NewFixer creates a Fixer that uses the given scanner and store.
// If logFn is nil a no-op logger is used.
func NewFixer(scanner *Scanner, store *Store, logFn func(string, ...any)) *Fixer {
	if logFn == nil {
		logFn = func(string, ...any) {
			// No-op logger: callers may omit logging by passing a nil logFn.
		}
	}
	return &Fixer{
		scanner: scanner,
		store:   store,
		active:  make(map[string]*FixJob),
		log:     logFn,
		work:    background.NewGroup(),
	}
}

// Stop stops the fixes that are running and starts no more. It does not wait:
// the channel it returns is closed once they have ended. A fix that was stopped
// has failed, and can be resumed.
func (f *Fixer) Stop() (ended <-chan struct{}) {
	f.work.Stop(errRestarting)
	return f.work.Close()
}

// SetAgentProvider registers the callback that supplies the agent CLI and
// model for CVE fix runs. The callback is consulted at the start of each run so
// config changes take effect without restarting the daemon. When unset the
// default CLI and its default model are used; an unsafe model degrades to the
// CLI's default.
func (f *Fixer) SetAgentProvider(fn func() FixAgent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.agentFn = fn
}

// fixAgent returns the CLI and model to invoke for this run.
func (f *Fixer) fixAgent() FixAgent {
	f.mu.Lock()
	fn := f.agentFn
	f.mu.Unlock()

	if fn == nil {
		return FixAgent{CLI: agentcli.Default, Model: agentcli.Default.DefaultModel()}
	}
	agent := fn()
	cli := agentcli.Normalize(string(agent.CLI))
	model := cli.SanitizeModel(agent.Model)
	if requested := strings.TrimSpace(agent.Model); requested != model {
		f.log("invalid %s fix model %q, falling back to %q", cli, requested, model)
	}
	return FixAgent{CLI: cli, Model: model}
}

// SetEventBus sets the event bus for publishing fix notifications.
func (f *Fixer) SetEventBus(bus *notification.EventBus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.eventBus = bus
}

// FixStatus returns the active fix job for a repo, or nil if none exists.
// If no in-memory job is found, it falls back to reading persisted state from disk.
func (f *Fixer) FixStatus(repoID string) *FixJob {
	if job := f.activeJob(repoID); job != nil {
		if job.isDiscarding() {
			// The fix is being cleared: there is none to report.
			return nil
		}
		return job
	}

	// Fall back to persisted state on disk.
	state, err := f.store.GetFixState(repoID)
	if err != nil || state == nil {
		return nil
	}
	return fixJobFromState(state)
}

// Cancel cancels the active fix for a repo, if one exists.
func (f *Fixer) Cancel(repoID string) bool {
	job := f.activeJob(repoID)
	if job == nil {
		return false
	}
	job.mu.Lock()
	cancel := job.cancel
	// A job that only clears the last fix is not a fix to cancel.
	if cancel == nil || job.discarding {
		job.mu.Unlock()
		return false
	}
	if job.status != FixDone && job.status != FixFailed {
		job.status = FixFailed
		job.err = ErrFixCancelled.Error()
	}
	job.mu.Unlock()
	cancel()
	job.AppendOutput("⛔ Fix cancelled by user")
	f.persistFixState(job, repoID)
	return true
}

// RecoverStaleFixes marks any persisted in-progress fix states as failed
// (they were interrupted by a service restart). Their worktrees are kept so the
// user can resume. A fix that runs in a background job goes on without the
// service, so it is left alone if hosted, which may be nil, says that there is a
// job with its id: whoever looks after the jobs says how it ended.
func (f *Fixer) RecoverStaleFixes(hosted func(jobID string) bool) {
	states, err := f.store.ListFixStates()
	if err != nil {
		f.log("RecoverStaleFixes: listing fix states: %v", err)
		return
	}

	for _, state := range states {
		if state.Status.Ended() {
			continue
		}
		if state.JobID != "" && hosted != nil && hosted(state.JobID) {
			continue
		}

		f.log("RecoverStaleFixes: marking stale fix %s (status=%s) as failed", state.RepoID, state.Status)
		state.Status = FixFailed
		state.Error = errRestarting.Error()
		state.UpdatedAt = time.Now()
		if err := f.store.SaveFixState(state); err != nil {
			f.log("RecoverStaleFixes: failed to persist recovered state for %s: %v", state.RepoID, err)
		}
		// Don't clean up worktrees — leave them so the user can resume. The
		// interrupted run could not remove its lock, though.
		f.releaseWorktree(state.WorktreePath)
	}
}

// emitFixCompleteEvent publishes a fix-complete notification.
func (f *Fixer) emitFixCompleteEvent(job *FixJob, repoID string) {
	f.PublishFixComplete(repoID, job.GetPRURL())
}

// emitFixFailedEvent publishes a fix-failed notification.
func (f *Fixer) emitFixFailedEvent(repoID, errMsg string) {
	f.mu.Lock()
	bus := f.eventBus
	f.mu.Unlock()

	notification.PublishIfBus(bus, notification.New(
		notification.EventSecurityFixFailed,
		notification.SeverityError,
		fmt.Sprintf("Security fix failed for %s", filepath.Base(repoID)),
		notification.WithDetail(errMsg),
		notification.WithRepoID(repoID),
	))
}
