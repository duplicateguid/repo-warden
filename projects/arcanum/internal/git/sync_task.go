package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

const restoreHeadFailedFmt = "; could not restore original head: %s"

func unsupportedPushTargetDetail(branch string) string {
	return fmt.Sprintf("push target of %s is not %s%s; skipped", branch, remoteOriginPrefix, branch)
}

// pushTargetIsOrigin reports whether git would push the branch to
// refs/heads/<branch> on origin, the only destination the sync integrates with
// and leases against. @{push} honors branch.<name>.pushRemote, remote.pushDefault
// and remote.<name>.push, so a fork or renamed destination is detected before
// the branch is modified. An unresolvable target counts as unsupported.
func pushTargetIsOrigin(ctx context.Context, repoPath, branch string) bool {
	out, err := run(ctx, repoPath, gitSubcmdRevParse, "--symbolic-full-name", branch+"@{push}")
	return err == nil && strings.TrimSpace(out) == remoteRefsOriginPrefix+branch
}

// remoteBranchSHA returns the SHA of origin/<branch> as last fetched.
func remoteBranchSHA(ctx context.Context, repoPath, branch string) (string, error) {
	out, err := run(ctx, repoPath, gitSubcmdRevParse, remoteOriginPrefix+branch)
	if err != nil {
		return "", fmt.Errorf("rev-parse %s%s: %w", remoteOriginPrefix, branch, err)
	}
	return strings.TrimSpace(out), nil
}

func localMergesResult(branch string) *SyncResult {
	return &SyncResult{
		Status: SyncStatusSkipped,
		Detail: fmt.Sprintf("local merge commit has content a rebase would drop; not rebasing onto %s%s; resolve manually", remoteOriginPrefix, branch),
	}
}

func localMergesResultFor(branch string, restoreErr error) *SyncResult {
	res := localMergesResult(branch)
	if restoreErr != nil {
		res.Detail += fmt.Sprintf(restoreHeadFailedFmt, restoreErr)
	}
	return res
}

func divergedResult(branch string, restoreErr error) *SyncResult {
	detail := fmt.Sprintf("diverged from %s%s; resolve manually", remoteOriginPrefix, branch)
	if restoreErr != nil {
		detail += fmt.Sprintf(restoreHeadFailedFmt, restoreErr)
	}
	return &SyncResult{Status: SyncStatusSkipped, Detail: detail}
}

// onRemoteBranch names branch as diverged when savedHead has commits that
// origin/<branch> lacks. A sync can also stop for a branch that is only behind.
func onRemoteBranch(ctx context.Context, repoPath, branch, savedHead string, res *SyncResult) *SyncResult {
	if _, err := run(ctx, repoPath, "merge-base", "--is-ancestor", savedHead, remoteOriginPrefix+branch); err != nil {
		res.DivergedBranch = branch
	}
	return res
}

// integrateRemoteBranch rebases the local branch onto origin/<branch> (the
// equivalent of pull --rebase) so commits pushed by collaborators are kept. With
// no commits of its own the branch is fast-forwarded (moveOnto).
// A remote tip this clone pushed itself is left alone, since pushing over it is
// the intended outcome of a local amend or squash.
// It returns a non-nil result when the sync must stop (the repo is restored),
// and whether the remote branch was actually integrated.
func integrateRemoteBranch(ctx context.Context, tree *workTree, branch, remoteSHA, savedHead string) (*SyncResult, bool, error) {
	repoPath := tree.repoPath
	if containsRemoteCommits(ctx, repoPath, branch) || remotePushedByThisClone(ctx, repoPath, branch, remoteSHA) {
		return nil, false, nil
	}
	if remoteHoldsRewrittenCommit(ctx, repoPath, branch, savedHead) {
		return onRemoteBranch(ctx, repoPath, branch, savedHead, divergedResult(branch, nil)), false, nil
	}
	if hasLocalMergeCommits(ctx, repoPath, branch, savedHead) {
		res := localMergesResult(branch)
		res.DivergedBranch = branch
		return res, false, nil
	}
	if res, err := unsafeToRebase(ctx, repoPath, remoteOriginPrefix+branch); res != nil || err != nil {
		return res, false, err
	}
	if err := tree.setAside(ctx); err != nil {
		return nil, false, err
	}
	if moveOnto(ctx, repoPath, remoteOriginPrefix+branch) != nil {
		res := divergedResult(branch, abortAndRestore(ctx, repoPath, savedHead))
		return onRemoteBranch(ctx, repoPath, branch, savedHead, res), true, nil
	}
	if !localCommitsSurvived(ctx, repoPath, branch, remoteSHA, savedHead) {
		res := divergedResult(branch, restoreHead(ctx, repoPath, savedHead))
		return onRemoteBranch(ctx, repoPath, branch, savedHead, res), true, nil
	}
	return nil, true, nil
}

// localMergesOnDefault skips the rebase of branch onto the default branch for
// its merges. The branch has diverged only when the default branch has commits
// that it lacks.
func localMergesOnDefault(ctx context.Context, repoPath, branch, defaultBranch, savedHead string) *SyncResult {
	res := localMergesResultFor(defaultBranch, restoreHead(ctx, repoPath, savedHead))
	if !containsRemoteCommits(ctx, repoPath, defaultBranch) {
		res.DivergedBranch = branch
	}
	return res
}

// rebaseOntoDefault rebases or fast-forwards HEAD onto the default branch,
// unless it is there already. Its result is like that of integrateRemoteBranch.
func rebaseOntoDefault(ctx context.Context, tree *workTree, branch, defaultBranch, savedHead string) (*SyncResult, error) {
	repoPath, remote := tree.repoPath, remoteOriginPrefix+defaultBranch
	merges, err := mergeCommits(ctx, repoPath, remote+"..HEAD")
	if err != nil || !allReproducible(ctx, repoPath, merges) {
		return localMergesOnDefault(ctx, repoPath, branch, defaultBranch, savedHead), nil
	}
	if len(merges) == 0 && containsRemoteCommits(ctx, repoPath, defaultBranch) {
		// The rebase would do nothing. With merges it flattens them.
		return nil, nil
	}
	if res, err := unsafeToRebase(ctx, repoPath, remote); res != nil || err != nil {
		return backAt(ctx, repoPath, savedHead, res, err)
	}
	if err := tree.setAside(ctx); err != nil {
		return nil, err
	}
	if err := moveOnto(ctx, repoPath, remote); err != nil {
		detail := fmt.Sprintf("rebase conflicts (auto-aborted): %s", err)
		if rerr := abortAndRestore(ctx, repoPath, savedHead); rerr != nil {
			detail += fmt.Sprintf(restoreHeadFailedFmt, rerr)
		}
		return &SyncResult{Status: SyncStatusFailed, Detail: detail}, nil
	}
	return nil, nil
}

// syncTaskBranch handles Phase 3: integrate the remote branch, rebase onto
// default, then push with an explicit lease on the fetched remote SHA.
func syncTaskBranch(ctx context.Context, tree *workTree, branch, defaultBranch string) (*SyncResult, error) {
	repoPath := tree.repoPath
	savedHead, err := getCurrentHead(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	remoteSHA, err := remoteBranchSHA(ctx, repoPath, branch)
	if err != nil {
		return nil, err
	}
	res, integrated, err := integrateRemoteBranch(ctx, tree, branch, remoteSHA, savedHead)
	if res != nil || err != nil {
		return res, err
	}
	if res, err := rebaseOntoDefault(ctx, tree, branch, defaultBranch, savedHead); res != nil || err != nil {
		return res, err
	}
	newHead, err := getCurrentHead(ctx, repoPath)
	if err != nil {
		// A rebased branch that was not pushed would read as diverged next time.
		return nil, errors.Join(err, restoreHead(ctx, repoPath, savedHead))
	}
	rebased := "rebased onto " + remoteOriginPrefix + defaultBranch
	switch {
	case newHead != remoteSHA:
	case newHead == savedHead:
		return &SyncResult{Status: SyncStatusUnchanged, Detail: detailUpToDate}, nil
	case integrated:
		return &SyncResult{Status: SyncStatusSynced, Detail: fmt.Sprintf("fast-forwarded to %s%s", remoteOriginPrefix, branch)}, nil
	default:
		// The rebase made the commit that is on the remote already.
		return &SyncResult{Status: SyncStatusSynced, Detail: rebased}, nil
	}
	if err := ForcePushWithLease(ctx, repoPath, branch, remoteSHA); err != nil {
		return &SyncResult{Status: SyncStatusFailed, Detail: pushFailedDetail(err, undoRebase(ctx, repoPath, newHead, savedHead))}, nil
	}
	detail := rebased
	if newHead == savedHead {
		detail = fmt.Sprintf("pushed to %s%s", remoteOriginPrefix, branch)
	}
	return &SyncResult{Status: SyncStatusSynced, Detail: detail}, nil
}

func pushFailedDetail(pushErr, resetErr error) string {
	if resetErr != nil {
		return fmt.Sprintf("push failed (could not revert): %s; %s", pushErr, resetErr)
	}
	return fmt.Sprintf("push failed (reverted): %s", pushErr)
}

// abortAndRestore aborts a failed rebase and returns HEAD to savedHead,
// reporting every step that did not succeed. It does so after ctx has ended too.
func abortAndRestore(ctx context.Context, repoPath, savedHead string) error {
	ctx = context.WithoutCancel(ctx)
	safeAbortRebase(ctx, repoPath, savedHead)
	var inProgress error
	if IsRebaseInProgress(ctx, repoPath) {
		inProgress = fmt.Errorf("rebase still in progress")
	}
	return errors.Join(inProgress, restoreHead(ctx, repoPath, savedHead))
}

// restoreHead resets to savedHead when HEAD has moved away from it, e.g. after
// the remote branch was integrated but the default-branch rebase failed. It does
// so after ctx has ended too. It fails rather than overwrite what the user has
// edited since the sync put the changes aside.
func restoreHead(ctx context.Context, repoPath, savedHead string) error {
	ctx = context.WithoutCancel(ctx)
	head, err := getCurrentHead(ctx, repoPath)
	if err == nil && head == savedHead {
		return nil
	}
	return errors.Join(err, keepReset(ctx, repoPath, savedHead))
}

// undoRebase returns the branch to savedHead after the push of the rebased
// commit failed. The push takes a while, and what the user committed meanwhile
// is on top of the rebased commit: the branch then stays where it is.
func undoRebase(ctx context.Context, repoPath, rebased, savedHead string) error {
	ctx = context.WithoutCancel(ctx)
	head, err := getCurrentHead(ctx, repoPath)
	switch {
	case err != nil:
		return err
	case head == savedHead:
		return nil
	case head != rebased:
		return fmt.Errorf("HEAD moved to %s during the push, so the branch is left as it is", head)
	}
	return keepReset(ctx, repoPath, savedHead)
}

// safeAbortRebase attempts rebase --abort, then falls back to hard reset. The
// changes have been put aside before a rebase starts.
func safeAbortRebase(ctx context.Context, repoPath, savedHead string) {
	_ = AbortRebase(ctx, repoPath)
	if IsRebaseInProgress(ctx, repoPath) {
		_ = hardReset(ctx, repoPath, savedHead)
	}
}
