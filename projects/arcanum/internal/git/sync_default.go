package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	detailUpToDate          = "up to date"
	detailFastForwardFailed = "fast-forward failed: %s"
)

// upstreamDistance counts the commits that only HEAD has, and those that only
// its upstream has. On an error, out is what git said.
func upstreamDistance(ctx context.Context, repoPath string) (ahead, behind int, out string, err error) {
	out, err = run(ctx, repoPath, gitRevList, "--left-right", "--count", gitRefHead+"..."+currentUpstream)
	if err != nil {
		return 0, 0, out, err
	}
	if _, err := fmt.Sscan(out, &ahead, &behind); err != nil {
		return 0, 0, out, fmt.Errorf("parsing commit counts %q: %w", out, err)
	}
	return ahead, behind, out, nil
}

// syncDefaultBranch handles Phase 1: fast-forward the default branch.
func syncDefaultBranch(ctx context.Context, repoPath, defaultBranch string) (*SyncResult, error) {
	ahead, behind, out, err := upstreamDistance(ctx, repoPath)
	switch {
	case boundedexec.Interrupted(err):
		return nil, fmt.Errorf("comparing %s with its upstream: %w", defaultBranch, err)
	case err != nil:
		return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf(detailFastForwardFailed, out)}, nil
	case behind == 0:
		return &SyncResult{Status: SyncStatusUnchanged, Detail: detailUpToDate}, nil
	case ahead > 0:
		diverged := fmt.Sprintf("%s has commits that are not on its upstream, which has others", defaultBranch)
		return &SyncResult{
			Status:         SyncStatusSkipped,
			Detail:         fmt.Sprintf(detailFastForwardFailed, diverged),
			DivergedBranch: defaultBranch,
		}, nil
	}
	if err := FastForward(ctx, repoPath, defaultBranch, currentUpstream); err != nil {
		return resultOf(err)
	}
	return &SyncResult{Status: SyncStatusSynced, Detail: "fast-forwarded " + defaultBranch}, nil
}

const (
	detailKeptUnpushed = "merged branch %s kept, since it has commits that were never pushed: %d"
	detailKeptUnknown  = "merged branch %s kept: %s, so it may have commits that were never pushed. Delete it if nothing is missing"
	// Why it cannot be told whether a merged branch has unpushed commits.
	reasonPrunedBefore = "its branch on origin was gone before this sync"
	reasonNotCounted   = "its commits could not be counted"
)

// keepMergedBranch returns the result of a sync that leaves a merged branch
// checked out, since deleting it could lose commits, and nil when it cannot.
// pushedSHA is what origin had of the branch, or "" when that is not known. A
// commit that the default branch on origin has is not lost either.
func keepMergedBranch(ctx context.Context, repoPath, branch, defaultBranch, pushedSHA string) (*SyncResult, error) {
	kept := func(format string, args ...any) *SyncResult {
		return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf(format, args...)}
	}
	if pushedSHA == "" {
		return kept(detailKeptUnknown, branch, reasonPrunedBefore), nil
	}
	out, err := run(ctx, repoPath, gitRevList, "--count", localRef(branch), "--not", pushedSHA, remoteRef(defaultBranch))
	if boundedexec.Interrupted(err) {
		return nil, fmt.Errorf("counting the unpushed commits of %s: %w", branch, err)
	}
	unpushed, convErr := strconv.Atoi(strings.TrimSpace(out))
	switch {
	case err != nil || convErr != nil:
		return kept(detailKeptUnknown, branch, reasonNotCounted), nil
	case unpushed > 0:
		return kept(detailKeptUnpushed, branch, unpushed), nil
	}
	return nil, nil
}

// syncMergedBranch handles Phase 2: cleanup of a branch whose remote was pruned.
// The caller has established that the branch was pushed at some point. See
// keepMergedBranch for pushedSHA.
func syncMergedBranch(ctx context.Context, repoPath, currentBranch, defaultBranch, pushedSHA string) (*SyncResult, error) {
	if kept, err := keepMergedBranch(ctx, repoPath, currentBranch, defaultBranch, pushedSHA); kept != nil || err != nil {
		return kept, err
	}
	if err := leaveMergedBranch(ctx, repoPath, currentBranch, defaultBranch); err != nil {
		return resultOf(err)
	}
	switch err := deleteLocalBranch(ctx, repoPath, currentBranch); {
	case boundedexec.Interrupted(err):
		return nil, err
	case err == nil:
		forgetPushed(ctx, repoPath, currentBranch)
	}
	removed := fmt.Sprintf("merged branch %s removed, now on %s", currentBranch, defaultBranch)
	left, err := realignDefaultBranch(ctx, repoPath, defaultBranch)
	if err != nil {
		result, err := resultOf(err)
		if err != nil {
			return nil, err
		}
		result.Detail = removed + ", but " + result.Detail
		result.Changed = true
		return result, nil
	}
	if left != "" {
		return &SyncResult{
			Status:         SyncStatusCleaned,
			Detail:         left,
			DivergedBranch: defaultBranch,
			DivergedFrom:   remoteOriginPrefix + defaultBranch,
		}, nil
	}
	return &SyncResult{Status: SyncStatusCleaned, Detail: removed}, nil
}

// advanceDefaultBranch moves the default branch, which is not checked out, forward
// to its branch on origin, and returns the ref that a checkout of it will read.
// Checking out an old one can fail for ever: it can still track a file that the
// merged branch stopped tracking, and that is then in the way. It is a fetch from
// this repository, since that moves nothing but the ref, only forwards, and not
// when another worktree has the branch checked out.
//
// When it fails the clean-up goes on: the branch is brought forward once it is
// checked out. The refs are named in full, since a prune, which the user may have
// set, would otherwise not find the source and delete the branch.
func advanceDefaultBranch(ctx context.Context, repoPath, defaultBranch string) (ref string, err error) {
	local, remote := localRef(defaultBranch), remoteRef(defaultBranch)
	if _, err := run(ctx, repoPath, gitSubcmdRevParse, "--verify", local); err != nil {
		// The checkout makes it from the one on origin, and sets its upstream.
		return remote, onlyInterrupted(err)
	}
	_, _ = run(ctx, repoPath, gitSubcmdFetch, "--no-prune", "--no-tags", flagNoRecurse, "--no-write-fetch-head", "--no-auto-maintenance",
		thisRepository, remote+":"+local)
	return local, nil
}

const detailMergedBranch = "the branch was merged and is to be removed, but has uncommitted changes, which belong to it. Stash or discard them, then sync again. If you commit them, the branch is kept"

// leaveMergedBranch checks out the default branch, unless there are uncommitted
// changes. Git would carry some of those over to it.
func leaveMergedBranch(ctx context.Context, repoPath, currentBranch, defaultBranch string) error {
	ref, err := advanceDefaultBranch(ctx, repoPath, defaultBranch)
	if err != nil {
		return err
	}
	update, err := newFileUpdate(ctx, repoPath, currentBranch, ref)
	if err != nil {
		return err
	}
	if files := update.before.uncommitted; len(files) > 0 {
		return blocked(SyncBlockUncommitted, currentBranch, detailMergedBranch, files)
	}
	if err := checkoutBranch(ctx, repoPath, defaultBranch); err != nil {
		return update.refused(ctx, "%s", err.Error(), err)
	}
	return nil
}

// realignDefaultBranch moves the default branch, once it is checked out, to its
// upstream, or else to its branch on origin, for it may have no upstream or
// another one. It returns a detail message when it leaves the branch alone.
//
// It is a fast-forward too, not a reset: that would lose commits that are not on
// the remote, and untracked files in the place of new ones.
func realignDefaultBranch(ctx context.Context, repoPath, defaultBranch string) (left string, err error) {
	err = FastForward(ctx, repoPath, defaultBranch, currentUpstream)
	if stopped := (*BlockedError)(nil); err == nil || errors.As(err, &stopped) || boundedexec.Interrupted(err) {
		return "", err
	}
	remote := remoteRef(defaultBranch)
	out, err := run(ctx, repoPath, gitRevList, "--count", remote+".."+localRef(defaultBranch))
	if boundedexec.Interrupted(err) {
		return "", err
	}
	unpushed, convErr := strconv.Atoi(strings.TrimSpace(out))
	if err != nil || convErr != nil || unpushed > 0 {
		return fmt.Sprintf("checked out %s, not updated: it has commits that are not on %s", defaultBranch, shortRef(remote)), nil
	}
	return "", FastForward(ctx, repoPath, defaultBranch, remote)
}
