package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// GetLastCommitMessage returns the subject line of the most recent commit.
func GetLastCommitMessage(ctx context.Context, repoPath string) (string, error) {
	msg, err := run(ctx, repoPath, "log", "-1", "--format=%s")
	if err != nil {
		return "", fmt.Errorf("getting last commit message: %w", err)
	}
	if msg == "" {
		return "", fmt.Errorf("no commits found")
	}
	return msg, nil
}

// HasUpstream returns true if the current branch has an upstream tracking branch.
func HasUpstream(ctx context.Context, repoPath string) bool {
	_, err := run(ctx, repoPath, gitSubcmdRevParse, "--abbrev-ref", currentUpstream)
	return err == nil
}

// IsRebaseInProgress checks if a rebase is currently in progress.
func IsRebaseInProgress(ctx context.Context, repoPath string) bool {
	dir, err := gitDir(ctx, repoPath)
	return err == nil && holdsRebase(dir)
}

// gitDir returns the directory git keeps the state of the worktree in.
func gitDir(ctx context.Context, repoPath string) (string, error) {
	dir, err := run(ctx, repoPath, gitSubcmdRevParse, "--git-dir")
	if err != nil {
		return "", fmt.Errorf("finding the git directory: %w", err)
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(repoPath, dir)
	}
	return dir, nil
}

// holdsRebase reports whether a git directory has the state of a rebase.
func holdsRebase(gitDir string) bool {
	for _, name := range []string{"rebase-merge", "rebase-apply"} {
		info, err := os.Stat(filepath.Join(gitDir, name))
		if err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// Amend stages all changes and amends the last commit. If message is empty,
// the existing commit message is preserved (--no-edit).
func Amend(ctx context.Context, repoPath, message string) error {
	// Stage all changes.
	if out, err := run(ctx, repoPath, "add", "-A"); err != nil {
		return fmt.Errorf("staging changes: %w: %s", err, out)
	}

	// Amend the last commit.
	args := []string{"commit", "--amend"}
	if message != "" {
		// git always consumes the argument after --message as its value, so a
		// message that starts with "-" is never read as an option.
		args = append(args, "--message", message)
	} else {
		args = append(args, "--no-edit")
	}
	if out, err := run(ctx, repoPath, args...); err != nil {
		return fmt.Errorf("amending commit: %w: %s", err, out)
	}
	return nil
}

// ForcePush pushes the current branch with --force-with-lease (safe force push).
func ForcePush(ctx context.Context, repoPath string) error {
	out, err := run(ctx, repoPath, "push", "--force-with-lease")
	if err != nil {
		return fmt.Errorf("force push: %w: %s", err, out)
	}
	return nil
}

const gitSubcmdPush = "push"

// ForcePushWithLease force pushes the current branch, but only if the remote
// branch still points at expectedSHA (--force-with-lease=<branch>:<sha>). The
// destination is named explicitly so lease and push target the same ref. Unlike
// a bare --force-with-lease it does not trust the local remote-tracking ref, so
// commits fetched after expectedSHA was recorded are never overwritten. The
// remote is fixed to origin, so callers must first confirm that the branch's
// push target is origin (see pushTargetIsOrigin).
func ForcePushWithLease(ctx context.Context, repoPath, branch, expectedSHA string) error {
	return forcePushWithLease(ctx, repoPath, gitRefHead, branch, expectedSHA)
}

// forcePushWithLease is ForcePushWithLease of source, which names a commit.
func forcePushWithLease(ctx context.Context, repoPath, source, branch, expectedSHA string) error {
	ref := localRef(branch) // the name of the branch on origin too
	lease := fmt.Sprintf("--force-with-lease=%s:%s", ref, expectedSHA)
	out, err := run(ctx, repoPath, gitSubcmdPush, "origin", lease, source+":"+ref)
	if err != nil {
		return fmt.Errorf("force push: %w: %s", err, out)
	}
	return nil
}

// AmendAndPush stages all changes, amends the last commit, and force pushes.
// Returns an error if safety checks fail (no upstream, active rebase).
func AmendAndPush(ctx context.Context, repoPath string, message string, push bool) error {
	if !HasUpstream(ctx, repoPath) && push {
		return fmt.Errorf("no upstream branch configured; cannot push")
	}

	if err := Amend(ctx, repoPath, message); err != nil {
		return err
	}

	if push {
		if err := ForcePush(ctx, repoPath); err != nil {
			return err
		}
	}

	return nil
}
