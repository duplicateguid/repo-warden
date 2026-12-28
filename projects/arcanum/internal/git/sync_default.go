package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

// syncDefaultBranch handles Phase 1: fast-forward pull on default branch.
func syncDefaultBranch(ctx context.Context, repoPath, defaultBranch string) (*SyncResult, error) {
	out, pullErr := runner.Run(ctx, repoPath, "pull", "--ff-only")
	if boundedexec.Interrupted(pullErr) {
		return nil, fmt.Errorf("pull --ff-only: %w", pullErr)
	}
	if pullErr != nil {
		return &SyncResult{Status: SyncStatusSkipped, Detail: fmt.Sprintf("ff-only pull failed: %s", out)}, nil
	}
	return &SyncResult{Status: SyncStatusSynced, Detail: "fast-forwarded " + defaultBranch}, nil
}

// syncMergedBranch handles Phase 2: cleanup of a branch whose remote was pruned.
// The caller has established that the branch was pushed at some point.
func syncMergedBranch(ctx context.Context, repoPath, currentBranch, defaultBranch string) (*SyncResult, error) {
	if err := checkoutBranch(ctx, repoPath, defaultBranch); err != nil {
		return &SyncResult{Status: SyncStatusFailed, Detail: fmt.Sprintf("checkout %s: %s", defaultBranch, err)}, nil
	}
	_ = deleteLocalBranch(ctx, repoPath, currentBranch)
	if _, pullErr := runner.Run(ctx, repoPath, "pull", "--ff-only"); pullErr != nil {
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
	out, err := runner.Run(ctx, repoPath, gitRevList, "--count", remote+".."+defaultBranch)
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
