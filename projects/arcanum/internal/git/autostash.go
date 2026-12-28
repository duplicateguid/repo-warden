package git

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"regexp"
	"strings"
)

const (
	// autoStashRefs is where the changes that a sync puts aside are kept.
	//
	// It is not refs/stash, which every worktree of the repository and the user
	// share. Git can only take an entry off that by its position, which is someone
	// else's entry once they push. A ref of its own is deleted by name. An entry
	// that could not be restored is moved to refs/stash, where the user looks.
	autoStashRefs = "refs/arcanum/autostash/"

	stashMessage        = "arcanum-auto-stash"
	gitSubcmdStash      = "stash"
	stashList           = "list"
	stashApply          = "apply"
	gitSubcmdUpdateRef  = "update-ref"
	gitSubcmdForEachRef = "for-each-ref"
)

// stashState is how far the working tree has got with being put aside.
type stashState int

const (
	// stashStored: the working tree still has the changes too.
	stashStored stashState = iota
	// stashClearing: the working tree has some of them, if the reset was stopped.
	stashClearing
	// stashCleared: only the stash has them.
	stashCleared
)

// autoStash holds what a sync put aside: a commit such as `git stash` makes, and
// a ref that keeps it.
type autoStash struct {
	ref     string
	sha     string
	state   stashState
	release func()
}

// newAutoStash stores the uncommitted changes to tracked files, staged or not,
// and leaves the working tree as it is. It returns nil when there are none. The
// caller has to call release.
func newAutoStash(ctx context.Context, repoPath string) (*autoStash, error) {
	release, err := holdStashes(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	s := &autoStash{release: release}
	if err := s.store(ctx, repoPath); err != nil || s.sha == "" {
		release()
		return nil, err
	}
	return s, nil
}

// shaLine is a line that is the name of a commit and nothing else.
var shaLine = regexp.MustCompile(`(?m)^[0-9a-f]{40,64}$`)

// store sets sha and ref, unless there is nothing to store.
func (s *autoStash) store(ctx context.Context, repoPath string) error {
	id := rand.Text()
	out, err := run(ctx, repoPath, gitSubcmdStash, "create", stashMessage+" "+id)
	if err != nil {
		return fmt.Errorf("git stash create: %w: %s", err, out)
	}
	// Git may warn about line endings as well. It names no commit when there was
	// nothing to store.
	sha := shaLine.FindString(out)
	if sha == "" {
		return nil
	}
	ref := autoStashRefs + id
	// The empty value has git refuse to overwrite a ref.
	if out, err := run(ctx, repoPath, gitSubcmdUpdateRef, ref, sha, ""); err != nil {
		return fmt.Errorf("keeping the stash: %w: %s", err, out)
	}
	s.ref, s.sha = ref, sha
	return nil
}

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
		// A sync of another worktree is at work, and they can be its own.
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
		Status: SyncStatusUnrestored,
		Detail: fmt.Sprintf("not synced: an earlier sync of this repository or a worktree of it was cut off and may not have given uncommitted changes back. A stash has them: %s", strings.Join(names, ", ")),
	}, nil
}
