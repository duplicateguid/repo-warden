package security

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"udit.ca/arcanum/internal/agentcli"
)

// ResumeFixAsync resumes a previously failed fix from the step that failed.
// It reads the persisted state to recover worktree path, branch name, and CVEs.
// If no resumable state exists, it falls back to FixAsync (fresh start).
func (f *Fixer) ResumeFixAsync(
	repoID, repoPath, branch string,
	cves []Vulnerability,
) {
	state := f.resumableState(repoID)
	if state == nil {
		f.FixAsync(repoID, repoPath, branch, cves)
		return
	}
	// Use saved CVEs if the caller didn't provide new ones.
	if len(cves) == 0 {
		cves = state.CVEs
	}
	params := fixResumeParams{
		repoID:       repoID,
		repoPath:     repoPath,
		branch:       branch,
		worktreePath: state.WorktreePath,
		branchName:   state.BranchName,
		cves:         cves,
		// The step that failed.
		resumeStep: max(state.Step, 1),
	}

	job, ok := f.claimFixSlot(repoID, "skipping resume")
	if !ok {
		return
	}

	job.mu.Lock()
	job.repoPath = repoPath
	job.worktree = params.worktreePath
	job.branchName = params.branchName
	job.cves = cves
	job.agentCLI = agentcli.CLI(state.AgentCLI)
	// Whatever reads or saves the job before its run gets to that step, such as
	// a cancellation during the ownership check, must say where to resume.
	// Saved at step 1, the next resume would replace the worktree.
	job.step = params.resumeStep
	// Restore previous output so the user sees the full history.
	job.output = append(state.Output, fmt.Sprintf("[%s] ▶ Resuming from step %d", time.Now().Format("15:04:05"), params.resumeStep))
	job.mu.Unlock()

	f.startRun(job, repoID, "security fix resume", func(ctx context.Context) {
		f.resumeOrStartFresh(ctx, job, params)
	})
}

// resumableState returns the saved state of a failed fix whose worktree is
// still there, or nil when there is nothing to resume.
func (f *Fixer) resumableState(repoID string) *FixJobState {
	state, err := f.store.GetFixState(repoID)
	if err != nil || state == nil || state.Status != FixFailed {
		return nil
	}
	if state.WorktreePath == "" || state.BranchName == "" {
		return nil
	}
	if _, err := os.Stat(state.WorktreePath); os.IsNotExist(err) {
		f.log("resume: worktree %s no longer exists, starting fresh", state.WorktreePath)
		return nil
	}
	return state
}

// resumeOrStartFresh resumes in the saved worktree if it is still a fix
// worktree of the repository: later steps commit whatever is at the path. If it
// is somebody else's by now, the fix starts from its first step, which leaves
// the path alone.
//
// When git cannot say which, the resume fails at the step it was to start with
// and keeps the path, so that it can be tried again. A fresh start would remove
// the worktree, and with it what the agent did not commit.
func (f *Fixer) resumeOrStartFresh(ctx context.Context, job *FixJob, params fixResumeParams) {
	// The run this one waited for may have removed the worktree since it was
	// read: there is nothing to resume then.
	if _, err := os.Lstat(params.worktreePath); errors.Is(err, fs.ErrNotExist) {
		job.startOver()
		f.fix(ctx, job, params.repoID, params.repoPath, params.branch, params.cves)
		return
	}
	owned, err := f.ownsResumeWorktree(ctx, params.repoPath, params.worktreePath)
	switch {
	case err != nil:
		defer f.scheduleActiveJobCleanup(params.repoID, job)
		f.failJob(job, params.repoID, params.resumeStep, err)
	case !owned:
		job.startOver()
		f.fix(ctx, job, params.repoID, params.repoPath, params.branch, params.cves)
	default:
		f.fixResume(ctx, job, params)
	}
}

// ownsResumeWorktree reports whether a saved worktree path is still a fix
// worktree of the repository. The error is that git did not say.
func (f *Fixer) ownsResumeWorktree(ctx context.Context, repoPath, worktreePath string) (bool, error) {
	owned, err := isFixWorktree(ctx, repoPath, worktreePath)
	if err != nil {
		return false, fmt.Errorf("cannot tell whether %s is still the worktree of this fix: %w", worktreePath, err)
	}
	if !owned {
		f.log("resume: %s is %v, starting fresh", worktreePath, errForeignWorktree)
	}
	return owned, nil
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
