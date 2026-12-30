package security

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	gitBinary = "git"

	// fixBranchPrefix starts the name of every branch the fix workflow creates.
	// Together with git's own worktree list it identifies a worktree as ours.
	fixBranchPrefix = "security/fix-cves-"

	fixBranchRef = "refs/heads/" + fixBranchPrefix

	// fixLockReason is the reason of the lock a fix run holds on its worktree.
	// It also tells that lock from one the user made.
	fixLockReason = "Arcanum security fix in progress"
	// porcelainWorktreePrefix starts the line of `git worktree list
	// --porcelain` that names a worktree.
	porcelainWorktreePrefix = "worktree "

	// notARepository starts git's answer that a directory is in no repository.
	notARepository = "fatal: not a git repository"
	// untranslatedMessages keeps git's messages in English, where they can be
	// told apart.
	untranslatedMessages = "LC_ALL=C"
)

// worktreeCommandTimeout bounds a git command that reads or changes the list of
// worktrees. It is a variable only for tests, which cannot wait that long.
var worktreeCommandTimeout = 30 * time.Second

// errForeignWorktree marks a path the fix workflow must not delete.
var errForeignWorktree = errors.New("not a security-fix worktree of this repository created by Arcanum")

// removeFixWorktree deletes a worktree left by an earlier fix run. The path is
// derived from the repository's name, so anything may be there: it is deleted
// only when git lists it as a worktree of repoPath on a fix branch. Git does
// the deleting, because it also refuses when the directory no longer belongs
// to the worktree registered at that path.
func removeFixWorktree(ctx context.Context, repoPath, worktreePath string) error {
	owned, err := isFixWorktree(ctx, repoPath, worktreePath)
	if err != nil {
		return err
	}
	if !owned {
		return fmt.Errorf("%s already exists and is %w; move or delete it, then try again", worktreePath, errForeignWorktree)
	}
	// A run that was cut short leaves its lock, which would stop the removal.
	if err := unlockFixWorktree(ctx, worktreePath); err != nil {
		return err
	}
	cmd := fmt.Sprintf("git worktree remove %s --force", shellQuote(worktreePath))
	if out, err := runCommand(ctx, repoPath, cmd, worktreeCommandTimeout); err != nil {
		return fmt.Errorf("git worktree remove failed: %s (%w)", out, err)
	}
	return nil
}

// lockFixWorktree locks the worktree a fix run works in. The agent of a fix run
// is not in the session registry, so the lock is what keeps a worktree prune,
// Arcanum's or the user's, from removing the worktree under it.
func lockFixWorktree(ctx context.Context, repoPath, worktreePath string) error {
	cmd := fmt.Sprintf("git worktree lock --reason %s %s", shellQuote(fixLockReason), shellQuote(worktreePath))
	if out, err := runCommand(ctx, repoPath, cmd, worktreeCommandTimeout); err != nil {
		return fmt.Errorf("git worktree lock failed: %s (%w)", out, err)
	}
	return nil
}

// unlockFixWorktree removes the lock lockFixWorktree put on a worktree. A
// worktree that is not locked, or that someone else locked, is left as it is.
func unlockFixWorktree(ctx context.Context, worktreePath string) error {
	if !lockedByFix(ctx, worktreePath) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, worktreeCommandTimeout)
	defer cancel()
	out, err := boundedCommand(ctx, worktreePath, gitBinary, "worktree", "unlock", worktreePath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git worktree unlock failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return nil
}

// lockedByFix reports whether git lists the worktree at worktreePath as locked
// with the reason a fix run gives. It is false when git cannot say.
func lockedByFix(ctx context.Context, worktreePath string) bool {
	target, err := os.Stat(worktreePath)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, worktreeCommandTimeout)
	defer cancel()
	out, err := boundedCommand(ctx, worktreePath, gitBinary, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return false
	}
	for _, path := range fixLockedPaths(string(out)) {
		if info, statErr := os.Stat(path); statErr == nil && os.SameFile(info, target) {
			return true
		}
	}
	return false
}

// fixLockedPaths extracts from `git worktree list --porcelain` output the
// paths of the worktrees locked with the reason a fix run gives.
func fixLockedPaths(porcelain string) []string {
	var paths []string
	current := ""
	for _, line := range strings.Split(porcelain, "\n") {
		line = strings.TrimRight(line, "\r")
		if path, ok := strings.CutPrefix(line, porcelainWorktreePrefix); ok {
			current = path
			continue
		}
		if line == "locked "+fixLockReason {
			paths = append(paths, current)
		}
	}
	return paths
}

// isFixWorktree reports whether worktreePath is registered with the repository
// at repoPath and has a fix branch checked out. A symlink at worktreePath never
// is one, wherever it points: following it would hand another worktree to the
// caller.
func isFixWorktree(ctx context.Context, repoPath, worktreePath string) (bool, error) {
	target, err := os.Lstat(worktreePath)
	if err != nil {
		return false, fmt.Errorf("checking worktree: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, worktreeCommandTimeout)
	defer cancel()
	out, err := boundedCommand(ctx, repoPath, gitBinary, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return false, fmt.Errorf("listing worktrees: %w", err)
	}

	for _, path := range fixWorktreePaths(string(out)) {
		// Compared by identity: git reports resolved paths, ours may go
		// through a symlinked parent directory.
		if info, statErr := os.Stat(path); statErr == nil && os.SameFile(info, target) {
			return hasFixCheckout(ctx, worktreePath, target)
		}
	}
	return false, nil
}

// hasFixCheckout reports whether the directory is itself checked out on a fix
// branch. Git's worktree list is keyed by path, so it still names a worktree
// whose directory has since been replaced by something else. Only git's answer
// that the directory is in no repository says no; a git that failed otherwise,
// or was stopped, said nothing, which is an error.
func hasFixCheckout(ctx context.Context, dir string, target os.FileInfo) (bool, error) {
	// A file is no checkout, and git cannot be run in one.
	if !target.IsDir() {
		return false, nil
	}
	cmd := boundedCommand(ctx, dir, gitBinary, "rev-parse",
		"--show-toplevel", "--symbolic-full-name", "HEAD")
	cmd.Env = append(os.Environ(), untranslatedMessages)
	out, err := cmd.Output()
	if err != nil {
		return false, checkoutFailure(err)
	}
	top, branch, found := strings.Cut(strings.TrimSpace(string(out)), "\n")
	info, err := os.Stat(strings.TrimRight(top, "\r"))
	return found && err == nil && os.SameFile(info, target) &&
		strings.HasPrefix(branch, fixBranchRef), nil
}

// checkoutFailure returns why a check of a checkout did not answer, or nil when
// git answered that the directory is in no repository.
func checkoutFailure(err error) error {
	said := ""
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		said = strings.TrimSpace(string(exit.Stderr))
	}
	if strings.HasPrefix(said, notARepository) {
		return nil
	}
	return fmt.Errorf("checking the worktree's branch: %s (%w)", said, err)
}

// fixWorktreePaths extracts from `git worktree list --porcelain` output the
// paths of the worktrees that have a fix branch checked out.
func fixWorktreePaths(porcelain string) []string {
	var paths []string
	current := ""
	for _, line := range strings.Split(porcelain, "\n") {
		line = strings.TrimRight(line, "\r")
		if path, ok := strings.CutPrefix(line, porcelainWorktreePrefix); ok {
			current = path
			continue
		}
		if strings.HasPrefix(line, "branch "+fixBranchRef) {
			paths = append(paths, current)
		}
	}
	return paths
}
