package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	SyncStatusSynced  = "synced"
	SyncStatusSkipped = "skipped"
	SyncStatusFailed  = "failed"
	SyncStatusCleaned = "cleaned"
)

// SyncResult holds the outcome of a sync operation on a single repo.
type SyncResult struct {
	Status string `json:"status"` // synced | skipped | failed | cleaned
	Detail string `json:"detail"`
}

// GetDefaultBranch returns the default branch name (e.g. "main", "master",
// or "release/1.0") by inspecting the remote HEAD reference.
func GetDefaultBranch(repoPath string) (string, error) {
	out, err := runner.Run(repoPath, "symbolic-ref", "refs/remotes/origin/HEAD")
	if err != nil {
		// Fallback: try to detect from common names.
		for _, branch := range []string{"main", "master"} {
			_, e := runner.Run(repoPath, gitSubcmdRevParse, "--verify", remoteOriginPrefix+branch)
			if e == nil {
				return branch, nil
			}
		}
		return "", fmt.Errorf("cannot determine default branch: %w", err)
	}
	// Output looks like "refs/remotes/origin/main" or "refs/remotes/origin/release/1.0".
	// Strip the prefix to handle branch names that contain slashes.
	ref := strings.TrimSpace(out)
	prefix := remoteRefsOriginPrefix
	if !strings.HasPrefix(ref, prefix) {
		return "", fmt.Errorf("unexpected symbolic-ref output: %s", ref)
	}
	return strings.TrimPrefix(ref, prefix), nil
}

// Rebase runs git rebase onto the given branch (e.g. "origin/main").
func Rebase(repoPath, onto string) error {
	out, err := runner.Run(repoPath, "rebase", onto)
	if err != nil {
		return fmt.Errorf("rebase onto %s: %s: %s", onto, err, out)
	}
	return nil
}

// AbortRebase aborts an in-progress rebase.
func AbortRebase(repoPath string) error {
	out, err := runner.Run(repoPath, "rebase", "--abort")
	if err != nil {
		return fmt.Errorf("rebase abort: %s: %s", err, out)
	}
	return nil
}

// HasUncommittedChanges returns true if the working tree has uncommitted changes.
func HasUncommittedChanges(repoPath string) bool {
	out, err := runner.Run(repoPath, "status", "--porcelain")
	if err != nil {
		return true // Assume dirty on error.
	}
	return strings.TrimSpace(out) != ""
}

// isMergeInProgress checks if a merge is in progress.
func isMergeInProgress(repoPath string) bool {
	out, err := runner.Run(repoPath, gitSubcmdRevParse, "--git-dir")
	if err != nil {
		return false
	}
	gitDir := strings.TrimSpace(out)
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(repoPath, gitDir)
	}
	_, err = os.Stat(filepath.Join(gitDir, "MERGE_HEAD"))
	return err == nil
}

// remoteRefExists returns true if the given remote-tracking ref exists.
func remoteRefExists(repoPath, remoteBranch string) bool {
	_, err := runner.Run(repoPath, gitSubcmdRevParse, "--verify", remoteRefsOriginPrefix+remoteBranch)
	return err == nil
}

// checkoutBranch switches to the given branch.
func checkoutBranch(repoPath, branch string) error {
	out, err := runner.Run(repoPath, "checkout", branch)
	if err != nil {
		return fmt.Errorf("checkout %s: %s: %s", branch, err, out)
	}
	return nil
}

// deleteLocalBranch force-deletes a local branch.
// Uses -D because squash-merged branches aren't recognized as merged by -d.
func deleteLocalBranch(repoPath, branch string) error {
	out, err := runner.Run(repoPath, "branch", "-D", branch)
	if err != nil {
		return fmt.Errorf("delete branch %s: %s: %s", branch, err, out)
	}
	return nil
}

// fetchWithPrune fetches all remotes and removes stale remote-tracking refs.
func fetchWithPrune(repoPath string) error {
	out, err := runner.Run(repoPath, "fetch", "--all", "--prune")
	if err != nil {
		return fmt.Errorf("fetch --prune: %s: %s", err, out)
	}
	return nil
}

// getCurrentHead returns the current HEAD commit SHA.
func getCurrentHead(repoPath string) (string, error) {
	out, err := runner.Run(repoPath, gitSubcmdRevParse, "HEAD")
	if err != nil {
		return "", fmt.Errorf("rev-parse HEAD: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// GetCurrentBranch returns the checked-out branch, or "HEAD" when detached.
func GetCurrentBranch(repoPath string) (string, error) {
	out, err := runner.Run(repoPath, gitSubcmdRevParse, "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("getting current branch: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// hardReset resets HEAD, index, and working tree to the given commit.
func hardReset(repoPath, commit string) error {
	out, err := runner.Run(repoPath, "reset", "--hard", commit)
	if err != nil {
		return fmt.Errorf("hard reset to %s: %s: %s", commit, err, out)
	}
	return nil
}

// stashMessage is the sentinel message used by auto-stash so we only pop our own stashes.
const gitRevList = "rev-list"

const detailNoUpstream = "no upstream branch"

// hasUpstreamConfigured returns true if the branch has an upstream configured
// in git config, regardless of whether the remote-tracking ref still exists.
func hasUpstreamConfigured(repoPath, branch string) bool {
	_, err := runner.Run(repoPath, "config", "--get", "branch."+branch+".remote")
	return err == nil
}

// SyncRepo performs a smart sync pipeline:
//
//  1. If there are uncommitted changes, auto-stash them (restored after sync)
//  2. fetch --all --prune
//  3. If on the default branch → pull --ff-only (refresh behavior)
//  4. If on a task branch whose remote-tracking ref is gone (merged PR)
//     → checkout the default branch, delete the stale local branch, pull --ff-only
//  5. If on a task branch with an active remote:
//     a. if the local branch is behind or diverged from origin/<branch> because a
//     collaborator pushed to a shared branch, rebase onto origin/<branch> first;
//     on conflict the sync is skipped and nothing is pushed
//     b. rebase onto origin/<default>
//     c. if HEAD equals the fetched origin/<branch>, nothing is pushed
//     d. otherwise push with --force-with-lease pinned to the fetched
//     origin/<branch> SHA, so a push by someone else after the fetch is never
//     overwritten
//
// On any rebase or push failure, the repo is restored to its original state.
// Skips repos with an active rebase or merge in progress.
func SyncRepo(repoPath string) (*SyncResult, error) {
	if IsRebaseInProgress(repoPath) || isMergeInProgress(repoPath) {
		return &SyncResult{Status: SyncStatusSkipped, Detail: "rebase or merge in progress"}, nil
	}

	// Auto-stash uncommitted changes so they don't block git operations.
	stashed, stashErr := stashChanges(repoPath)
	if stashErr != nil {
		return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf("stash failed: %s", stashErr)}, nil
	}
	defer func() {
		if stashed {
			_ = popStash(repoPath)
		}
	}()

	defaultBranch, err := GetDefaultBranch(repoPath)
	if err != nil {
		return nil, fmt.Errorf("detecting default branch: %w", err)
	}
	currentBranch, err := GetCurrentBranch(repoPath)
	if err != nil {
		return nil, err
	}
	if err := fetchWithPrune(repoPath); err != nil {
		return nil, err
	}
	if currentBranch == defaultBranch {
		return syncDefaultBranch(repoPath, defaultBranch)
	}
	if !remoteRefExists(repoPath, currentBranch) {
		// A missing remote ref means "merged and pruned" only for a branch that
		// was pushed. One that never had an upstream is local work: keep it.
		if !hasUpstreamConfigured(repoPath, currentBranch) {
			return &SyncResult{Status: SyncStatusSkipped, Detail: detailNoUpstream}, nil
		}
		return syncMergedBranch(repoPath, currentBranch, defaultBranch)
	}
	if !HasUpstream(repoPath) {
		return &SyncResult{Status: SyncStatusSkipped, Detail: detailNoUpstream}, nil
	}
	if !pushTargetIsOrigin(repoPath, currentBranch) {
		return &SyncResult{Status: SyncStatusSkipped, Detail: unsupportedPushTargetDetail(currentBranch)}, nil
	}
	return syncTaskBranch(repoPath, currentBranch, defaultBranch)
}
