package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

// fastForward moves the checked-out branch to its upstream as last fetched. It
// is not a pull, which would talk to the remote again and could then be stopped
// while it writes the files.
func fastForward(ctx context.Context, repoPath string) (string, error) {
	return run(ctx, repoPath, "merge", flagFFOnly, currentUpstream)
}

// syncDefaultBranch handles Phase 1: fast-forward the default branch.
func syncDefaultBranch(ctx context.Context, repoPath, defaultBranch string) (*SyncResult, error) {
	out, err := fastForward(ctx, repoPath)
	if boundedexec.Interrupted(err) {
		return nil, fmt.Errorf("fast-forwarding %s: %w", defaultBranch, err)
	}
	if err != nil {
		return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf("fast-forward failed: %s", out)}, nil
	}
	return &SyncResult{Status: SyncStatusSynced, Detail: "fast-forwarded " + defaultBranch}, nil
}

// syncMergedBranch handles Phase 2: cleanup of a branch whose remote was pruned.
// The caller has established that the branch was pushed at some point.
func syncMergedBranch(ctx context.Context, repoPath, currentBranch, defaultBranch string) (*SyncResult, error) {
	if err := checkoutBranch(ctx, repoPath, defaultBranch); err != nil {
		return &SyncResult{Status: SyncStatusFailed, Detail: fmt.Sprintf("checkout %s: %s", defaultBranch, err)}, nil
	}
	if err := deleteLocalBranch(ctx, repoPath, currentBranch); boundedexec.Interrupted(err) {
		return nil, err
	}
	if _, err := fastForward(ctx, repoPath); err != nil {
		if detail := realignDefaultBranch(ctx, repoPath, defaultBranch); detail != "" {
			return &SyncResult{Status: SyncStatusCleaned, Detail: detail}, nil
		}
	}
	return &SyncResult{Status: SyncStatusCleaned, Detail: fmt.Sprintf("merged branch %s removed, now on %s", currentBranch, defaultBranch)}, nil
}

// realignDefaultBranch resets the default branch to its remote after a failed
// fast-forward, and returns a detail message when it leaves the branch alone.
// It never resets a default branch that holds commits the remote does not have:
// those exist nowhere else, so discarding them would lose work.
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
	if err := hardReset(ctx, repoPath, remote); err != nil {
		return fmt.Sprintf("checked out %s, could not update: %s", defaultBranch, err)
	}
	return ""
}
