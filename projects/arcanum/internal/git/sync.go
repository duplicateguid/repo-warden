package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	// SyncStatusSynced means that the branch was updated, pushed or both.
	SyncStatusSynced = "synced"
	// SyncStatusUnchanged means that nothing was updated or pushed. The default
	// branch can still have commits of its own: a sync does not push those.
	SyncStatusUnchanged = "unchanged"
	SyncStatusSkipped   = "skipped"
	SyncStatusFailed    = "failed"
	SyncStatusCleaned   = "cleaned"
	// SyncStatusUnrestored means that uncommitted changes which a sync put aside
	// did not all go back into the working tree. The detail names the stash that
	// has them, and what else became of the sync.
	SyncStatusUnrestored = "unrestored"
)

// SyncResult holds the outcome of a sync operation on a single repo.
type SyncResult struct {
	// Status is one of the SyncStatus constants: "synced", "unchanged",
	// "cleaned", "skipped", "failed" or "unrestored".
	Status string `json:"status"`
	Detail string `json:"detail"`
	// Busy says that no sync ran, because the repository was being changed
	// already. SyncRepo leaves it false: it is for its callers to set.
	Busy bool `json:"busy,omitempty"`
	// Changed says that the checked-out commit is another one than before the
	// sync, that a merged branch was removed or that commits were pushed. It does
	// not follow from Status: a sync that failed, or left uncommitted changes in a
	// stash, can have moved the branch, and the next one then finds nothing to do.
	Changed bool `json:"-"`
	// DivergedBranch is the branch that a sync left alone because it and the
	// branch that it was to be updated from both have commits of their own. It is
	// empty for every other result.
	DivergedBranch string `json:"-"`
}

// GetDefaultBranch returns the default branch name (e.g. "main", "master",
// or "release/1.0") by inspecting the remote HEAD reference.
func GetDefaultBranch(ctx context.Context, repoPath string) (string, error) {
	out, err := run(ctx, repoPath, "symbolic-ref", "refs/remotes/origin/HEAD")
	if err != nil {
		// Fallback: try to detect from common names.
		for _, branch := range []string{"main", "master"} {
			_, e := run(ctx, repoPath, gitSubcmdRevParse, "--verify", remoteOriginPrefix+branch)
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
func Rebase(ctx context.Context, repoPath, onto string) error {
	out, err := run(ctx, repoPath, "rebase", onto)
	if err != nil {
		return fmt.Errorf("rebase onto %s: %w: %s", onto, err, out)
	}
	return nil
}

// AbortRebase aborts an in-progress rebase.
func AbortRebase(ctx context.Context, repoPath string) error {
	out, err := run(ctx, repoPath, gitSubcmdRebase, flagAbort)
	if err != nil {
		return fmt.Errorf("rebase abort: %w: %s", err, out)
	}
	return nil
}

// HasUncommittedChanges returns true if the working tree has uncommitted changes.
func HasUncommittedChanges(ctx context.Context, repoPath string) bool {
	out, err := run(ctx, repoPath, "status", "--porcelain")
	if err != nil {
		return true // Assume dirty on error.
	}
	return strings.TrimSpace(out) != ""
}

// detailInProgress is why a sync leaves a repository alone that is in the
// middle of something.
const detailInProgress = "rebase, merge, cherry-pick or revert in progress"

// operationHeads are the files that git keeps while a merge, a cherry-pick or a
// revert waits for the user.
var operationHeads = []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD"}

// operationInProgress reports whether a rebase, a merge, a cherry-pick or a
// revert is under way. A git that was stopped before it answered is an error,
// not a no.
func operationInProgress(ctx context.Context, repoPath string) (bool, error) {
	dir, err := gitDir(ctx, repoPath)
	if err != nil {
		return false, onlyInterrupted(err)
	}
	for _, name := range operationHeads {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true, nil
		}
	}
	return holdsRebase(dir), nil
}

// remoteRefExists reports whether the given remote-tracking ref exists. The
// caller deletes the local branch of one that does not, so a git that was
// stopped before it answered is an error, not a no.
func remoteRefExists(ctx context.Context, repoPath, remoteBranch string) (bool, error) {
	_, err := run(ctx, repoPath, gitSubcmdRevParse, "--verify", remoteRefsOriginPrefix+remoteBranch)
	return err == nil, onlyInterrupted(err)
}

// onlyInterrupted returns err when it means that git was stopped, and nil when
// git answered with a failure.
func onlyInterrupted(err error) error {
	if boundedexec.Interrupted(err) {
		return err
	}
	return nil
}

// checkoutBranch switches to the given branch, and leaves the submodules alone.
// It fails when an ignored file is where the branch has one.
func checkoutBranch(ctx context.Context, repoPath, branch string) error {
	out, err := run(ctx, repoPath, "checkout", flagNoRecurse, flagKeepIgnored, branch)
	if err != nil {
		return fmt.Errorf("checkout %s: %w: %s", branch, err, out)
	}
	return nil
}

// deleteLocalBranch force-deletes a local branch.
// Uses -D because squash-merged branches aren't recognized as merged by -d.
func deleteLocalBranch(ctx context.Context, repoPath, branch string) error {
	out, err := run(ctx, repoPath, "branch", "-D", branch)
	if err != nil {
		return fmt.Errorf("delete branch %s: %w: %s", branch, err, out)
	}
	return nil
}

// getCurrentHead returns the current HEAD commit SHA.
func getCurrentHead(ctx context.Context, repoPath string) (string, error) {
	out, err := run(ctx, repoPath, gitSubcmdRevParse, "HEAD")
	if err != nil {
		return "", fmt.Errorf("rev-parse HEAD: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// GetCurrentBranch returns the checked-out branch, or "HEAD" when detached.
func GetCurrentBranch(ctx context.Context, repoPath string) (string, error) {
	out, err := run(ctx, repoPath, gitSubcmdRevParse, "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("getting current branch: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// hardReset resets HEAD, index, and working tree to the given commit. It leaves
// the submodules alone: no stash holds what is uncommitted there.
func hardReset(ctx context.Context, repoPath, commit string) error {
	return reset(ctx, repoPath, "--hard", commit)
}

// keepReset is a hardReset that fails, and changes nothing, when a file that it
// has to write has uncommitted changes.
func keepReset(ctx context.Context, repoPath, commit string) error {
	return reset(ctx, repoPath, "--keep", commit)
}

func reset(ctx context.Context, repoPath, mode, commit string) error {
	out, err := run(ctx, repoPath, "reset", mode, flagNoRecurse, commit)
	if err != nil {
		return fmt.Errorf("reset %s to %s: %w: %s", mode, commit, err, out)
	}
	return nil
}

const gitRevList = "rev-list"

const detailNoUpstream = "no upstream branch"

// hasUpstreamConfigured returns true if the branch has an upstream configured
// in git config, regardless of whether the remote-tracking ref still exists.
func hasUpstreamConfigured(ctx context.Context, repoPath, branch string) bool {
	_, err := run(ctx, repoPath, "config", "--get", "branch."+branch+".remote")
	return err == nil
}

// SyncRepo performs a smart sync pipeline:
//
//  1. fetch --all --prune, and by name what that skips but the sync needs
//
//  2. If HEAD has to move for what follows, and only then, put uncommitted
//     changes to tracked files aside; they are restored at the end
//
//  3. If on the default branch → merge --ff-only (refresh behavior)
//
//  4. If on a task branch whose remote-tracking ref is gone (merged PR)
//     → checkout the default branch, delete the stale local branch, merge --ff-only
//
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
//  6. If submodule.recurse is on, check out the submodule commits of the result
//
// On any rebase or push failure, the repo is restored to its original state.
// Skips repos with a rebase, merge, cherry-pick or revert in progress, and those
// where an ignored file is in the place of one that the update adds. When the uncommitted
// changes cannot all be restored, the result is SyncStatusUnrestored, whatever
// else happened.
//
// Ending ctx stops the sync: a fetch or push under way is stopped, a local
// change to the repository finishes first, and what the sync still owes the
// repository (the abort, the reset, the stash) is done all the same. Unless the
// sync was already done, the error is then that of ctx. Ctrl-C at a terminal
// reaches git as well, and stops a rebase at once; it is aborted like one that
// failed.
func SyncRepo(ctx context.Context, repoPath string) (*SyncResult, error) {
	before := headOrNone(ctx, repoPath)
	result, err := syncAndGiveBack(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	// What a sync says it did is not all that can have moved the branch, so the
	// commits are compared too.
	result.Changed = result.Status == SyncStatusSynced || result.Status == SyncStatusCleaned ||
		headOrNone(context.WithoutCancel(ctx), repoPath) != before
	return result, nil
}

// headOrNone returns the checked-out commit, or "" when it cannot be read.
func headOrNone(ctx context.Context, repoPath string) string {
	head, err := getCurrentHead(ctx, repoPath)
	if err != nil {
		return ""
	}
	return head
}

// syncAndGiveBack is SyncRepo without the comparison of the commits.
func syncAndGiveBack(ctx context.Context, repoPath string) (*SyncResult, error) {
	if left, err := recoverStashes(ctx, repoPath); left != nil || err != nil {
		return left, err
	}
	tree := &workTree{repoPath: repoPath}
	result, err := skippedUnstashed(syncRepo(ctx, tree))
	if ctxErr := ctx.Err(); ctxErr != nil && !syncDone(result, err) {
		// What git could not be asked any more reads as an answer, such as "no
		// upstream branch", so the result does not hold.
		result, err = nil, fmt.Errorf("sync interrupted: %w", ctxErr)
	}
	return tree.giveBack(ctx, result, err)
}

// syncDone reports whether a sync did what it is for, or found that there was
// nothing to do.
func syncDone(result *SyncResult, err error) bool {
	if err != nil {
		return false
	}
	return result.Status == SyncStatusSynced || result.Status == SyncStatusUnchanged || result.Status == SyncStatusCleaned
}

func syncRepo(ctx context.Context, tree *workTree) (*SyncResult, error) {
	repoPath := tree.repoPath
	busy, err := operationInProgress(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	if busy {
		return &SyncResult{Status: SyncStatusSkipped, Detail: detailInProgress}, nil
	}
	defaultBranch, err := GetDefaultBranch(ctx, repoPath)
	if err != nil {
		return nil, fmt.Errorf("detecting default branch: %w", err)
	}
	currentBranch, err := GetCurrentBranch(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	if err := FetchAll(ctx, packageRunner{}, repoPath, remoteOrigin); err != nil {
		return nil, err
	}
	submodules := ReadSubmodules(ctx, packageRunner{}, repoPath)
	result, err := syncFetched(ctx, tree, currentBranch, defaultBranch)
	if !syncDone(result, err) {
		return result, err
	}
	return submodulesResult(ctx, submodules, result)
}

// syncFetched updates the checked-out branch from what was just fetched.
func syncFetched(ctx context.Context, tree *workTree, currentBranch, defaultBranch string) (*SyncResult, error) {
	repoPath := tree.repoPath
	if currentBranch == defaultBranch {
		return syncDefaultBranch(ctx, tree, defaultBranch)
	}
	pushed, err := remoteRefExists(ctx, repoPath, currentBranch)
	if err != nil {
		return nil, err
	}
	if !pushed {
		// A missing remote ref means "merged and pruned" only for a branch that
		// was pushed. One that never had an upstream is local work: keep it.
		if !hasUpstreamConfigured(ctx, repoPath, currentBranch) {
			return &SyncResult{Status: SyncStatusSkipped, Detail: detailNoUpstream}, nil
		}
		return syncMergedBranch(ctx, tree, currentBranch, defaultBranch)
	}
	if !HasUpstream(ctx, repoPath) {
		return &SyncResult{Status: SyncStatusSkipped, Detail: detailNoUpstream}, nil
	}
	if !pushTargetIsOrigin(ctx, repoPath, currentBranch) {
		return &SyncResult{Status: SyncStatusSkipped, Detail: unsupportedPushTargetDetail(currentBranch)}, nil
	}
	return syncTaskBranch(ctx, tree, currentBranch, defaultBranch)
}
