package security

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"udit.ca/arcanum/internal/agentcli"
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
// one, which is not long: every command of a cancelled run is stopped.
func (f *Fixer) startRun(job *FixJob, repoID, label string, run func(context.Context)) {
	// Create cancellable context BEFORE spawning the goroutine so SSE clients
	// always find the already-registered job immediately.
	ctx, cancel := context.WithCancel(context.Background())
	job.mu.Lock()
	job.cancel = cancel
	job.mu.Unlock()

	go func() {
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
		run(ctx)
	}()
}

// ResumeFixAsync resumes a previously failed fix from the step that failed.
// It reads the persisted state to recover worktree path, branch name, and CVEs.
// If no resumable state exists, it falls back to FixAsync (fresh start).
func (f *Fixer) ResumeFixAsync(
	repoID, repoPath, branch string,
	cves []Vulnerability,
) {
	state, err := f.store.GetFixState(repoID)
	if err != nil || state == nil || state.Status != FixFailed {
		// No resumable state — start fresh.
		f.FixAsync(repoID, repoPath, branch, cves)
		return
	}

	// Use persisted worktree/branch if available.
	worktreePath := state.WorktreePath
	branchName := state.BranchName
	savedCVEs := state.CVEs

	if worktreePath == "" || branchName == "" {
		// State doesn't have resume info — start fresh.
		f.FixAsync(repoID, repoPath, branch, cves)
		return
	}

	// Check worktree still exists on disk.
	_, statErr := os.Stat(worktreePath)
	if os.IsNotExist(statErr) {
		f.log("resume: worktree %s no longer exists, starting fresh", worktreePath)
		f.FixAsync(repoID, repoPath, branch, cves)
		return
	}

	// Use saved CVEs if the caller didn't provide new ones.
	if len(cves) == 0 && len(savedCVEs) > 0 {
		cves = savedCVEs
	}

	// Later steps commit whatever is at the path, so it must still be ours.
	if !f.ownsResumeWorktree(repoPath, worktreePath) {
		state.WorktreePath = ""
		if err := f.store.SaveFixState(state); err != nil {
			f.log("resume: clearing saved worktree for %s: %v", repoID, err)
		}
		f.FixAsync(repoID, repoPath, branch, cves)
		return
	}

	// Determine which step to resume from (the one that failed).
	resumeStep := state.Step
	if resumeStep < 1 {
		resumeStep = 1
	}

	job, ok := f.claimFixSlot(repoID, "skipping resume")
	if !ok {
		return
	}

	job.mu.Lock()
	job.repoPath = repoPath
	job.worktree = worktreePath
	job.branchName = branchName
	job.cves = cves
	job.agentCLI = agentcli.CLI(state.AgentCLI)
	// Restore previous output so the user sees the full history.
	job.output = append(state.Output, fmt.Sprintf("[%s] ▶ Resuming from step %d", time.Now().Format("15:04:05"), resumeStep))
	job.mu.Unlock()

	f.startRun(job, repoID, "security fix resume", func(ctx context.Context) {
		f.fixResume(ctx, job, fixResumeParams{
			repoID:       repoID,
			repoPath:     repoPath,
			branch:       branch,
			worktreePath: worktreePath,
			branchName:   branchName,
			cves:         cves,
			resumeStep:   resumeStep,
		})
	})
}

// ownsResumeWorktree reports whether a saved worktree path is still a fix
// worktree of the repository.
func (f *Fixer) ownsResumeWorktree(repoPath, worktreePath string) bool {
	owned, err := isFixWorktree(context.Background(), repoPath, worktreePath)
	if err != nil {
		f.log("resume: cannot verify worktree %s, starting fresh: %v", worktreePath, err)
		return false
	}
	if !owned {
		f.log("resume: %s is %v, starting fresh", worktreePath, errForeignWorktree)
	}
	return owned
}

// fixResumeParams bundles the repository coordinates and workflow inputs for a
// resumed fix run, keeping fixResume's signature within parameter limits.
type fixResumeParams struct {
	repoID       string
	repoPath     string
	branch       string
	worktreePath string
	branchName   string
	cves         []Vulnerability
	resumeStep   int
}

// fixResume executes the fix workflow starting from params.resumeStep (1-based).
func (f *Fixer) fixResume(ctx context.Context, job *FixJob, params fixResumeParams) {
	repoID := params.repoID
	repoPath := params.repoPath
	branch := params.branch
	worktreePath := params.worktreePath
	branchName := params.branchName
	cves := params.cves
	defer f.scheduleActiveJobCleanup(repoID, job)

	onOutput := func(line string) {
		job.AppendOutput(line)
	}

	defer f.cleanupWorktreeOnSuccess(job, repoPath, worktreePath)
	// The worktree of the failed run is worked in again, so it is locked
	// again. A resume from the first step replaces the worktree and its lock.
	defer f.releaseWorktree(worktreePath)
	if err := lockFixWorktree(ctx, repoPath, worktreePath); err != nil {
		f.log("resume: %v", err)
	}

	steps := f.buildFixSteps(ctx, job, fixStepInputs{
		repoID:       repoID,
		repoPath:     repoPath,
		branch:       branch,
		worktreePath: worktreePath,
		branchName:   branchName,
		cves:         cves,
	}, onOutput)

	f.executeStepsFrom(job, repoID, steps, params.resumeStep)
}

// claimFixSlot atomically checks for an in-progress fix for repoID and, if none,
// reserves the slot by creating and registering a new FixJob. It returns the job
// and true on success, or nil and false if a fix is already running.
func (f *Fixer) claimFixSlot(repoID, skipReason string) (*FixJob, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var after <-chan struct{}
	if existing, running := f.active[repoID]; running {
		st := existing.GetStatus()
		if st != FixFailed && st != FixDone {
			f.log("fix already running for %s, %s", repoID, skipReason)
			return nil, false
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
			// Mark skipped steps as complete.
			f.setFixJobStatus(job, step.status, stepNum)
			job.AppendOutput(fmt.Sprintf("⏭ Step %d: %s (skipped — already done)", stepNum, step.message))
			f.persistFixState(job, repoID)
			continue
		}

		f.setFixJobStatus(job, step.status, stepNum)
		job.AppendOutput(fmt.Sprintf("▶ Step %d: %s", stepNum, step.message))
		f.persistFixState(job, repoID)

		if step.fn == nil {
			continue
		}
		if err := step.fn(); err != nil {
			f.failJob(job, repoID, stepNum, err)
			return
		}
	}

	f.setFixJobStatus(job, FixDone, len(steps)+1)
	job.AppendOutput("✅ Fix complete")
	f.persistFixState(job, repoID)
	f.emitFixCompleteEvent(job, repoID)
}

// persistFixState saves the current job state to disk.
func (f *Fixer) persistFixState(job *FixJob, repoID string) {
	job.mu.Lock()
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
	f.log("fix failed for %s at step %d: %v", repoID, step, err)
	f.emitFixFailedEvent(repoID, err.Error())
}

// CleanupWorktree is the exported wrapper for removing a git worktree.
func (f *Fixer) CleanupWorktree(repoPath, worktreePath string) {
	f.cleanupWorktree(repoPath, worktreePath)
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
