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
	return err == nil && strings.TrimSpace(out) == remoteRef(branch)
}

// remoteBranchSHA returns the SHA of origin/<branch> as last fetched.
func remoteBranchSHA(ctx context.Context, repoPath, branch string) (string, error) {
	out, err := run(ctx, repoPath, gitSubcmdRevParse, remoteRef(branch))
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
// When git cannot tell, there is an error and no result.
func onRemoteBranch(ctx context.Context, repoPath, branch, savedHead string, res *SyncResult) (*SyncResult, error) {
	_, err := run(ctx, repoPath, gitSubcmdMergeBase, flagIsAncestor, savedHead, remoteRef(branch))
	switch {
	case answeredNo(err):
		res.DivergedBranch, res.DivergedFrom = branch, remoteOriginPrefix+branch
	case err != nil:
		return nil, fmt.Errorf("comparing %s with %s%s: %w", branch, remoteOriginPrefix, branch, err)
	}
	return res, nil
}

// taskBranch is a task branch during a sync.
type taskBranch struct {
	repoPath, name, defaultBranch string
	// remoteSHA is origin/<name> as last fetched.
	remoteSHA string
	// start is where the branch was before the sync.
	start string
	// back is where it returns to when a rebase or a push fails: start, or where a
	// fast-forward took it. A fast-forward is kept, since it loses nothing, and
	// going back from it with uncommitted changes would unstage them.
	back string
	// keep has a rebase that stops on a conflict left as it is: see rebase.
	keep bool
}

// integrateRemote rebases the local branch onto origin/<branch> (the equivalent
// of pull --rebase) so commits pushed by collaborators are kept. With no commits
// of its own the branch is fast-forwarded. A remote tip this clone pushed itself
// is left alone, since pushing over it is the intended outcome of a local amend
// or squash.
//
// It returns a non-nil result when the sync must stop.
func (b *taskBranch) integrateRemote(ctx context.Context) (*SyncResult, error) {
	repoPath, branch := b.repoPath, b.name
	if containsRemoteCommits(ctx, repoPath, branch) || remotePushedByThisClone(ctx, repoPath, branch, b.remoteSHA) {
		return nil, nil
	}
	if remoteHoldsRewrittenCommit(ctx, repoPath, branch, b.start) {
		return onRemoteBranch(ctx, repoPath, branch, b.start, divergedResult(branch, nil))
	}
	if hasLocalMergeCommits(ctx, repoPath, branch, b.start) {
		res := localMergesResult(branch)
		res.DivergedBranch, res.DivergedFrom = branch, remoteOriginPrefix+branch
		return res, nil
	}
	remote := remoteRef(branch)
	replays, err := hasCommitsToReplay(ctx, repoPath, remote)
	if err != nil {
		return nil, err
	}
	if replays {
		return b.replayOntoRemote(ctx, remote)
	}
	if err := FastForward(ctx, repoPath, branch, remote); err != nil {
		return resultOf(err)
	}
	b.back, err = getCurrentHead(ctx, repoPath)
	return nil, err
}

// replayOntoRemote rebases the local commits onto origin/<branch>.
func (b *taskBranch) replayOntoRemote(ctx context.Context, remote string) (*SyncResult, error) {
	if err := b.nothingInTheWayLater(ctx, remote); err != nil {
		return resultOf(err)
	}
	if err := readyToRebase(ctx, b.repoPath, b.name, remote); err != nil {
		return resultOf(err)
	}
	kept, err := b.rebase(ctx, remote, false)
	if kept != nil {
		return handedOver(kept), nil
	}
	if conflict := (*conflictError)(nil); errors.As(err, &conflict) {
		return b.stopDiverged(ctx, conflict.restore)
	}
	if err != nil {
		return resultOf(err)
	}
	if !localCommitsSurvived(ctx, b.repoPath, b.name, b.remoteSHA, b.start, gitRefHead) {
		return b.stopDiverged(ctx, restoreHead(ctx, b.repoPath, b.back))
	}
	return nil, nil
}

// stopDiverged is how the sync ends when the commits of origin/<branch> cannot
// be put under those of the branch. restoreErr is why the branch was not put
// back, unless it was.
func (b *taskBranch) stopDiverged(ctx context.Context, restoreErr error) (*SyncResult, error) {
	res, err := onRemoteBranch(ctx, b.repoPath, b.name, b.start, divergedResult(b.name, restoreErr))
	if err != nil {
		return nil, errors.Join(err, restoreErr)
	}
	return res, nil
}

// nothingInTheWayLater looks at what the rebase onto the default branch will
// write once the commits of origin/<branch> are in, before those are. Finding a
// file only then would leave the branch half updated.
func (b *taskBranch) nothingInTheWayLater(ctx context.Context, remote string) error {
	onto := remoteRef(b.defaultBranch)
	if _, err := run(ctx, b.repoPath, gitSubcmdMergeBase, flagIsAncestor, onto, remote); err == nil {
		// There will be nothing to rebase onto.
		return nil
	}
	return inTheWayOfRebase(ctx, b.repoPath, b.name, onto, remote)
}

// localMergesOnDefault skips the rebase of the branch onto the default branch for
// its merges. The branch has diverged only when the default branch has commits
// that it lacks.
func (b *taskBranch) localMergesOnDefault(ctx context.Context) *SyncResult {
	res := localMergesResultFor(b.defaultBranch, restoreHead(ctx, b.repoPath, b.back))
	if !containsRemoteCommits(ctx, b.repoPath, b.defaultBranch) {
		res.DivergedBranch, res.DivergedFrom = b.name, remoteOriginPrefix+b.defaultBranch
	}
	return res
}

// moveOntoDefault rebases or fast-forwards the branch onto the default branch,
// unless it is there already. Its result is like that of integrateRemote.
//
// When files block it, what integrateRemote did stays: the next sync goes on from
// there, whereas after going back it would take the commits of origin/<branch>,
// now in the reflog, for ones that the user had removed.
func (b *taskBranch) moveOntoDefault(ctx context.Context) (*SyncResult, error) {
	repoPath, remote := b.repoPath, remoteRef(b.defaultBranch)
	merges, err := mergeCommits(ctx, repoPath, remote+"..HEAD")
	if err != nil || !allReproducible(ctx, repoPath, merges) {
		return b.localMergesOnDefault(ctx), nil
	}
	contained := containsRemoteCommits(ctx, repoPath, b.defaultBranch)
	if contained && len(merges) == 0 {
		// The rebase would do nothing. With merges it flattens them.
		return nil, nil
	}
	replays, err := hasCommitsToReplay(ctx, repoPath, remote)
	if err != nil {
		return nil, errors.Join(err, restoreHead(ctx, repoPath, b.back))
	}
	if !replays {
		if err := FastForward(ctx, repoPath, b.name, remote); err != nil {
			return resultOf(err)
		}
		return nil, nil
	}
	if err := readyToRebase(ctx, repoPath, b.name, remote); err != nil {
		result, err := resultOf(err)
		if err != nil {
			return nil, errors.Join(err, restoreHead(ctx, repoPath, b.back))
		}
		if contained {
			// Nothing is missing from the branch, so its merges can stay.
			return nil, nil
		}
		return result, nil
	}
	kept, err := b.rebase(ctx, remote, true)
	if kept != nil {
		return handedOver(kept), nil
	}
	if conflict := (*conflictError)(nil); errors.As(err, &conflict) {
		return defaultConflictResult(conflict.err.Error(), conflict.restore), nil
	}
	if err != nil {
		return resultOf(err)
	}
	return nil, nil
}

// defaultConflictResult is how a sync ends when the rebase onto the default
// branch conflicted and was aborted. restoreErr is why the branch was not put
// back, unless it was.
func defaultConflictResult(conflict string, restoreErr error) *SyncResult {
	detail := withRestore("rebase conflicts (auto-aborted): "+conflict, restoreErr)
	return &SyncResult{Status: SyncStatusFailed, Detail: detail}
}

// push pushes the branch, unless origin has it already, with an explicit lease
// on the fetched remote SHA.
func (b *taskBranch) push(ctx context.Context) (*SyncResult, error) {
	newHead, err := getCurrentHead(ctx, b.repoPath)
	if err != nil {
		// A rebased branch that was not pushed would read as diverged next time.
		return nil, errors.Join(err, restoreHead(ctx, b.repoPath, b.back))
	}
	rebased := "rebased onto " + remoteOriginPrefix + b.defaultBranch
	switch {
	case newHead != b.remoteSHA:
	case newHead == b.start:
		return &SyncResult{Status: SyncStatusUnchanged, Detail: detailUpToDate}, nil
	case b.back != b.start:
		return &SyncResult{Status: SyncStatusSynced, Detail: fmt.Sprintf("fast-forwarded to %s%s", remoteOriginPrefix, b.name)}, nil
	default:
		// The rebase made the commit that is on the remote already.
		return &SyncResult{Status: SyncStatusSynced, Detail: rebased}, nil
	}
	// The commit by its id: HEAD may be another one by now.
	if err := forcePushWithLease(ctx, b.repoPath, newHead, b.name, b.remoteSHA); err != nil {
		return &SyncResult{Status: SyncStatusFailed, Detail: b.undoPush(ctx, newHead, err)}, nil
	}
	detail := rebased
	if newHead == b.start {
		detail = fmt.Sprintf("pushed to %s%s", remoteOriginPrefix, b.name)
	}
	return &SyncResult{Status: SyncStatusSynced, Detail: detail}, nil
}

// undoPush returns the branch to where it was before the rebase to newHead, whose
// push failed with pushErr, and says what came of it. A branch that was only
// fast-forwarded stays: see back. The next sync pushes it.
func (b *taskBranch) undoPush(ctx context.Context, newHead string, pushErr error) string {
	ctx = context.WithoutCancel(ctx)
	if newHead != b.back {
		if _, err := run(ctx, b.repoPath, gitSubcmdMergeBase, flagIsAncestor, b.back, newHead); err == nil {
			return fmt.Sprintf(detailPushFailed+", and the branch stays fast-forwarded: %s", pushErr)
		}
	}
	return pushFailedDetail(pushErr, undoRebase(ctx, b.repoPath, newHead, b.back))
}

// syncTaskBranch handles Phase 3: integrate the remote branch, rebase onto
// default, then push.
func syncTaskBranch(ctx context.Context, repoPath, branch, defaultBranch string, options syncOptions) (*SyncResult, error) {
	start, err := getCurrentHead(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	remoteSHA, err := remoteBranchSHA(ctx, repoPath, branch)
	if err != nil {
		return nil, err
	}
	b := &taskBranch{repoPath: repoPath, name: branch, defaultBranch: defaultBranch, remoteSHA: remoteSHA, start: start, back: start, keep: options.keepConflict}
	if res, err := b.integrateRemote(ctx); res != nil || err != nil {
		return res, err
	}
	if res, err := b.moveOntoDefault(ctx); res != nil || err != nil {
		return res, err
	}
	return b.push(ctx)
}

// detailPushFailed starts the detail of every result of a push that failed.
const detailPushFailed = "push failed"

// PushFailed reports whether the result is that of a sync, or of
// KeptRebase.Accept, whose push failed.
func (r *SyncResult) PushFailed() bool {
	return r.Status == SyncStatusFailed && strings.HasPrefix(r.Detail, detailPushFailed)
}

func pushFailedDetail(pushErr, resetErr error) string {
	if resetErr != nil {
		return fmt.Sprintf(detailPushFailed+" (could not revert): %s; %s", pushErr, resetErr)
	}
	return fmt.Sprintf(detailPushFailed+" (reverted): %s", pushErr)
}

// restoreHead resets to savedHead when HEAD has moved away from it, e.g. after
// the remote branch was integrated but the default-branch rebase failed. It does
// so after ctx has ended too. It fails rather than overwrite what the user has
// edited meanwhile.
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
