package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	detailUpToDate          = "up to date"
	detailFastForwardFailed = "fast-forward failed: %s"
)

// fastForward moves the checked-out branch to a ref as last fetched. It is not a
// pull, which would talk to the remote again and could then be stopped while it
// writes the files.
//
// Git would overwrite an ignored file that is where the update adds one. Here
// it refuses, as it does for any other untracked file.
func fastForward(ctx context.Context, repoPath, ref string) (string, error) {
	return run(ctx, repoPath, "merge", flagFFOnly, flagKeepIgnored, ref)
}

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
func syncDefaultBranch(ctx context.Context, tree *workTree, defaultBranch string) (*SyncResult, error) {
	ahead, behind, out, err := upstreamDistance(ctx, tree.repoPath)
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
	if err := tree.setAside(ctx); err != nil {
		return nil, err
	}
	out, err = fastForward(ctx, tree.repoPath, currentUpstream)
	if boundedexec.Interrupted(err) {
		return nil, fmt.Errorf("fast-forwarding %s: %w", defaultBranch, err)
	}
	if err != nil {
		return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf(detailFastForwardFailed, out)}, nil
	}
	return &SyncResult{Status: SyncStatusSynced, Detail: "fast-forwarded " + defaultBranch}, nil
}

// syncMergedBranch handles Phase 2: cleanup of a branch whose remote was pruned.
// The caller has established that the branch was pushed at some point.
func syncMergedBranch(ctx context.Context, tree *workTree, currentBranch, defaultBranch string) (*SyncResult, error) {
	if err := tree.setAside(ctx); err != nil {
		return nil, err
	}
	repoPath := tree.repoPath
	if err := checkoutBranch(ctx, repoPath, defaultBranch); err != nil {
		return &SyncResult{Status: SyncStatusFailed, Detail: fmt.Sprintf("checkout %s: %s", defaultBranch, err)}, nil
	}
	if err := deleteLocalBranch(ctx, repoPath, currentBranch); boundedexec.Interrupted(err) {
		return nil, err
	}
	if _, err := fastForward(ctx, repoPath, currentUpstream); err != nil {
		if detail := realignDefaultBranch(ctx, repoPath, defaultBranch); detail != "" {
			return &SyncResult{Status: SyncStatusCleaned, Detail: detail}, nil
		}
	}
	return &SyncResult{Status: SyncStatusCleaned, Detail: fmt.Sprintf("merged branch %s removed, now on %s", currentBranch, defaultBranch)}, nil
}

// realignDefaultBranch moves the default branch to its branch on origin after
// the fast-forward to its upstream failed, for it may have no upstream or
// another one. It returns a detail message when it leaves the branch alone.
//
// It is a fast-forward too, not a reset: that would lose commits that are not on
// the remote, and untracked files in the place of new ones.
func realignDefaultBranch(ctx context.Context, repoPath, defaultBranch string) string {
	remote := remoteOriginPrefix + defaultBranch
	out, err := run(ctx, repoPath, gitRevList, "--count", remote+".."+defaultBranch)
	if boundedexec.Interrupted(err) {
		return fmt.Sprintf("checked out %s, not updated: %s", defaultBranch, err)
	}
	unpushed, convErr := strconv.Atoi(strings.TrimSpace(out))
	if err != nil || convErr != nil || unpushed > 0 {
		return fmt.Sprintf("checked out %s, not updated: it has commits that are not on %s", defaultBranch, remote)
	}
	if out, err := fastForward(ctx, repoPath, remote); err != nil {
		return fmt.Sprintf("checked out %s, could not update: %s: %s", defaultBranch, err, out)
	}
	return ""
}
