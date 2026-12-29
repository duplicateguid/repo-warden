package git

// This file can be deleted, with stash_recovery_lock_*.go and the call in
// SyncRepo, once nobody updates from a version whose syncs still stashed (before
// ADR 026). It gives back what such a sync left behind when it was killed.
// Nothing makes such a stash any more.

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// autoStashRefs is where those syncs kept the changes that they put aside.
	autoStashRefs = "refs/arcanum/autostash/"

	stashMessage        = "arcanum-auto-stash"
	gitSubcmdStash      = "stash"
	stashList           = "list"
	gitSubcmdUpdateRef  = "update-ref"
	gitSubcmdForEachRef = "for-each-ref"
)

// autoStash is what such a sync put aside: a commit such as `git stash` makes, and
// a ref that keeps it.
type autoStash struct{ ref, sha string }

// shaLine is a line that is the name of a commit and nothing else.
var shaLine = regexp.MustCompile(`(?m)^[0-9a-f]{40,64}$`)

// drop deletes the ref once the changes are elsewhere. When that fails, the next
// sync takes the entry for one that was left behind, which loses nothing.
func (s *autoStash) drop(ctx context.Context, repoPath string) {
	if out, err := run(ctx, repoPath, gitSubcmdUpdateRef, "-d", s.ref, s.sha); err != nil {
		log.Printf("%s: %s is no longer needed but could not be deleted, so the next sync will report it: %v: %s", repoPath, s.ref, err, out)
	}
}

// keep moves the entry to the user's stash, and returns the name to restore it
// by. That is its own ref if the stash does not take it.
func (s *autoStash) keep(ctx context.Context, repoPath string) string {
	subject, err := run(ctx, repoPath, "log", "-1", "--format=%s", s.sha)
	if err != nil {
		subject = stashMessage
	}
	if out, err := run(ctx, repoPath, gitSubcmdStash, "store", "-m", subject, s.sha); err != nil {
		log.Printf("%s: %s could not be moved to the stash: %v: %s", repoPath, s.ref, err, out)
		return s.ref
	}
	s.drop(ctx, repoPath)
	return s.sha
}

// listAutoStashes returns the entries that syncs of any worktree have stored.
func listAutoStashes(ctx context.Context, repoPath string) ([]autoStash, error) {
	out, err := answer(ctx, repoPath, gitSubcmdForEachRef, "--format=%(objectname) %(refname)", autoStashRefs)
	if err != nil {
		return nil, fmt.Errorf("listing the auto-stashes: %w: %s", err, out)
	}
	var stashes []autoStash
	for line := range strings.Lines(out) {
		// Anything else is not an entry, whatever put it there.
		sha, ref, _ := strings.Cut(strings.TrimSpace(line), " ")
		if shaLine.MatchString(sha) && strings.HasPrefix(ref, autoStashRefs) {
			stashes = append(stashes, autoStash{ref: ref, sha: sha})
		}
	}
	return stashes, nil
}

// recoverStashes moves what earlier syncs left behind, because their process was
// killed, to the user's stash. It returns a result that says so, or nil when
// there is nothing.
//
// It does not restore anything: the entry can be of another worktree, or of a
// branch that has moved on.
func recoverStashes(ctx context.Context, repoPath string) (*SyncResult, error) {
	stashes, err := listAutoStashes(ctx, repoPath)
	if err != nil || len(stashes) == 0 {
		return nil, onlyInterrupted(err)
	}
	release, claimed := claimStashes(ctx, repoPath)
	if !claimed {
		// An older arc that still runs is syncing a worktree of the repository, and
		// they can be its own.
		return nil, nil
	}
	defer release()
	// Again, since a sync may have ended just now.
	if stashes, err = listAutoStashes(ctx, repoPath); err != nil || len(stashes) == 0 {
		return nil, onlyInterrupted(err)
	}
	ctx = context.WithoutCancel(ctx)
	names := make([]string, len(stashes))
	for i := range stashes {
		names[i] = "git stash apply " + stashes[i].keep(ctx, repoPath)
	}
	return &SyncResult{
		Status: SyncStatusFailed,
		Detail: fmt.Sprintf("not synced: an earlier sync of this repository or a worktree of it was cut off and may not have given uncommitted changes back. A stash has them: %s", strings.Join(names, ", ")),
	}, nil
}

// claimStashes reports whether no stash of a sync is in use in this repository, by
// the lock that a sync which stashes holds, and keeps it so until release is
// called.
func claimStashes(ctx context.Context, repoPath string) (release func(), claimed bool) {
	dir, err := gitCommonDir(ctx, repoPath)
	if err != nil {
		return nil, false
	}
	release, busy := tryLockDir(dir)
	return release, !busy
}

// gitCommonDir returns the git directory that the worktrees of a repository
// share.
func gitCommonDir(ctx context.Context, repoPath string) (string, error) {
	dir, err := run(ctx, repoPath, gitSubcmdRevParse, "--git-common-dir")
	if err != nil || filepath.IsAbs(dir) {
		return dir, err
	}
	return filepath.Join(repoPath, dir), nil
}
