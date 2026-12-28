package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

func parseBranch(ctx context.Context, repoPath string) (string, error) {
	branch, err := runner.Run(ctx, repoPath, gitSubcmdRevParse, "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("getting branch: %w", err)
	}
	return branch, nil
}

func parseAheadBehind(ctx context.Context, repoPath string) (ahead, behind int) {
	ahead, behind, _ = aheadBehind(ctx, repoPath)
	return ahead, behind
}

// aheadBehind counts the commits against the upstream of HEAD. ok is false,
// with both counts zero, when there is no upstream or git cannot compare.
func aheadBehind(ctx context.Context, repoPath string) (ahead, behind int, ok bool) {
	upstream, upErr := runner.Run(ctx, repoPath, gitSubcmdRevParse, "--abbrev-ref", "@{upstream}")
	if upErr != nil || upstream == "" {
		return 0, 0, false
	}
	revList, rlErr := runner.Run(ctx, repoPath, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	if rlErr != nil {
		return 0, 0, false
	}
	parts := strings.Fields(revList)
	if len(parts) != 2 {
		return 0, 0, false
	}
	ahead, aheadErr := strconv.Atoi(parts[0])
	behind, behindErr := strconv.Atoi(parts[1])
	return ahead, behind, aheadErr == nil && behindErr == nil
}

func Fetch(ctx context.Context, repoPath string) error {
	out, err := runner.Run(ctx, repoPath, "fetch", "--all")
	if err != nil {
		return fmt.Errorf(gitOutputErrorFormat, err, out)
	}
	return nil
}

func Pull(ctx context.Context, repoPath string) error {
	// Fetch all remotes with prune to update tracking branches and remove stale ones.
	if out, err := runner.Run(ctx, repoPath, "fetch", "--all", "--prune"); err != nil {
		return fmt.Errorf(gitOutputErrorFormat, err, out)
	}
	out, err := runner.Run(ctx, repoPath, "pull")
	if err != nil {
		return fmt.Errorf(gitOutputErrorFormat, err, out)
	}
	return nil
}
