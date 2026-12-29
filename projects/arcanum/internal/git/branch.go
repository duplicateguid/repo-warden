package git

import (
	"context"
	"fmt"
)

func parseBranch(ctx context.Context, repoPath string) (string, error) {
	branch, err := run(ctx, repoPath, gitSubcmdRevParse, "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("getting branch: %w", err)
	}
	return branch, nil
}

func Fetch(ctx context.Context, repoPath string) error {
	out, err := run(ctx, repoPath, gitSubcmdFetch, "--all")
	if err != nil {
		return fmt.Errorf(gitOutputErrorFormat, err, out)
	}
	return nil
}
