package security

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
)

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

	if !hasUncommitted {
		committed, err := hasCommitsSince(ctx, worktreePath, job.getBaseBranch())
		if err != nil {
			return err
		}
		if !committed {
			return fmt.Errorf("%w: %s left nothing to commit or push", errNothingChanged, cli.Label())
		}
	}

	// Push — use --force-with-lease in case a previous attempt already pushed this branch.
	pushCmd := fmt.Sprintf("git push --force-with-lease -u origin %s", shellQuote(branchName))
	if out, err := runCommand(ctx, worktreePath, pushCmd, 5*time.Minute); err != nil {
		return fmt.Errorf("git push failed: %s (%w)", out, err)
	}

	return nil
}

// hasCommitsSince reports whether the worktree has commits that its base branch
// does not have: the agent, or an earlier run, may have committed already.
func hasCommitsSince(ctx context.Context, worktreePath, base string) (bool, error) {
	out, err := runCommand(ctx, worktreePath,
		fmt.Sprintf("git log --oneline %s..HEAD", shellQuote("refs/heads/"+base)), 30*time.Second)
	if err != nil {
		return false, fmt.Errorf("checking for commits: %s (%w)", out, err)
	}
	return out != "", nil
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
		build := f.scanner.runBuild(ctx, repoID, worktreePath, false)
		if build.warning != "" {
			onOutput("⚠ " + build.warning)
		}
		if ctx.Err() != nil {
			return fmt.Errorf("verification cancelled during build")
		}
		// The count before the fix was made from SBOMs. One made from the
		// files, after a build that did not complete, says nothing next to it.
		if build.incomplete {
			onOutput("⚠ Verification inconclusive: the build did not complete — the fixes could not be verified")
			return nil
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

	scanOut, scanErr := runCommand(ctx, worktreePath, scanCommand, f.scanner.scanTimeout)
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

	// Only a successful scan proves a zero count, and only one that ran to its
	// end proves any.
	if cause := inconclusiveVerification(scanErr, parseErr, len(vulns)); cause != nil {
		onOutput(fmt.Sprintf(
			"⚠ Verification inconclusive: the scan failed (%v) — the fixes could not be verified", cause))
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
// report a clean bill of health that was never measured. The findings of a scan
// that was stopped part-way are only some of them, so their count says nothing
// either.
func inconclusiveVerification(scanErr, parseErr error, found int) error {
	if boundedexec.Interrupted(scanErr) {
		return scanErr
	}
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
	if job.host != nil {
		// An agent job makes drafts only: rule J-8 of ADR 035.
		ghCmd += " --draft"
	}

	out, err := runCommand(ctx, worktreePath, ghCmd, 2*time.Minute)
	if err != nil {
		return fmt.Errorf("gh pr create failed: %s (%w)", out, err)
	}

	job.mu.Lock()
	job.prURL = extractPRURL(out)
	job.mu.Unlock()
	return nil
}

// agentTimeout bounds the agent's work on a fix.
const agentTimeout = 15 * time.Minute

// agentWaitDelay is how long the agent has, once it was asked to stop, before
// it is killed. It is more than other commands get: Claude Code starts the
// shells of its tools in sessions of their own, where stopping the agent's
// session does not reach them, so only the agent itself can stop them.
var agentWaitDelay = 10 * time.Second

// streamAgent invokes the agent CLI and streams output line by line. It returns
// once the agent has ended, even if the agent left something running that still
// holds its output.
func streamAgent(ctx context.Context, dir, prompt string, agent FixAgent, onOutput func(string)) error {
	bounded, cancel := context.WithTimeout(ctx, agentTimeout)
	defer cancel()

	cmd := agentCommand(bounded, dir, prompt, agent)
	output := &lineWriter{emit: onOutput}
	cmd.Stdout = output
	cmd.Stderr = output // the same writer, so that os/exec gives both one pipe

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting %s: %w", agent.CLI, err)
	}
	err := waitHosted(ctx, cmd, cancel)
	output.flush()
	return explainStop(ctx, agentTimeout, err)
}

// agentCommand returns the command that runs the agent CLI in dir. The model is
// sanitized in agentcli.Command; the prompt is passed as a positional argument.
func agentCommand(ctx context.Context, dir, prompt string, agent FixAgent) *boundedexec.Cmd {
	cmd := boundedCommand(ctx, dir, shellPath(), shellArgs(agent.CLI.Command(agent.Model), agentShellName, prompt)...)
	if commandHostOf(ctx) == nil { // a job has less time to stop, which is set already
		cmd.WaitDelay = agentWaitDelay
	}
	return cmd
}

// agentShellName is the $0 given to the `bash -l -c` script; the prompt
// follows it as $1 so the shell never re-parses or expands the prompt text.
const agentShellName = "arcanum-agent"
