package security

import (
	"context"
	"fmt"
	"sync"
	"time"

	"udit.ca/arcanum/internal/agentcli"
)

type FixJob struct {
	mu         sync.Mutex
	status     FixStatus
	step       int
	output     []string
	cancel     context.CancelFunc
	prURL      string
	repoPath   string
	worktree   string
	branchName string
	cves       []Vulnerability
	startedAt  time.Time
	err        string
	verifDelta *VerifyDelta // populated after verification scan
	agentCLI   agentcli.CLI // CLI that ran the fix step; empty until it runs

	// ended is closed when the job's run is over, which can be a few seconds
	// after its status says so: a cancelled command is given time to stop.
	ended chan struct{}
	// after is the ended of the job this one replaced, nil if there was none.
	after <-chan struct{}
	// discarding marks the job that holds the slot while the last fix is
	// cleared. It is not a fix: nothing of it is saved.
	discarding bool
	// refused is why such a job discarded nothing, empty if it did.
	refused string
	// restarts marks a job that discards the last fix before it starts.
	restarts bool
	// waiting is set until the job's run takes over the repository's worktree
	// and saved state. Until then both are of the run before it, and nothing of
	// the job is saved.
	waiting bool

	// baseBranch is the branch that the fix started from, and that its pull
	// request is for.
	baseBranch string
	// host is the background job that the fix runs in, nil if it runs in the
	// daemon. jobID is that of such a job, also for a saved fix.
	host  *FixHost
	jobID string
	// outputBefore is how much of output is of the runs that a resume goes on
	// from.
	outputBefore int
}

// VerifyDelta holds the before/after CVE counts from a post-fix verification scan.
type VerifyDelta struct {
	Before    int `json:"before"`
	After     int `json:"after"`
	Fixed     int `json:"fixed"`
	Remaining int `json:"remaining"`
}

// FixStepUpdate describes a step transition during a fix workflow.
type FixStepUpdate struct {
	Step    int    `json:"step"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// GetStatus returns the FixStatus of the job.
func (j *FixJob) GetStatus() FixStatus {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.status
}

// GetStep returns the current step number.
func (j *FixJob) GetStep() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.step
}

// GetError returns the error message, if any.
func (j *FixJob) GetError() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.err
}

func (j *FixJob) refuse(reason string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.refused = reason
}

func (j *FixJob) refusal() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.refused
}

func (j *FixJob) setBaseBranch(branch string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.baseBranch = branch
}

func (j *FixJob) getBaseBranch() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.baseBranch
}

// GetPRURL returns the pull request URL, if created.
func (j *FixJob) GetPRURL() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.prURL
}

// GetStartedAt returns when the job was started.
func (j *FixJob) GetStartedAt() time.Time {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.startedAt
}

// GetWorktreePath returns the worktree path, if set.
func (j *FixJob) GetWorktreePath() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.worktree
}

// clearWorktree forgets the worktree path.
func (j *FixJob) clearWorktree() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.worktree = ""
}

// isDiscarding reports whether the job only holds the slot while the last fix
// is cleared.
func (j *FixJob) isDiscarding() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.discarding
}

// takeRecord ends the job's wait: from now on it is saved.
func (j *FixJob) takeRecord() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.waiting = false
}

// takeRecordIfWanted is takeRecord for a job that was not cancelled, and whose
// run was not stopped. It reports false, and leaves the job waiting, otherwise.
// A cancelled job has failed a moment before its context ends.
func (j *FixJob) takeRecordIfWanted(ctx context.Context) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if ctx.Err() != nil || j.status == FixFailed {
		return false
	}
	j.waiting = false
	return true
}

// startOver makes a job that was to resume one that starts from the first step:
// it forgets the worktree and the output of the run before it.
func (j *FixJob) startOver() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.worktree, j.branchName = "", ""
	j.step = 1
	j.output = []string{}
	j.outputBefore = 0
}

// GetBranchName returns the fix branch name, if set.
func (j *FixJob) GetBranchName() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.branchName
}

// IsDone reports whether the fix has reached a terminal state.
func (j *FixJob) IsDone() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.status == FixDone || j.status == FixFailed
}

// GetJobID returns the id of the background job that runs the fix, or ran it,
// empty for a fix that ran in the daemon.
func (j *FixJob) GetJobID() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.jobID
}

// outputLine is a line of output with the time in front.
func outputLine(line string) string {
	return fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), line)
}

// AppendOutput adds a timestamped line of output to the job's output buffer, and
// to the output of the background job if there is one.
func (j *FixJob) AppendOutput(line string) {
	line = outputLine(line)
	j.mu.Lock()
	defer j.mu.Unlock()
	j.output = append(j.output, line)
	if j.host != nil {
		_, _ = fmt.Fprintln(j.host.Out, line)
	}
}

// GetOutputSince returns output lines from the given index onward.
func (j *FixJob) GetOutputSince(since int) []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	if since >= len(j.output) {
		return nil
	}
	result := make([]string, len(j.output)-since)
	copy(result, j.output[since:])
	return result
}

// OutputLen returns the current number of output lines.
func (j *FixJob) OutputLen() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.output)
}

// ToUpdate converts the internal job state to a public FixStepUpdate.
func (j *FixJob) ToUpdate() FixStepUpdate {
	j.mu.Lock()
	defer j.mu.Unlock()
	msg := stepMessage(j.status)
	if j.err != "" {
		msg = j.err
	}
	return FixStepUpdate{
		Step:    j.step,
		Status:  string(j.status),
		Message: msg,
	}
}

// fixJobFromState reconstructs a FixJob from persisted state.
func fixJobFromState(state *FixJobState) *FixJob {
	return &FixJob{
		status:     state.Status,
		step:       state.Step,
		output:     state.Output,
		prURL:      state.PRURL,
		err:        state.Error,
		verifDelta: state.VerifyDelta,
		startedAt:  state.StartedAt,
		repoPath:   state.RepoPath,
		worktree:   state.WorktreePath,
		branchName: state.BranchName,
		cves:       state.CVEs,
		agentCLI:   agentcli.CLI(state.AgentCLI),
		jobID:      state.JobID,
	}
}

// setAgentCLI records which agent CLI produced this job's changes so later
// steps (commit trailer, PR body) credit the right tool.
func (j *FixJob) setAgentCLI(cli agentcli.CLI) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.agentCLI = cli
}

// agentCLIOrDefault returns the recorded agent CLI, or the default when the
// agent step did not run in this process (e.g. a resumed job).
func (j *FixJob) agentCLIOrDefault() agentcli.CLI {
	j.mu.Lock()
	defer j.mu.Unlock()
	return agentcli.Normalize(string(j.agentCLI))
}

// stepMessage maps a FixStatus to a human-readable description.
func stepMessage(s FixStatus) string {
	switch s {
	case FixIdle:
		return "Idle"
	case FixCreatingWorktree:
		return stepCreatingGitWorktreeMessage
	case FixAnalyzing:
		return "Analyzing vulnerabilities"
	case FixFixing:
		return "Applying fixes"
	case FixCommitting:
		return "Committing changes"
	case FixVerifying:
		return stepVerifyingFixesMessage
	case FixCreatingPR:
		return stepCreatingPRMessage
	case FixDone:
		return "Fix complete"
	case FixFailed:
		return "Fix failed"
	case FixClearing:
		return "Clearing the last fix"
	default:
		return string(s)
	}
}
