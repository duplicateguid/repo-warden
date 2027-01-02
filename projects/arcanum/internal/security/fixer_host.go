package security

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"udit.ca/arcanum/internal/agentcli"
)

var (
	// ErrFixCancelled is why a fix ended that the user cancelled.
	ErrFixCancelled = errors.New("cancelled by user")
	// ErrFixInterrupted is why a fix ended whose process was stopped, or
	// vanished, although nobody asked for that.
	ErrFixInterrupted = errors.New("interrupted before it finished")

	// errNothingChanged ends a fix early that has nothing to push. It has not
	// failed.
	errNothingChanged = errors.New("nothing was changed")
)

// FixMode says what a fix does with the last one of its repository.
type FixMode string

const (
	// FixStart starts from the first step.
	FixStart FixMode = "start"
	// FixResume goes on at the step that failed, or starts from the first if
	// there is nothing to resume.
	FixResume FixMode = "resume"
	// FixRestart discards the last fix and starts from the first step.
	FixRestart FixMode = "restart"
)

// FixRequest is what a background job needs to know to run a fix.
type FixRequest struct {
	Mode FixMode `json:"mode"`
	// Branch is the one that the pull request is for.
	Branch string          `json:"branch"`
	CVEs   []Vulnerability `json:"cves"`
}

// Validate fails for a request that no fix can be run for.
func (r FixRequest) Validate() error {
	if r.Branch == "" {
		return errors.New("a fix needs a branch to be for")
	}
	switch r.Mode {
	case FixStart, FixResume, FixRestart:
		return nil
	}
	return fmt.Errorf("no such way to start a fix: %q", r.Mode)
}

// FixHost is the background job that a fix runs in.
type FixHost struct {
	JobID string
	// Out gets each line of output as it comes. The saved fix has the output only
	// as of its last step.
	Out io.Writer
	// Commands is told of the programs that the fix starts.
	Commands CommandHost
	// Step runs a step of the fix, by its number and its name, and records it.
	Step func(number int, name string, do func() error) error
	// Explain returns why the fix has failed, given the error that it failed with,
	// which for one that was stopped says only what was stopped.
	Explain func(err error) error
}

// RunFix runs a fix in this process, for the job that host is, and returns once
// it has ended: with the address of its pull request, if it made one, and the
// error that it failed with. It saves the fix as FixAsync does, and publishes
// nothing. The caller sees to it that no other fix of the repository runs.
func (f *Fixer) RunFix(ctx context.Context, repoID, repoPath string, req FixRequest, host FixHost) (string, error) {
	ctx = withCommandHost(ctx, host.Commands)
	job := &FixJob{
		status:    FixCreatingWorktree,
		step:      1,
		output:    []string{},
		startedAt: time.Now(),
		repoPath:  repoPath,
		host:      &host,
		jobID:     host.JobID,
	}
	var last *FixJobState
	switch req.Mode {
	case FixStart:
	case FixResume:
		last = f.resumableState(repoID)
	case FixRestart:
		f.discardLastFix(repoID)
	}
	if last == nil {
		f.fix(ctx, job, repoID, repoPath, req.Branch, req.CVEs)
	} else {
		params := resumeParams(last, repoID, repoPath, req.Branch, req.CVEs)
		job.goOnFrom(last, params)
		// Before anything is printed: who follows the output has to know by then
		// what came before it.
		f.persistFixState(job, repoID)
		job.AppendOutput(resumingLine(params.resumeStep))
		f.resumeOrStartFresh(ctx, job, params)
	}
	if job.GetStatus() == FixFailed {
		return job.GetPRURL(), errors.New(job.GetError())
	}
	return job.GetPRURL(), nil
}

// resumeParams are the parameters of a run that goes on from a saved fix. The
// CVEs are those of the saved one if none are given.
func resumeParams(state *FixJobState, repoID, repoPath, branch string, cves []Vulnerability) fixResumeParams {
	if len(cves) == 0 {
		cves = state.CVEs
	}
	return fixResumeParams{
		repoID:       repoID,
		repoPath:     repoPath,
		branch:       branch,
		worktreePath: state.WorktreePath,
		branchName:   state.BranchName,
		cves:         cves,
		// The step that failed.
		resumeStep: max(state.Step, 1),
	}
}

func resumingLine(step int) string { return fmt.Sprintf("▶ Resuming from step %d", step) }

// goOnFrom gives the job what the saved fix that it resumes had, its output
// included, so that the user sees the full history.
func (j *FixJob) goOnFrom(state *FixJobState, params fixResumeParams) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.repoPath = params.repoPath
	j.worktree = params.worktreePath
	j.branchName = params.branchName
	j.cves = params.cves
	j.agentCLI = agentcli.CLI(state.AgentCLI)
	// Whatever reads or saves the job before its run gets to that step, such as
	// a cancellation during the ownership check, must say where to resume.
	// Saved at step 1, the next resume would replace the worktree.
	j.step = params.resumeStep
	j.output = append(j.output, state.Output...)
	j.outputBefore = len(j.output)
}

// runStep does one step, as a step of the background job if there is one. A step
// that ends the fix because nothing was changed has not failed there either.
func (j *FixJob) runStep(number int, step fixStep) error {
	do := step.fn
	if do == nil {
		do = func() error { return nil }
	}
	if j.host == nil {
		return do()
	}
	var early error
	err := j.host.Step(number, step.message, func() error {
		err := do()
		if errors.Is(err, errNothingChanged) {
			early = err
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	return early
}
