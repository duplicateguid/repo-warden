package git

import (
	"context"
	"errors"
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
)

// SyncResult holds the outcome of a sync operation on a single repo.
type SyncResult struct {
	// Status is one of the SyncStatus constants: "synced", "unchanged",
	// "cleaned", "skipped", "failed" or "blocked".
	Status string `json:"status"`
	Detail string `json:"detail"`
	// Blocked says why the repository cannot be synced. It is set exactly when
	// Status is "blocked".
	Blocked *SyncBlock `json:"blocked,omitempty"`
	// Busy says that no sync ran, because the repository was being changed
	// already. SyncRepo leaves it false: it is for its callers to set.
	Busy bool `json:"busy,omitempty"`
	// Changed says that the checked-out commit is another one than before the
	// sync, that a merged branch was removed or that commits were pushed. It does
	// not follow from Status: a sync that failed or was blocked can have moved the
	// branch before that.
	Changed bool `json:"-"`
	// DivergedBranch is the branch that a sync left alone because it and the
	// branch that it was to be updated from both have commits of their own. That
	// is also the default branch after the clean-up of a merged branch. It is
	// empty for every other result.
	DivergedBranch string `json:"-"`
	// DivergedFrom names the branch that DivergedBranch diverged from, such as
	// "origin/main". It is empty when that is the upstream of DivergedBranch.
	DivergedFrom string `json:"-"`
	// Kept is the rebase that stopped on a conflict and was left so, for a sync
	// that was asked to with KeepConflict. The result is then SyncStatusSkipped,
	// and Changed false: its KeptRebase.Accept or KeptRebase.RollBack says what
	// came of the repository.
	Kept *KeptRebase `json:"-"`
}

// GetDefaultBranch returns the default branch name (e.g. "main", "master",
// or "release/1.0") by inspecting the remote HEAD reference.
func GetDefaultBranch(ctx context.Context, repoPath string) (string, error) {
	out, err := run(ctx, repoPath, "symbolic-ref", "refs/remotes/origin/HEAD")
	if err != nil {
		// Fallback: try to detect from common names.
		for _, branch := range []string{"main", "master"} {
			_, e := run(ctx, repoPath, gitSubcmdRevParse, "--verify", remoteRef(branch))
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

// detailInProgress is why a sync leaves a repository alone that is in the
// middle of something.
const detailInProgress = "rebase, merge, cherry-pick or revert in progress"

// operationHeads are the files that git keeps while a merge, a cherry-pick or a
// revert waits for the user.
var operationHeads = []string{"MERGE_HEAD", cherryPickHead, "REVERT_HEAD"}

const cherryPickHead = "CHERRY_PICK_HEAD"

// operationInProgress reports whether a rebase, a merge, a cherry-pick or a
// revert is under way. A git that was stopped before it answered is an error,
// not a no.
func operationInProgress(ctx context.Context, repoPath string) (bool, error) {
	dir, err := gitDir(ctx, repoPath)
	if err != nil {
		return false, onlyInterrupted(err)
	}
	return holdsOperation(dir), nil
}

// holdsOperation reports whether a git directory has the state of a rebase, a
// merge, a cherry-pick or a revert.
func holdsOperation(dir string) bool {
	for _, name := range operationHeads {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return holdsRebase(dir)
}

// remoteRefExists reports whether the given remote-tracking ref exists. The
// caller deletes the local branch of one that does not, so a git that was
// stopped before it answered is an error, not a no.
func remoteRefExists(ctx context.Context, repoPath, remoteBranch string) (bool, error) {
	_, err := run(ctx, repoPath, gitSubcmdRevParse, "--verify", remoteRef(remoteBranch))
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
	return checkedOutBranch(ctx, packageRunner{}, repoPath)
}

// keepReset resets HEAD, the index and the working tree to the given commit. It
// fails, and changes nothing, when a file that it has to write has uncommitted
// changes, when anything is staged (the reset would keep the file but forget
// what of it was staged), or when a file that git does not track is where it
// writes: git keeps one that it can see, and not an ignored one. It leaves the
// submodules alone.
func keepReset(ctx context.Context, repoPath, commit string) error {
	if err := clearToWrite(ctx, repoPath, commit); err != nil {
		return err
	}
	staged, err := answer(ctx, repoPath, "diff", "--cached", "--name-only", flagNul, flagShowSubmodules)
	if err != nil {
		return fmt.Errorf("looking for staged changes: %w: %s", err, staged)
	}
	if staged != "" {
		return fmt.Errorf("not reset to %s, since changes are staged", commit)
	}
	out, err := run(ctx, repoPath, "reset", "--keep", flagNoRecurse, commit)
	if err != nil {
		return fmt.Errorf("reset to %s: %w: %s", commit, err, out)
	}
	return nil
}

// clearToWrite returns an error that names the files that git does not track,
// ignored or not, where going to one of the commits writes. Neither an abort nor
// a reset keeps an ignored one.
func clearToWrite(ctx context.Context, repoPath string, commits ...string) error {
	var writes []write
	for _, commit := range commits {
		to, err := writesTo(ctx, repoPath, commit)
		if err != nil {
			return err
		}
		writes = append(writes, added(to)...)
	}
	untracked, err := untrackedAtWrites(ctx, repoPath, writes)
	if err != nil {
		return err
	}
	if len(untracked) > 0 {
		return fmt.Errorf("files that git does not track are where going back writes; move them away: %s", listFiles(untracked[:min(len(untracked), MaxBlockedFiles)], len(untracked)))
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

// SyncRepo fetches a repository and brings its checked-out branch up to date:
//
//  1. fetch --all --prune, and by name what that skips but the sync needs
//  2. default branch: fast-forward
//  3. task branch whose remote ref is gone (merged): check out the default
//     branch, delete the task branch, fast-forward. It is kept, and the result
//     is SyncStatusSkipped, when it has commits that were never pushed, or when
//     the remote ref was gone before the sync, which then cannot tell
//  4. other task branch: rebase onto origin/<branch> if that has new commits,
//     then onto origin/<default>, or fast-forward when the branch has no
//     commits to replay; push if HEAD is not origin/<branch>, with
//     --force-with-lease pinned to the fetched SHA
//  5. if submodule.recurse is on, check out the submodule commits
//
// It never puts uncommitted changes aside. With changes to tracked files it does
// only what git can do as a fast-forward, and pushes. Where more is needed, or
// where a file that git does not track is in the way, the result is
// SyncStatusBlocked and names the files. The working tree is then as it was, and
// so is the branch, except that a task branch can have been fast-forwarded to
// origin/<branch> before. See ADR 026.
//
// A failed rebase or push restores the original state, except for a rebase that
// stops on a conflict with KeepConflict among the options, which is left stopped
// in the working tree: see SyncResult.Kept. A repo is skipped when a rebase,
// merge, cherry-pick or revert is in progress, or when its branch holds the
// result of a kept rebase that was neither accepted nor rolled back.
//
// Ending ctx stops a fetch or push, lets a local change finish, and still does
// what the sync owes the repository (abort, reset). Unless the sync was already
// done or blocked, the error is then that of ctx. See ADR 019.
func SyncRepo(ctx context.Context, repoPath string, options ...SyncOption) (*SyncResult, error) {
	var chosen syncOptions
	for _, set := range options {
		set(&chosen)
	}
	before := headOrNone(ctx, repoPath)
	result, err := syncUnlessInterrupted(ctx, repoPath, chosen)
	if err != nil || result.Kept != nil {
		// HEAD is detached in a stopped rebase, which is not a change to act on.
		return result, err
	}
	// What a sync says it did is not all that can have moved the branch, so the
	// commits are compared too.
	result.Changed = result.Changed || result.Status == SyncStatusSynced || result.Status == SyncStatusCleaned ||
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

// syncUnlessInterrupted is SyncRepo without the comparison of the commits.
func syncUnlessInterrupted(ctx context.Context, repoPath string, options syncOptions) (*SyncResult, error) {
	if left, err := recoverStashes(ctx, repoPath); left != nil || err != nil {
		return left, err
	}
	result, err := syncRepo(ctx, repoPath, options)
	blocked := err == nil && result.Status == SyncStatusBlocked
	if ctxErr := ctx.Err(); ctxErr != nil && !blocked && !syncDone(result, err) {
		// What git could not be asked any more reads as an answer, such as "no
		// upstream branch", so the result does not hold. One that names files does.
		return nil, errors.Join(fmt.Errorf("sync interrupted: %w", ctxErr), rollBackInterrupted(ctx, result))
	}
	return result, err
}

// syncDone reports whether a sync did what it is for, or found that there was
// nothing to do.
func syncDone(result *SyncResult, err error) bool {
	if err != nil {
		return false
	}
	return result.Status == SyncStatusSynced || result.Status == SyncStatusUnchanged || result.Status == SyncStatusCleaned
}

func syncRepo(ctx context.Context, repoPath string, options syncOptions) (*SyncResult, error) {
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
	if waiting, err := awaitingCheck(ctx, repoPath, currentBranch); waiting != nil || err != nil {
		return waiting, err
	}
	pushedSHA, err := lastPushed(ctx, repoPath, currentBranch, defaultBranch)
	if err != nil {
		return nil, err
	}
	err = FetchAll(ctx, packageRunner{}, repoPath, remoteOrigin)
	keepPushed(ctx, repoPath, currentBranch, pushedSHA)
	if err != nil {
		return nil, err
	}
	submodules := ReadSubmodules(ctx, packageRunner{}, repoPath)
	result, err := syncFetched(ctx, repoPath, currentBranch, defaultBranch, pushedSHA, options)
	if result != nil && result.Kept != nil {
		result.Kept.Submodules = submodules.note()
	}
	if !syncDone(result, err) {
		return result, err
	}
	if currentBranch != defaultBranch && currentBranch != detachedHead {
		deleteRef(ctx, repoPath, preRebaseRef(currentBranch))
	}
	return submodulesResult(ctx, submodules, result)
}

// syncFetched updates the checked-out branch from what was just fetched.
// pushedSHA is what lastPushed said before the fetch.
func syncFetched(ctx context.Context, repoPath, currentBranch, defaultBranch, pushedSHA string, options syncOptions) (*SyncResult, error) {
	if currentBranch == defaultBranch {
		return syncDefaultBranch(ctx, repoPath, defaultBranch)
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
		return syncMergedBranch(ctx, repoPath, currentBranch, defaultBranch, pushedSHA)
	}
	if !HasUpstream(ctx, repoPath) {
		return &SyncResult{Status: SyncStatusSkipped, Detail: detailNoUpstream}, nil
	}
	if !pushTargetIsOrigin(ctx, repoPath, currentBranch) {
		return &SyncResult{Status: SyncStatusSkipped, Detail: unsupportedPushTargetDetail(currentBranch)}, nil
	}
	return syncTaskBranch(ctx, repoPath, currentBranch, defaultBranch, options)
}
