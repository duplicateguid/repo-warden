package security

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime/debug"
	"time"
)

// fixStep represents a single step in the fix workflow.
type fixStep struct {
	status  FixStatus
	message string
	fn      func() error
}

// FixAsync starts a background CVE fix workflow.
// If a fix is already running for repoID, the call is a no-op.
func (f *Fixer) FixAsync(
	repoID, repoPath, branch string,
	cves []Vulnerability,
) {
	job, ok := f.claimFixSlot(repoID, "skipping")
	if !ok {
		return
	}

	f.startRun(job, repoID, "security fix", func(ctx context.Context) {
		f.fix(ctx, job, repoID, repoPath, branch, cves)
	})
}

// startRun runs a claimed job in the background and marks it ended afterwards.
// label names the run in the log if it panics.
//
// A job can be replaced while its cancelled run is still stopping. Both work in
// the same worktree and save under the same id, so the new run waits for the old
// one, which is not long: every command of a cancelled run is stopped. A job
// that is cancelled or stopped while it waits does not run. After Stop, the job
// fails without having run.
func (f *Fixer) startRun(job *FixJob, repoID, label string, run func(context.Context)) {
	// Create cancellable context BEFORE spawning the goroutine so SSE clients
	// always find the already-registered job immediately.
	ctx, cancel := context.WithCancel(f.work.Context())
	job.mu.Lock()
	job.cancel = cancel
	job.waiting = true
	job.mu.Unlock()

	started := f.work.Go(func(context.Context) {
		defer close(job.ended)
		defer cancel()
		defer func() {
			if r := recover(); r != nil {
				f.log("PANIC in %s for %s: %v\n%s", label, repoID, r, debug.Stack())
				f.failJob(job, repoID, job.GetStep(), fmt.Errorf("internal error (panic): %v", r))
			}
		}()
		if job.after != nil {
			<-job.after
		}
		// A clear is not called off, and nothing of it is saved.
		if job.isDiscarding() || f.takeOver(ctx, job, repoID) {
			run(ctx)
			return
		}
		f.dropRun(job, repoID)
	})
	if !started {
		cancel()
		if !job.isDiscarding() {
			job.takeRecord()
			f.failJob(job, repoID, job.GetStep(), context.Canceled)
		}
		close(job.ended)
	}
}

// takeOver gives job the repository's worktree and saved state, once the run
// before it has ended. A restart then discards the last fix.
//
// This is decided once. It reports false for a job that was cancelled, or
// stopped with the service, before then: such a job never had them, so it
// removes and saves nothing, since a run started after it may already count on
// what is there. A job that is called off later, such as during the discard, has
// them: it runs, fails on its ended context, and that is saved.
func (f *Fixer) takeOver(ctx context.Context, job *FixJob, repoID string) bool {
	if !job.takeRecordIfWanted(ctx) {
		return false
	}
	if job.restarts {
		f.discardLastFix(repoID)
	}
	return true
}

// dropRun ends a job that took nothing over. A cancelled one has failed already;
// one that the service stopped has yet to.
func (f *Fixer) dropRun(job *FixJob, repoID string) {
	defer f.scheduleActiveJobCleanup(repoID, job)
	if !job.IsDone() {
		f.failJob(job, repoID, job.GetStep(), context.Canceled)
	}
}

// claimFixSlot atomically checks for an in-progress fix for repoID and, if none,
// reserves the slot by creating and registering a new FixJob. It returns the new
// job and true, or, if a fix is already running, the job that holds the slot and
// false.
//
// prepare sets up the new job under the lock that registers it, so that no one
// sees the job without.
func (f *Fixer) claimFixSlot(repoID, skipReason string, prepare ...func(*FixJob)) (*FixJob, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var after <-chan struct{}
	if existing, running := f.active[repoID]; running {
		st := existing.GetStatus()
		if st != FixFailed && st != FixDone {
			f.log("fix already running for %s, %s", repoID, skipReason)
			return existing, false
		}
		// Allow re-trigger for failed/done jobs.
		delete(f.active, repoID)
		after = existing.ended
	}
	job := &FixJob{
		status:    FixCreatingWorktree,
		step:      1,
		output:    []string{},
		startedAt: time.Now(),
		ended:     make(chan struct{}),
		after:     after,
	}
	for _, set := range prepare {
		set(job)
	}
	f.active[repoID] = job
	return job, true
}

// scheduleActiveJobCleanup removes the active job entry after a delay so SSE
// clients can still read terminal state. Done jobs linger longer than failed
// ones. Intended to be used as `defer f.scheduleActiveJobCleanup(repoID, job)`.
// It captures the specific job from this run so a later run's active entry is
// never deleted early by this run's deferred cleanup.
func (f *Fixer) scheduleActiveJobCleanup(repoID string, job *FixJob) {
	delay := cleanupLingerDelay(job)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				f.log("PANIC in fix cleanup for %s: %v\n%s", repoID, r, debug.Stack())
			}
		}()
		time.Sleep(delay)
		f.removeActiveIfSame(repoID, job)
	}()
}

func cleanupLingerDelay(job *FixJob) time.Duration {
	if job != nil && job.GetStatus() == FixDone {
		return 5 * time.Minute
	}
	return 10 * time.Second
}

func (f *Fixer) removeActiveIfSame(repoID string, job *FixJob) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.active[repoID] == job {
		delete(f.active, repoID)
	}
}

// cleanupWorktreeOnSuccess removes the fix worktree only when the job finished
// successfully. On failure the worktree is left for inspection/resume. Intended
// to be used as `defer f.cleanupWorktreeOnSuccess(job, repoPath, worktreePath)`.
func (f *Fixer) cleanupWorktreeOnSuccess(job *FixJob, repoPath, worktreePath string) {
	if job.GetStatus() == FixDone {
		f.cleanupWorktree(repoPath, worktreePath)
	}
}

// fixStepInputs bundles the coordinates and workflow inputs needed to build the
// ordered list of fix steps, shared by fix and fixResume.
type fixStepInputs struct {
	repoID       string
	repoPath     string
	branch       string
	worktreePath string
	branchName   string
	cves         []Vulnerability
}

// buildFixSteps returns the ordered CVE-remediation workflow steps.
func (f *Fixer) buildFixSteps(
	ctx context.Context,
	job *FixJob,
	in fixStepInputs,
	onOutput func(string),
) []fixStep {
	return []fixStep{
		{FixCreatingWorktree, stepCreatingGitWorktreeMessage, func() error {
			err := f.stepCreateWorktree(ctx, in.repoPath, in.worktreePath, in.branchName)
			if errors.Is(err, errForeignWorktree) {
				// Not ours: never offer it for resume or clean it up later.
				job.clearWorktree()
			}
			return err
		}},
		{FixAnalyzing, stepBuildingPromptMessage, nil},
		{FixFixing, stepInvokingAgentMessage, func() error {
			return f.stepInvokeAgent(ctx, job, in.worktreePath, in.repoPath, in.branch, in.cves, onOutput)
		}},
		{FixCommitting, "Committing and pushing changes", func() error {
			return f.stepCommitAndPush(ctx, job, in.worktreePath, in.branchName, in.cves)
		}},
		{FixVerifying, stepVerifyingFixesMessage, func() error {
			return f.stepVerifyFixes(ctx, job, in.repoID, in.worktreePath, len(in.cves), onOutput)
		}},
		{FixCreatingPR, stepCreatingPRMessage, func() error {
			return f.stepCreatePR(ctx, job, in.worktreePath, in.branch, in.cves)
		}},
	}
}

// fix executes the multi-step CVE remediation workflow.
func (f *Fixer) fix(
	ctx context.Context,
	job *FixJob,
	repoID, repoPath, branch string,
	cves []Vulnerability,
) {
	// Keep done jobs around for 5 minutes so SSE clients can read them.
	// Failed jobs are removed after a short delay so the user can retry quickly.
	defer f.scheduleActiveJobCleanup(repoID, job)

	// Capture output directly on the job.
	onOutput := func(line string) {
		job.AppendOutput(line)
	}

	shortHash := fmt.Sprintf("%d", time.Now().Unix())
	branchName := fixBranchPrefix + shortHash
	worktreePath := filepath.Join(filepath.Dir(repoPath), filepath.Base(repoPath)+"-security-fix")

	job.mu.Lock()
	job.repoPath = repoPath
	job.worktree = worktreePath
	job.branchName = branchName
	job.baseBranch = branch
	job.cves = cves
	job.mu.Unlock()

	// Only clean up worktree on success. On failure, leave it so the user
	// can inspect or manually fix issues and then resume.
	defer f.cleanupWorktreeOnSuccess(job, repoPath, worktreePath)
	// Runs first: the worktree is locked only while the run is working in it.
	defer f.releaseWorktree(worktreePath)

	steps := f.buildFixSteps(ctx, job, fixStepInputs{
		repoID:       repoID,
		repoPath:     repoPath,
		branch:       branch,
		worktreePath: worktreePath,
		branchName:   branchName,
		cves:         cves,
	}, onOutput)

	f.executeSteps(job, repoID, steps)
}

// executeSteps runs each step, updating job status.
func (f *Fixer) executeSteps(job *FixJob, repoID string, steps []fixStep) {
	f.executeStepsFrom(job, repoID, steps, 1)
}

// executeStepsFrom runs steps starting from fromStep (1-based), skipping earlier steps.
func (f *Fixer) executeStepsFrom(job *FixJob, repoID string, steps []fixStep, fromStep int) {
	for i, step := range steps {
		stepNum := i + 1
		if stepNum < fromStep {
			// Only a step that runs becomes the job's: a reader, or a save, must
			// not see the resume go back to one that is done.
			job.AppendOutput(fmt.Sprintf("⏭ Step %d: %s (skipped — already done)", stepNum, step.message))
			continue
		}

		f.setFixJobStatus(job, step.status, stepNum)
		job.AppendOutput(fmt.Sprintf("▶ Step %d: %s", stepNum, step.message))
		f.persistFixState(job, repoID)

		err := job.runStep(stepNum, step)
		if errors.Is(err, errNothingChanged) {
			f.completeJob(job, repoID, len(steps)+1, fmt.Sprintf("✅ Fix ended: %v", err))
			return
		}
		if err != nil {
			f.failJob(job, repoID, stepNum, err)
			return
		}
	}
	f.completeJob(job, repoID, len(steps)+1, "✅ Fix complete")
}

// completeJob ends a job that did not fail, with a last line of output.
func (f *Fixer) completeJob(job *FixJob, repoID string, step int, line string) {
	f.setFixJobStatus(job, FixDone, step)
	job.AppendOutput(line)
	f.persistFixState(job, repoID)
	f.emitFixCompleteEvent(job, repoID)
}

// persistFixState saves the current job state to disk. A job that waits for the
// run before it is not saved: the saved state is still that run's.
func (f *Fixer) persistFixState(job *FixJob, repoID string) {
	job.mu.Lock()
	if job.waiting {
		job.mu.Unlock()
		return
	}
	state := &FixJobState{
		RepoID:       repoID,
		RepoPath:     job.repoPath,
		Status:       job.status,
		Step:         job.step,
		Output:       make([]string, len(job.output)),
		PRURL:        job.prURL,
		Error:        job.err,
		VerifyDelta:  job.verifDelta,
		StartedAt:    job.startedAt,
		UpdatedAt:    time.Now(),
		WorktreePath: job.worktree,
		BranchName:   job.branchName,
		CVEs:         job.cves,
		AgentCLI:     string(job.agentCLI),
		JobID:        job.jobID,
		OutputBefore: job.outputBefore,
	}
	copy(state.Output, job.output)
	job.mu.Unlock()

	if err := f.store.SaveFixState(state); err != nil {
		f.log("failed to persist fix state for %s: %v", repoID, err)
	}
}

// setFixJobStatus updates the status and step of an active job.
func (f *Fixer) setFixJobStatus(job *FixJob, status FixStatus, step int) {
	job.mu.Lock()
	job.status = status
	job.step = step
	job.mu.Unlock()
}

// failJob records an error on the job and persists the failed state.
func (f *Fixer) failJob(job *FixJob, repoID string, step int, err error) {
	if f.work.Context().Err() != nil {
		err = fmt.Errorf("%w: %w", errRestarting, err)
	}
	if job.host != nil {
		err = job.host.Explain(err)
	}
	job.mu.Lock()
	job.status = FixFailed
	job.err = err.Error()
	wt := job.worktree
	job.mu.Unlock()

	job.AppendOutput(fmt.Sprintf("❌ Failed at step %d: %s", step, err.Error()))
	if wt != "" {
		job.AppendOutput(fmt.Sprintf("📂 Worktree preserved at: %s", wt))
		job.AppendOutput("You can inspect or manually fix issues there, then use 'Resume' to continue.")
	}
	f.persistFixState(job, repoID)
	if job.host == nil { // a background job has it in its output already
		f.log("fix failed for %s at step %d: %v", repoID, step, err)
	}
	f.emitFixFailedEvent(repoID, err.Error())
}

// cleanupWorktree removes a worktree created by the fix workflow, logging any
// errors. Any other path is left alone.
func (f *Fixer) cleanupWorktree(repoPath, worktreePath string) {
	if worktreePath == "" {
		return
	}
	if err := removeFixWorktree(context.Background(), repoPath, worktreePath); err != nil {
		f.log("worktree cleanup failed: %v", err)
	}
}
