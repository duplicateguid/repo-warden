package security

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/notification"

	"udit.ca/arcanum/internal/shellenv"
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
}

// FixAgent names the AI CLI, and the model it should use, for a fix run.
type FixAgent struct {
	CLI   agentcli.CLI
	Model string
}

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

// fixStep represents a single step in the fix workflow.
type fixStep struct {
	status  FixStatus
	message string
	fn      func() error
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
	}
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
	f.mu.Lock()
	job := f.active[repoID]
	f.mu.Unlock()
	if job != nil {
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
	f.mu.Lock()
	job, ok := f.active[repoID]
	f.mu.Unlock()

	if ok && job.cancel != nil {
		job.cancel()
		job.mu.Lock()
		if job.status != FixDone && job.status != FixFailed {
			job.status = FixFailed
			job.err = "cancelled by user"
		}
		job.mu.Unlock()
		job.AppendOutput("⛔ Fix cancelled by user")
		f.persistFixState(job, repoID)
		return true
	}
	return false
}

// RecoverStaleFixes marks any persisted in-progress fix states as failed
// (they were interrupted by a service restart). Their worktrees are kept so the
// user can resume.
func (f *Fixer) RecoverStaleFixes() {
	states, err := f.store.ListFixStates()
	if err != nil {
		f.log("RecoverStaleFixes: listing fix states: %v", err)
		return
	}

	terminalStatuses := map[FixStatus]bool{
		FixDone:   true,
		FixFailed: true,
		FixIdle:   true,
	}

	for _, state := range states {
		if terminalStatuses[state.Status] {
			continue
		}

		f.log("RecoverStaleFixes: marking stale fix %s (status=%s) as failed", state.RepoID, state.Status)
		state.Status = FixFailed
		state.Error = "interrupted by service restart"
		state.UpdatedAt = time.Now()
		if err := f.store.SaveFixState(state); err != nil {
			f.log("RecoverStaleFixes: failed to persist recovered state for %s: %v", state.RepoID, err)
		}
		// Don't clean up worktrees — leave them so the user can resume. The
		// interrupted run could not remove its lock, though.
		f.releaseWorktree(state.WorktreePath)
	}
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

// AppendOutput adds a timestamped line of output to the job's output buffer.
func (j *FixJob) AppendOutput(line string) {
	ts := time.Now().Format("15:04:05")
	j.mu.Lock()
	defer j.mu.Unlock()
	j.output = append(j.output, fmt.Sprintf("[%s] %s", ts, line))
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

	// Create cancellable context BEFORE spawning the goroutine so SSE clients
	// always find the already-registered job immediately.
	ctx, cancel := context.WithCancel(context.Background())
	job.mu.Lock()
	job.cancel = cancel
	job.mu.Unlock()

	go func() {
		defer cancel()
		defer func() {
			if r := recover(); r != nil {
				f.log("PANIC in security fix for %s: %v\n%s", repoID, r, debug.Stack())
				f.failJob(job, repoID, job.GetStep(), fmt.Errorf("internal error (panic): %v", r))
			}
		}()
		f.fix(ctx, job, repoID, repoPath, branch, cves)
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

	ctx, cancel := context.WithCancel(context.Background())
	job.mu.Lock()
	job.cancel = cancel
	job.repoPath = repoPath
	job.worktree = worktreePath
	job.branchName = branchName
	job.cves = cves
	job.agentCLI = agentcli.CLI(state.AgentCLI)
	// Restore previous output so the user sees the full history.
	job.output = append(state.Output, fmt.Sprintf("[%s] ▶ Resuming from step %d", time.Now().Format("15:04:05"), resumeStep))
	job.mu.Unlock()

	go func() {
		defer cancel()
		defer func() {
			if r := recover(); r != nil {
				f.log("PANIC in security fix resume for %s: %v\n%s", repoID, r, debug.Stack())
				f.failJob(job, repoID, job.GetStep(), fmt.Errorf("internal error (panic): %v", r))
			}
		}()
		f.fixResume(ctx, job, fixResumeParams{
			repoID:       repoID,
			repoPath:     repoPath,
			branch:       branch,
			worktreePath: worktreePath,
			branchName:   branchName,
			cves:         cves,
			resumeStep:   resumeStep,
		})
	}()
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
	if existing, running := f.active[repoID]; running {
		st := existing.GetStatus()
		if st != FixFailed && st != FixDone {
			f.log("fix already running for %s, %s", repoID, skipReason)
			return nil, false
		}
		// Allow re-trigger for failed/done jobs.
		delete(f.active, repoID)
	}
	job := &FixJob{
		status:    FixCreatingWorktree,
		step:      1,
		output:    []string{},
		startedAt: time.Now(),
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

// --- Step implementations ---

func (f *Fixer) stepCreateWorktree(ctx context.Context, repoPath, worktreePath, branchName string) error {
	// Remove the worktree of a previously failed attempt, if there is one.
	if _, err := os.Lstat(worktreePath); !os.IsNotExist(err) {
		if err := removeFixWorktree(ctx, repoPath, worktreePath); err != nil {
			return fmt.Errorf("clearing previous worktree: %w", err)
		}
	}

	// Prune stale worktree references so git doesn't think the path is still registered.
	_, _ = runCommand(ctx, repoPath, "git worktree prune", 30*time.Second)

	// Delete the local branch if it exists from a previous attempt (ignore errors).
	_, _ = runCommand(ctx, repoPath, fmt.Sprintf("git branch -D %s", shellQuote(branchName)), 30*time.Second)

	cmd := fmt.Sprintf("git worktree add %s -b %s", shellQuote(worktreePath), shellQuote(branchName))
	out, err := runCommand(ctx, repoPath, cmd, 2*time.Minute)
	if err != nil {
		return fmt.Errorf("git worktree add failed: %s (%w)", out, err)
	}
	// Locked before the agent starts, and unlocked when the run ends.
	return lockFixWorktree(ctx, repoPath, worktreePath)
}

// releaseWorktree removes the lock of a fix run that has ended, however it
// ended, so that a failed run's worktree can be cleaned up by the user. The
// run's context may be cancelled by then, so it is not used.
func (f *Fixer) releaseWorktree(worktreePath string) {
	if worktreePath == "" {
		return
	}
	if err := unlockFixWorktree(context.Background(), worktreePath); err != nil {
		f.log("worktree unlock failed: %v", err)
	}
}

func (f *Fixer) stepInvokeAgent(
	ctx context.Context,
	job *FixJob,
	worktreePath, repoPath, branch string,
	cves []Vulnerability,
	onOutput func(string),
) error {
	prompt := buildFixPrompt(repoPath, branch, cves)
	agent := f.fixAgent()
	job.setAgentCLI(agent.CLI)
	onOutput(fmt.Sprintf("🤖 Using %s (model: %s)", agent.CLI.Label(), agent.Model))
	return streamAgent(ctx, worktreePath, prompt, agent, onOutput)
}

func (f *Fixer) stepCommitAndPush(ctx context.Context, job *FixJob, worktreePath, branchName string, cves []Vulnerability) error {
	cli := job.agentCLIOrDefault()

	// Check for uncommitted changes (the agent runs with every tool approved and may have already committed).
	statusOut, err := runCommand(ctx, worktreePath, "git status --porcelain", 30*time.Second)
	if err != nil {
		return fmt.Errorf("checking for changes: %w", err)
	}

	hasUncommitted := strings.TrimSpace(statusOut) != ""

	if hasUncommitted {
		// Stage and commit remaining changes.
		if out, err := runCommand(ctx, worktreePath, "git add -A", 1*time.Minute); err != nil {
			return fmt.Errorf("git add failed: %s (%w)", out, err)
		}

		msg := buildCommitMessage(cves, cli)
		commitCmd := fmt.Sprintf("git commit -m %s", shellQuote(msg))
		if out, err := runCommand(ctx, worktreePath, commitCmd, 2*time.Minute); err != nil {
			return fmt.Errorf("git commit failed: %s (%w)", out, err)
		}
	}

	// Check if there are any commits to push (the agent may have committed already).
	logOut, err := runCommand(ctx, worktreePath,
		fmt.Sprintf("git log --oneline origin/%s..HEAD 2>/dev/null || git log --oneline HEAD -5", shellQuote(branchName)),
		30*time.Second)
	if err != nil || strings.TrimSpace(logOut) == "" {
		if !hasUncommitted {
			return fmt.Errorf("no changes were made by %s — nothing to commit or push", cli.Label())
		}
	}

	// Push — use --force-with-lease in case a previous attempt already pushed this branch.
	pushCmd := fmt.Sprintf("git push --force-with-lease -u origin %s", shellQuote(branchName))
	if out, err := runCommand(ctx, worktreePath, pushCmd, 5*time.Minute); err != nil {
		return fmt.Errorf("git push failed: %s (%w)", out, err)
	}

	return nil
}

// stepVerifyFixes re-runs the same scan pipeline the scanner uses (rebuild
// SBOMs, clear stale SARIF, scan, merge every SARIF report) so the before/after
// delta reflects the fix rather than stale pre-fix artifacts. SBOMs are always
// rebuilt for golem repos — the fix step just changed dependency versions, so
// this is exactly the "there were updates" case the scanner's Rebuild flag
// covers, and gating on SBOM presence would silently reuse the stale ones.
//
// Verification never fails the pipeline, but it is only recorded when it is
// conclusive: if the scan or the parse errored and produced no findings at all,
// the delta is left unset and the step says so, because "no findings" from a
// broken scan is not evidence that the CVEs were fixed.
func (f *Fixer) stepVerifyFixes(ctx context.Context, job *FixJob, repoID, worktreePath string, beforeCount int, onOutput func(string)) error {
	onOutput("Running verification scan on worktree...")

	if HasGolem(worktreePath) {
		onOutput("Rebuilding SBOMs before verification...")
		if warning := f.scanner.runBuild(ctx, repoID, worktreePath); warning != "" {
			onOutput("⚠ " + warning)
		}
		if ctx.Err() != nil {
			return fmt.Errorf("verification cancelled during build")
		}
	}

	// Always clear the SARIF directory before scanning so a stale pre-fix
	// report can never be re-parsed as if it were fresh, matching the scanner.
	// If it could not be cleared, SARIF parsing is skipped and the fresh scan
	// stdout is parsed instead.
	sarifTrusted := f.scanner.clearSARIFDir(worktreePath)
	if !sarifTrusted {
		onOutput("⚠ Stale SARIF reports could not be removed — verifying from scan output only")
	}

	scanOut, scanErr := runCommand(ctx, worktreePath, scanCommand, scanTimeout)
	if ctx.Err() != nil {
		return fmt.Errorf("verification cancelled")
	}

	// Reuse the scanner's parsing pipeline: SARIF files (merged via
	// FindSARIFFiles/ParseSARIFFiles) preferred, stdout as fallback.
	vulns, parseErr := f.scanner.parseResults(worktreePath, scanOut, sarifTrusted)
	if parseErr != nil {
		onOutput(fmt.Sprintf("Note: verification parse had errors: %v", parseErr))
	}

	// Verification is informational — don't fail the pipeline on scan errors.
	if scanErr != nil {
		onOutput(fmt.Sprintf("Note: verification scan had errors: %v", scanErr))
	}

	// Only a successful scan proves a zero count. An errored scan that yielded
	// nothing is inconclusive, not clean.
	if cause := inconclusiveVerification(scanErr, parseErr, len(vulns)); cause != nil {
		onOutput(fmt.Sprintf(
			"⚠ Verification inconclusive: the scan produced no findings but failed (%v) — "+
				"the fixes could not be verified", cause))
		return nil
	}

	delta := computeVerifyDelta(beforeCount, len(vulns))
	job.mu.Lock()
	job.verifDelta = delta
	job.mu.Unlock()

	reportVerifyDelta(onOutput, delta)
	return nil
}

// inconclusiveVerification returns the error that makes a verification scan
// inconclusive, or nil when the result can be trusted. A zero vulnerability
// count only means "everything is fixed" when nothing went wrong: a failed scan
// or a failed parse yields the same empty slice, so treating it as zero would
// report a clean bill of health that was never measured.
func inconclusiveVerification(scanErr, parseErr error, found int) error {
	if found > 0 {
		return nil
	}
	if scanErr != nil {
		return scanErr
	}
	return parseErr
}

// computeVerifyDelta builds a VerifyDelta from the before/after vulnerability counts.
func computeVerifyDelta(before, after int) *VerifyDelta {
	fixed := before - after
	if fixed < 0 {
		fixed = 0
	}
	return &VerifyDelta{Before: before, After: after, Fixed: fixed, Remaining: after}
}

// reportVerifyDelta emits the human-readable verification summary lines.
func reportVerifyDelta(onOutput func(string), delta *VerifyDelta) {
	onOutput(fmt.Sprintf("Verification: %d CVEs before → %d after (%d fixed)", delta.Before, delta.After, delta.Fixed))
	if delta.After > 0 {
		onOutput(fmt.Sprintf("⚠ %d vulnerabilities remain — review the PR for manual remediation", delta.After))
	} else {
		onOutput("✅ All targeted CVEs resolved")
	}
}

func (f *Fixer) stepCreatePR(ctx context.Context, job *FixJob, worktreePath, branch string, cves []Vulnerability) error {
	title := fmt.Sprintf("fix(security): Remediate %d CVEs", len(cves))

	// Include verification delta in the PR body if available.
	job.mu.Lock()
	delta := job.verifDelta
	job.mu.Unlock()
	body := buildPRBody(cves, delta, job.agentCLIOrDefault())

	// Ensure the security fixes label exists (best-effort; ignore errors).
	_, _ = runCommand(ctx, worktreePath,
		fmt.Sprintf("gh label create %s --description 'Security fixes' --color D93F0B --force", shellQuote(securityLabel)),
		30*time.Second)

	bodyFile, fileErr := os.CreateTemp("", "pr-body-*.md")
	if fileErr != nil {
		return fmt.Errorf("failed to create PR body temp file: %w", fileErr)
	}
	defer os.Remove(bodyFile.Name())
	if _, fileErr = bodyFile.WriteString(body); fileErr != nil {
		bodyFile.Close()
		return fmt.Errorf("failed to write PR body: %w", fileErr)
	}
	bodyFile.Close()

	ghCmd := fmt.Sprintf("gh pr create --title %s --body-file %s --label %s --base %s",
		shellQuote(title), shellQuote(bodyFile.Name()), shellQuote(securityLabel), shellQuote(branch))

	out, err := runCommand(ctx, worktreePath, ghCmd, 2*time.Minute)
	if err != nil {
		return fmt.Errorf("gh pr create failed: %s (%w)", out, err)
	}

	job.mu.Lock()
	job.prURL = extractPRURL(out)
	job.mu.Unlock()
	return nil
}

// --- Helpers ---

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
	}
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

// streamAgent invokes the agent CLI and streams output line by line.
func streamAgent(ctx context.Context, dir, prompt string, agent FixAgent, onOutput func(string)) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()

	//nolint:gosec // the model is sanitized in agentcli.Command; the prompt is passed as a positional argument
	cmd := exec.CommandContext(ctx, shellenv.Path(), shellenv.Args(agent.CLI.Command(agent.Model), agentShellName, prompt)...)
	cmd.Dir = dir

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("creating stdout pipe: %w", err)
	}
	cmd.Stderr = cmd.Stdout // merge stderr into stdout

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting %s: %w", agent.CLI, err)
	}

	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		onOutput(sc.Text())
	}
	if sc.Err() != nil {
		onOutput(fmt.Sprintf("⚠ pipe read error: %v", sc.Err()))
	}

	return cmd.Wait()
}

// agentShellName is the $0 given to the `bash -l -c` script; the prompt
// follows it as $1 so the shell never re-parses or expands the prompt text.
const agentShellName = "arcanum-agent"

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

// buildFixPrompt generates the prompt sent to the agent CLI for CVE remediation.
func buildFixPrompt(repoPath, branch string, cves []Vulnerability) string {
	var b strings.Builder
	_, _ = fmt.Fprintf(&b, "You are a security engineer fixing CVEs in a software project.\n\n")
	_, _ = fmt.Fprintf(&b, "Repository: %s\n", filepath.Base(repoPath))
	_, _ = fmt.Fprintf(&b, "Path: %s\n", repoPath)
	_, _ = fmt.Fprintf(&b, "Branch: %s\n\n", branch)
	_, _ = fmt.Fprintf(&b, "The following CVEs need to be fixed:\n\n")

	for i, cve := range cves {
		_, _ = fmt.Fprintf(&b, "%d. %s (%s) - package %s %s",
			i+1, cve.CVE, cve.Severity, cve.Package, cve.Installed)
		if cve.FixedIn != "" {
			_, _ = fmt.Fprintf(&b, " \u2192 %s", cve.FixedIn)
		}
		_, _ = fmt.Fprintf(&b, " [%s]\n", cve.Type)
	}

	_, _ = fmt.Fprintf(&b, `
Instructions:
- Update dependency files to resolve each CVE listed above.
- Make minimal, targeted changes — only bump affected packages.
- When a fixed version is listed (→), prefer upgrading to exactly that version.

Dependency files by ecosystem:
  Go:      go.mod, go.sum          — run "go get <pkg>@<version>" then "go mod tidy"
  Java:    pom.xml, build.gradle   — update <version> tags or dependency blocks
  .NET:    *.csproj, Directory.Packages.props — update PackageReference Version attributes
  Python:  requirements.txt, pyproject.toml, Pipfile — update pinned versions
  Ruby:    Gemfile, Gemfile.lock   — update gem versions, run "bundle update <gem>"
  npm:     package.json            — update versions, run "npm install" or "pnpm install"

Transitive / indirect dependencies:
- If a CVE is in a transitive dependency, check whether bumping the direct parent
  dependency pulls in the fix. Prefer bumping the direct dependency.
- For Go: use "go get <indirect-pkg>@<version>" to force an indirect upgrade,
  then "go mod tidy" to clean up.
- For npm/pnpm: add an "overrides" (npm) or "pnpm.overrides" field in package.json
  to pin the transitive package if the direct parent hasn't released a fix yet.
- For Java (Maven): add a <dependencyManagement> entry to force the version.
- For .NET: add a direct PackageReference to override the transitive version.

Version conflicts:
- If upgrading causes a conflict, check whether a newer major version of the
  direct dependency resolves it. Document any breaking changes in the commit message.
- Never downgrade a package to fix a CVE — only upgrade.

After making changes:
- Run the ecosystem-appropriate install/tidy command to regenerate lock files.
- Verify the project builds successfully.
- Do NOT modify application source code unless a CVE explicitly requires a code change
  (e.g. a deprecated API that was removed in the fixed version).

Version bump:
- If the repository contains a version.yaml file (with major/minor/patch fields),
  bump the patch version by 1 using semver rules.
- Exception: if the major version is 0 and the minor version is 0 (i.e. 0.0.x — alpha),
  do NOT bump the version — alpha projects do not track patch versions for fixes.
- Do not bump minor or major versions for security fixes — only patch.

Changelog:
- If a changelog.md or CHANGELOG.md file exists in the repository root, add an entry
  for these security fixes at the TOP of the file (most recent first).
- Follow the existing format/convention used in that changelog file.
- If the changelog uses date headers, use today's date.
- The entry should briefly list the CVEs fixed and packages updated.
- If no changelog file exists, do NOT create one.
`)

	return b.String()
}

// buildCommitMessage generates a conventional commit message for CVE fixes.
func buildCommitMessage(cves []Vulnerability, cli agentcli.CLI) string {
	var b strings.Builder
	_, _ = fmt.Fprintf(&b, "fix(security): remediate %d CVEs\n\nFixes:\n", len(cves))

	for _, cve := range cves {
		line := fmt.Sprintf("- %s (%s): %s %s", cve.CVE, cve.Severity, cve.Package, cve.Installed)
		if cve.FixedIn != "" {
			line += fmt.Sprintf(" \u2192 %s", cve.FixedIn)
		}
		_, _ = fmt.Fprintf(&b, "%s\n", line)
	}

	_, _ = fmt.Fprintf(&b, "\n%s\n", cli.CoAuthorTrailer())
	return b.String()
}

// buildPRBody generates the pull request description.
func buildPRBody(cves []Vulnerability, delta *VerifyDelta, cli agentcli.CLI) string {
	var b strings.Builder
	_, _ = fmt.Fprintf(&b, "## Security: Automated CVE Remediation\n\n")
	_, _ = fmt.Fprintf(&b, "This PR was generated by %s to remediate %d CVEs.\n\n", cli.Label(), len(cves))

	if delta != nil {
		_, _ = fmt.Fprintf(&b, "### Verification Scan Results\n\n")
		_, _ = fmt.Fprintf(&b, "| Before | After | Fixed | Remaining |\n")
		_, _ = fmt.Fprintf(&b, "|--------|-------|-------|-----------|\n")
		_, _ = fmt.Fprintf(&b, "| %d     | %d    | %d    | %d        |\n\n",
			delta.Before, delta.After, delta.Fixed, delta.Remaining)
	}

	_, _ = fmt.Fprintf(&b, "### Vulnerabilities Targeted\n\n")
	_, _ = fmt.Fprintf(&b, "| CVE | Severity | Package | Installed | Fixed In | Type |\n")
	_, _ = fmt.Fprintf(&b, "|-----|----------|---------|-----------|----------|------|\n")

	for _, cve := range cves {
		_, _ = fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
			cve.CVE, cve.Severity, cve.Package, cve.Installed, cve.FixedIn, cve.Type)
	}

	return b.String()
}

// extractPRURL finds a URL in the gh pr create output.
func extractPRURL(output string) string {
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "https://") {
			return trimmed
		}
	}
	return output
}

// emitFixCompleteEvent publishes a fix-complete notification.
func (f *Fixer) emitFixCompleteEvent(job *FixJob, repoID string) {
	f.mu.Lock()
	bus := f.eventBus
	f.mu.Unlock()

	prURL := job.GetPRURL()
	opts := []notification.Option{notification.WithRepoID(repoID)}
	if prURL != "" {
		opts = append(opts, notification.WithMetadata("prUrl", prURL))
	}

	notification.PublishIfBus(bus, notification.New(
		notification.EventSecurityFixComplete,
		notification.SeveritySuccess,
		fmt.Sprintf("Security fix PR created for %s", filepath.Base(repoID)),
		opts...,
	))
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
	default:
		return string(s)
	}
}
