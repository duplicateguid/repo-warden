package git

import (
	"context"
	"fmt"
	"strings"
)

const stashMessage = "arcanum-auto-stash"

// stashChanges runs `git stash push -u` to stash all uncommitted changes (including untracked files).
// Returns true if a stash was actually created.
func stashChanges(ctx context.Context, repoPath string) (bool, error) {
	out, err := runner.Run(ctx, repoPath, "stash", "push", "-u", "-m", stashMessage)
	if err != nil {
		return false, fmt.Errorf("git stash push: %w: %s", err, out)
	}
	// "No local changes to save" means nothing was stashed.
	return !strings.Contains(out, "No local changes"), nil
}

// popStash restores the most recent stash entry. Should only be called when
// stashChanges returned true.
func popStash(ctx context.Context, repoPath string) error {
	out, err := runner.Run(ctx, repoPath, "stash", "pop")
	if err != nil {
		return fmt.Errorf("git stash pop: %w: %s", err, out)
	}
	return nil
}
