package git

import (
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
func pushTargetIsOrigin(repoPath, branch string) bool {
	out, err := runner.Run(repoPath, gitSubcmdRevParse, "--symbolic-full-name", branch+"@{push}")
	return err == nil && strings.TrimSpace(out) == remoteRefsOriginPrefix+branch
}

// remoteBranchSHA returns the SHA of origin/<branch> as last fetched.
func remoteBranchSHA(repoPath, branch string) (string, error) {
	out, err := runner.Run(repoPath, gitSubcmdRevParse, remoteOriginPrefix+branch)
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

// integrateRemoteBranch rebases the local branch onto origin/<branch> (the
// equivalent of pull --rebase) so commits pushed by collaborators are kept.
// A remote tip this clone pushed itself is left alone, since pushing over it is
// the intended outcome of a local amend or squash.
// It returns a non-nil result when the sync must stop (the repo is restored),
// and whether the remote branch was actually integrated.
func integrateRemoteBranch(repoPath, branch, remoteSHA, savedHead string) (*SyncResult, bool) {
	if containsRemoteCommits(repoPath, branch) || remotePushedByThisClone(repoPath, branch, remoteSHA) {
		return nil, false
	}
	if remoteHoldsRewrittenCommit(repoPath, branch, savedHead) {
		return divergedResult(branch, nil), false
	}
	if hasLocalMergeCommits(repoPath, branch, savedHead) {
		return localMergesResult(branch), false
	}
	if Rebase(repoPath, remoteOriginPrefix+branch) != nil {
		return divergedResult(branch, abortAndRestore(repoPath, savedHead)), true
	}
	if !localCommitsSurvived(repoPath, branch, remoteSHA, savedHead) {
		return divergedResult(branch, restoreHead(repoPath, savedHead)), true
	}
	return nil, true
}

// syncTaskBranch handles Phase 3: integrate the remote branch, rebase onto
// default, then push with an explicit lease on the fetched remote SHA.
func syncTaskBranch(repoPath, branch, defaultBranch string) (*SyncResult, error) {
	savedHead, err := getCurrentHead(repoPath)
	if err != nil {
		return nil, err
	}
	remoteSHA, err := remoteBranchSHA(repoPath, branch)
	if err != nil {
		return nil, err
	}
	res, integrated := integrateRemoteBranch(repoPath, branch, remoteSHA, savedHead)
	if res != nil {
		return res, nil
	}
	if hasUnsafeMerges(repoPath, remoteOriginPrefix+defaultBranch+"..HEAD") {
		return localMergesResultFor(defaultBranch, restoreHead(repoPath, savedHead)), nil
	}
	if err := Rebase(repoPath, remoteOriginPrefix+defaultBranch); err != nil {
		detail := fmt.Sprintf("rebase conflicts (auto-aborted): %s", err)
		if rerr := abortAndRestore(repoPath, savedHead); rerr != nil {
			detail += fmt.Sprintf(restoreHeadFailedFmt, rerr)
		}
		return &SyncResult{Status: SyncStatusFailed, Detail: detail}, nil
	}
	newHead, err := getCurrentHead(repoPath)
	if err != nil {
		return nil, err
	}
	if newHead == remoteSHA {
		detail := "up to date"
		if integrated && newHead != savedHead {
			detail = fmt.Sprintf("fast-forwarded to %s%s", remoteOriginPrefix, branch)
		}
		return &SyncResult{Status: SyncStatusSynced, Detail: detail}, nil
	}
	if err := ForcePushWithLease(repoPath, branch, remoteSHA); err != nil {
		return &SyncResult{Status: SyncStatusFailed, Detail: pushFailedDetail(err, hardReset(repoPath, savedHead))}, nil
	}
	return &SyncResult{Status: SyncStatusSynced, Detail: fmt.Sprintf("rebased onto origin/%s", defaultBranch)}, nil
}

func pushFailedDetail(pushErr, resetErr error) string {
	if resetErr != nil {
		return fmt.Sprintf("push failed (could not revert): %s; %s", pushErr, resetErr)
	}
	return fmt.Sprintf("push failed (reverted): %s", pushErr)
}

// abortAndRestore aborts a failed rebase and returns HEAD to savedHead,
// reporting every step that did not succeed.
func abortAndRestore(repoPath, savedHead string) error {
	safeAbortRebase(repoPath, savedHead)
	var inProgress error
	if IsRebaseInProgress(repoPath) {
		inProgress = fmt.Errorf("rebase still in progress")
	}
	return errors.Join(inProgress, restoreHead(repoPath, savedHead))
}

// restoreHead hard-resets to savedHead when HEAD has moved away from it, e.g.
// after the remote branch was integrated but the default-branch rebase failed.
func restoreHead(repoPath, savedHead string) error {
	head, err := getCurrentHead(repoPath)
	if err == nil && head == savedHead {
		return nil
	}
	return errors.Join(err, hardReset(repoPath, savedHead))
}

// safeAbortRebase attempts rebase --abort, then falls back to hard reset.
func safeAbortRebase(repoPath, savedHead string) {
	_ = AbortRebase(repoPath)
	if IsRebaseInProgress(repoPath) {
		hardReset(repoPath, savedHead)
	}
}
