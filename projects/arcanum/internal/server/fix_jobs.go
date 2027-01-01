package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/security"
)

// A fix runs as a background job where it can, and otherwise in the daemon, on
// s.securityFixer. Its saved state is its record either way. That of a job is
// written by the job's process, and by the daemon only once that has ended without
// saying how.

const (
	// fixOutputLimit is how much output of a fix is saved whose process was killed.
	fixOutputLimit = 1 << 20
	sseStep        = "step"

	errTooManyFixesFmt = "%d fixes are running already, in all repositories together. Wait for one to end, or cancel one."
)

// fixStart is a fix to be started.
type fixStart struct {
	repoID, repoPath string
	security.FixRequest
}

// isJob reports whether there is a job with an id, unfinished or not.
func (s *Server) isJob(id string) bool {
	_, err := s.jobs.Get(id)
	return err == nil
}

// unfinishedFixJob returns the job that runs the fix of a repository, or waits to,
// and nil if there is none.
func (s *Server) unfinishedFixJob(repoID string) (*jobs.Job, error) {
	list, err := s.jobs.List(repoID)
	if err != nil {
		return nil, err
	}
	for _, job := range list {
		if job.Kind == jobs.KindFix && !job.State.Finished() {
			return &job, nil
		}
	}
	return nil, nil
}

// startFix starts a fix, unless one runs for the repository already, and returns
// how it was started. Without a mode, a fix that failed is resumed.
func (s *Server) startFix(fix fixStart) (security.FixMode, error) {
	s.fixMu.Lock()
	defer s.fixMu.Unlock()
	unfinished, err := s.unfinishedFixJob(fix.repoID)
	if err != nil {
		return "", err
	}
	s.settleSavedFix(fix.repoID)
	if fix.Mode == "" {
		fix.Mode = s.defaultFixMode(fix.repoID)
	}
	if unfinished != nil {
		return fix.Mode, nil
	}
	// A fix that is still stopping in the daemon works in the same worktree, and
	// only the daemon can wait for it.
	if !s.securityFixer.Busy(fix.repoID) {
		if started, err := s.startFixJob(fix); started || err != nil {
			return fix.Mode, err
		}
	}
	s.startFixHere(fix)
	return fix.Mode, nil
}

func (s *Server) defaultFixMode(repoID string) security.FixMode {
	state, _ := s.securityStore.GetFixState(repoID)
	if state != nil && state.Status == security.FixFailed && state.WorktreePath != "" {
		return security.FixResume
	}
	return security.FixStart
}

// startFixJob starts a fix as a job. It reports false for one that has to run in
// the daemon.
func (s *Server) startFixJob(fix fixStart) (bool, error) {
	_, err := s.jobs.Start(s.changeContext(), jobs.Spec{
		Kind:     jobs.KindFix,
		RepoPath: fix.repoPath,
		Label:    fixLabel(len(fix.CVEs)),
		Input:    fix.FixRequest,
	})
	switch {
	case errors.Is(err, jobs.ErrUnavailable), errors.Is(err, jobs.ErrNotAllowed):
		return false, nil
	case errors.Is(err, jobs.ErrTooMany):
		return true, nil // one was started for the repository meanwhile
	}
	return err == nil, err
}

func fixLabel(cves int) string {
	switch cves {
	case 0:
		return "Fix CVEs"
	case 1:
		return "Fix 1 CVE"
	}
	return fmt.Sprintf("Fix %d CVEs", cves)
}

// startFixHere starts a fix in the daemon, which ends with it.
func (s *Server) startFixHere(fix fixStart) {
	switch fix.Mode {
	case security.FixRestart:
		// The last attempt is discarded once its run has ended.
		s.securityFixer.RestartFixAsync(fix.repoID, fix.repoPath, fix.Branch, fix.CVEs)
	case security.FixResume:
		s.securityFixer.ResumeFixAsync(fix.repoID, fix.repoPath, fix.Branch, fix.CVEs)
	case security.FixStart:
		// Clear stale persisted fix state and start fresh.
		_ = s.securityStore.DeleteFixState(fix.repoID)
		s.securityFixer.FixAsync(fix.repoID, fix.repoPath, fix.Branch, fix.CVEs)
	}
}

// stopFixJob ends the job that runs the fix of a repository, if there is one, and
// returns once it has ended.
func (s *Server) stopFixJob(repoID string) error {
	_, err := s.cancelFixJob(repoID)
	return err
}

// cancelFixJob is stopFixJob, and reports whether there was one to end.
func (s *Server) cancelFixJob(repoID string) (bool, error) {
	// A fix that is being started is waited for, so that it is not missed.
	s.fixMu.Lock()
	job, err := s.unfinishedFixJob(repoID)
	s.fixMu.Unlock()
	if err != nil || job == nil {
		return false, err
	}
	err = s.jobs.Cancel(s.changeContext(), job.ID)
	if errors.Is(err, jobs.ErrFinished) || errors.Is(err, jobs.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// saveEndedJob keeps, for the job manager, what is to be kept of a job that has
// ended.
func (s *Server) saveEndedJob(ctx context.Context, rec *jobs.Record) error {
	if rec.Kind != jobs.KindFix {
		return s.saveCommandJob(ctx, rec)
	}
	s.fixMu.Lock()
	defer s.fixMu.Unlock()
	return s.settleFix(ctx, rec.Job)
}

// settleFix has the saved fix of a job that has ended say that it has too, if the
// job's process could not. fixMu is held, so that no other fix saves its state.
func (s *Server) settleFix(ctx context.Context, job jobs.Job) error {
	state := s.fixOfJob(job.RepoID, job.ID)
	if state == nil || state.Status.Ended() {
		return nil
	}
	// Without its output, what was saved of it at the last step stays.
	printed, _, _ := s.jobs.ReadTail(ctx, job.ID, fixOutputLimit)
	return s.securityFixer.EndJobFix(job.RepoID, job.ID, fixEndCause(job.State), printed)
}

// settleSavedFix is settleFix for whatever fix is saved of a repository, so that
// one whose job has ended is never taken for one that runs. fixMu is held.
func (s *Server) settleSavedFix(repoID string) {
	state, err := s.securityStore.GetFixState(repoID)
	if err != nil || state == nil || state.JobID == "" || state.Status.Ended() {
		return
	}
	job, err := s.jobs.Get(state.JobID)
	switch {
	case errors.Is(err, jobs.ErrNotFound):
		job = &jobs.Job{ID: state.JobID, RepoID: repoID, State: jobs.StateInterrupted}
	case err != nil || !job.State.Finished():
		return
	}
	if err := s.settleFix(s.changeContext(), *job); err != nil {
		s.logf("Saving the end of the fix of %s: %v\n", repoID, err)
	}
}

// fixOfJob returns the saved fix of a job, nil if it has not saved one.
func (s *Server) fixOfJob(repoID, jobID string) *security.FixJobState {
	state, err := s.securityStore.GetFixState(repoID)
	if err != nil || state == nil || state.JobID != jobID {
		return nil
	}
	return state
}

// fixEndCause is why the fix of a job failed that did not say so itself.
func fixEndCause(state jobs.State) error {
	switch state {
	case jobs.StateCancelled:
		return security.ErrFixCancelled
	case jobs.StateFailed:
		return errors.New("the job failed; its output says why")
	case jobs.StateInterrupted, jobs.StateDone, jobs.StateQueued, jobs.StateRunning:
		// Only the first is an end without a word.
	}
	return security.ErrFixInterrupted
}

// currentFixJob returns the unfinished job of a repository's fix, nil if there is
// none, in which case the saved fix is settled and can be read.
func (s *Server) currentFixJob(repoID string) *jobs.Job {
	s.fixMu.Lock()
	defer s.fixMu.Unlock()
	job, err := s.unfinishedFixJob(repoID)
	if err != nil {
		s.logf("Looking for the fix of %s: %v\n", repoID, err)
		return nil
	}
	if job == nil {
		s.settleSavedFix(repoID)
	}
	return job
}

// waitingFix is the state of a fix whose job has saved none yet, as while it waits
// for its turn. What is saved is then still of the fix before it.
func waitingFix(job *jobs.Job) security.FixJobState {
	return security.FixJobState{
		RepoID:    job.RepoID,
		Status:    security.FixCreatingWorktree,
		Step:      1,
		Output:    []string{},
		StartedAt: job.CreatedAt,
		UpdatedAt: job.CreatedAt,
		JobID:     job.ID,
	}
}

// publishFixEnded says that the fix of a job has ended.
func (s *Server) publishFixEnded(job jobs.Job) {
	if job.State == jobs.StateDone {
		prURL := ""
		if job.Fix != nil {
			prURL = job.Fix.PRURL
		}
		s.securityFixer.PublishFixComplete(job.RepoID, prURL)
		return
	}
	reason := fixEndCause(job.State).Error()
	if state := s.fixOfJob(job.RepoID, job.ID); state != nil && state.Error != "" {
		reason = state.Error
	}
	s.securityFixer.PublishFixFailed(job.RepoID, reason)
}

// streamFixJob streams the fix that a job runs, in the events of a fix, until it
// ends or the client leaves. Without a last event the client asks again.
func (s *Server) streamFixJob(w http.ResponseWriter, r *http.Request, flusher http.Flusher, job *jobs.Job) {
	// The headers go now: a job may be quiet, or wait, for long.
	flusher.Flush()
	output, err := s.jobs.Output(r.Context(), job.ID, 0)
	if err != nil {
		return
	}
	defer output.Close()
	follower := &fixFollower{jobOutput: output, server: s, w: w, flusher: flusher, job: job}
	streamJobOutput(r.Context(), w, flusher, follower, jobEvents{
		output: func(line jobs.OutputLine) any { return map[string]string{jsonKeyLine: line.Line} },
		done:   s.fixJobDone,
	})
}

// fixFollower is the output of a fix's job, which sends what the output does not
// have when it is read: the steps, and the output of the runs before.
type fixFollower struct {
	jobOutput
	server   *Server
	w        http.ResponseWriter
	flusher  http.Flusher
	job      *jobs.Job
	began    bool
	lastStep int
}

func (f *fixFollower) Read(ctx context.Context) ([]jobs.OutputLine, *jobs.Job, error) {
	lines, ended, err := f.jobOutput.Read(ctx)
	// After the output was read and before it is sent: a fix saves what it goes on
	// from before it prints anything.
	if state := f.server.fixOfJob(f.job.RepoID, f.job.ID); state != nil {
		f.sendState(state)
	}
	return lines, ended, err
}

func (f *fixFollower) sendState(state *security.FixJobState) {
	if !f.began {
		f.began = true
		for _, line := range state.Output[:min(state.OutputBefore, len(state.Output))] {
			writeSSEEvent(f.w, sseOutput, map[string]string{jsonKeyLine: line})
		}
	}
	if state.Step != f.lastStep {
		f.lastStep = state.Step
		sendSSEEvent(f.w, f.flusher, sseStep, state.StepUpdate())
	}
}

// fixJobDone is the data of the last event of a fix that ran as a job.
func (s *Server) fixJobDone(job *jobs.Job) any {
	s.fixMu.Lock()
	err := s.settleFix(s.changeContext(), *job)
	s.fixMu.Unlock()
	if err != nil {
		s.logf("Saving the end of the fix of job %s: %v\n", job.ID, err)
	}
	state := s.fixOfJob(job.RepoID, job.ID)
	if state == nil { // it never began
		return fixDoneEvent(security.FixFailed, "", fixEndCause(job.State).Error())
	}
	return fixDoneEvent(state.Status, state.PRURL, state.Error)
}

// fixDoneEvent is the data of the last event of a fix.
func fixDoneEvent(status security.FixStatus, prURL, reason string) map[string]string {
	event := map[string]string{jsonKeyStatus: string(status)}
	if prURL != "" {
		event["prURL"] = prURL
	}
	if reason != "" {
		event[jsonKeyError] = reason
	}
	return event
}
