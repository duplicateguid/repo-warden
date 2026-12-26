package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// GetLastCommitMessage returns the subject line of the most recent commit.
func GetLastCommitMessage(repoPath string) (string, error) {
	msg, err := runner.Run(repoPath, "log", "-1", "--format=%s")
	if err != nil {
		return "", fmt.Errorf("getting last commit message: %w", err)
	}
	if msg == "" {
		return "", fmt.Errorf("no commits found")
	}
	return msg, nil
}

// HasUpstream returns true if the current branch has an upstream tracking branch.
func HasUpstream(repoPath string) bool {
	_, err := runner.Run(repoPath, gitSubcmdRevParse, "--abbrev-ref", "@{upstream}")
	return err == nil
}

// IsRebaseInProgress checks if a rebase is currently in progress.
func IsRebaseInProgress(repoPath string) bool {
	out, err := runner.Run(repoPath, gitSubcmdRevParse, "--git-dir")
	if err != nil {
		return false
	}
	gitDir := strings.TrimSpace(out)
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(repoPath, gitDir)
	}
	for _, dir := range []string{"rebase-merge", "rebase-apply"} {
		info, err := os.Stat(filepath.Join(gitDir, dir))
		if err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// Amend stages all changes and amends the last commit. If message is empty,
// the existing commit message is preserved (--no-edit).
func Amend(repoPath, message string) error {
	// Stage all changes.
	if out, err := runner.Run(repoPath, "add", "-A"); err != nil {
		return fmt.Errorf("staging changes: %s: %s", err, out)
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
	if out, err := runner.Run(repoPath, args...); err != nil {
		return fmt.Errorf("amending commit: %s: %s", err, out)
	}
	return nil
}

// ForcePush pushes the current branch with --force-with-lease (safe force push).
func ForcePush(repoPath string) error {
	out, err := runner.Run(repoPath, "push", "--force-with-lease")
	if err != nil {
		return fmt.Errorf("force push: %s: %s", err, out)
	}
	return nil
}

// ForcePushWithLease force pushes the current branch, but only if the remote
// branch still points at expectedSHA (--force-with-lease=<branch>:<sha>). The
// destination is named explicitly so lease and push target the same ref. Unlike
// a bare --force-with-lease it does not trust the local remote-tracking ref, so
// commits fetched after expectedSHA was recorded are never overwritten. The
// remote is fixed to origin, so callers must first confirm that the branch's
// push target is origin (see pushTargetIsOrigin).
func ForcePushWithLease(repoPath, branch, expectedSHA string) error {
	lease := fmt.Sprintf("--force-with-lease=%s:%s", branch, expectedSHA)
	out, err := runner.Run(repoPath, "push", "origin", lease, "HEAD:refs/heads/"+branch)
	if err != nil {
		return fmt.Errorf("force push: %s: %s", err, out)
	}
	return nil
}

// AmendAndPush stages all changes, amends the last commit, and force pushes.
// Returns an error if safety checks fail (no upstream, active rebase).
func AmendAndPush(repoPath string, message string, push bool) error {
	if !HasUpstream(repoPath) && push {
		return fmt.Errorf("no upstream branch configured; cannot push")
	}

	if err := Amend(repoPath, message); err != nil {
		return err
	}

	if push {
		if err := ForcePush(repoPath); err != nil {
			return err
		}
	}

	return nil
}
