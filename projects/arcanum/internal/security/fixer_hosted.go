package security

import (
	"fmt"
	"path/filepath"
	"time"

	"udit.ca/arcanum/internal/notification"
)

// This file is the daemon's side of the fixes that run in background jobs.

// SetStopJob registers what ends the background job in which a fix of a
// repository runs, if there is one. ClearFix calls it before it discards
// anything, and discards nothing if it fails.
func (f *Fixer) SetStopJob(stop func(repoID string) error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopJob = stop
}

func (f *Fixer) stopHostedFix(repoID string) error {
	f.mu.Lock()
	stop := f.stopJob
	f.mu.Unlock()
	if stop == nil {
		return nil
	}
	return stop(repoID)
}

// Busy reports whether this process works on the fix of a repository: a fix runs
// here, is still stopping, or is being cleared.
func (f *Fixer) Busy(repoID string) bool {
	job := f.activeJob(repoID)
	if job == nil {
		return false
	}
	select {
	case <-job.ended:
		return false
	default:
		return true
	}
}

// Ended reports whether the status is one that a fix ends in, or that of none.
func (s FixStatus) Ended() bool {
	switch s {
	case FixDone, FixFailed, FixIdle:
		return true
	case FixCreatingWorktree, FixAnalyzing, FixFixing, FixCommitting, FixVerifying, FixCreatingPR, FixClearing:
		return false
	}
	return false
}

// StepUpdate is what the saved fix says about its step.
func (s *FixJobState) StepUpdate() FixStepUpdate { return fixJobFromState(s).ToUpdate() }

// EndJobFix records that the fix of a background job that has ended has failed,
// if its process could not do so itself, as when it was killed. printed is the
// output of the job, if it can be read. A fix that was saved as ended, or that is
// of another job, is left as it is.
func (f *Fixer) EndJobFix(repoID, jobID string, cause error, printed []string) error {
	state, err := f.store.GetFixState(repoID)
	if err != nil {
		f.log("the fix of job %s: %v", jobID, err)
		return nil
	}
	if state == nil || state.JobID != jobID || state.Status.Ended() {
		return nil
	}
	if len(printed) > 0 {
		before := min(state.OutputBefore, len(state.Output))
		state.Output = append(state.Output[:before:before], printed...)
	}
	state.Output = append(state.Output, outputLine(fmt.Sprintf("❌ Failed at step %d: %v", state.Step, cause)))
	state.Status, state.Error, state.UpdatedAt = FixFailed, cause.Error(), time.Now()
	if err := f.store.SaveFixState(state); err != nil {
		return err
	}
	// The process could not remove its lock.
	f.releaseWorktree(state.WorktreePath)
	return nil
}

// PublishFixComplete says that a fix has ended well, with the pull request it
// made, if it changed anything.
func (f *Fixer) PublishFixComplete(repoID, prURL string) {
	f.mu.Lock()
	bus := f.eventBus
	f.mu.Unlock()

	title := "Security fix changed nothing in %s"
	opts := []notification.Option{notification.WithRepoID(repoID)}
	if prURL != "" {
		title = "Security fix PR created for %s"
		opts = append(opts, notification.WithMetadata("prUrl", prURL))
	}
	notification.PublishIfBus(bus, notification.New(
		notification.EventSecurityFixComplete,
		notification.SeveritySuccess,
		fmt.Sprintf(title, filepath.Base(repoID)),
		opts...,
	))
}

// PublishFixFailed says that a fix has failed, and why.
func (f *Fixer) PublishFixFailed(repoID, errMsg string) { f.emitFixFailedEvent(repoID, errMsg) }
