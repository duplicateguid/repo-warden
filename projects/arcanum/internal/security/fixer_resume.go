package security

import (
	"context"
	"fmt"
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
