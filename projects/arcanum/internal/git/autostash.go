package git

import (
	"context"
	"crypto/rand"
	"fmt"
)

// stashState is how far the working tree has got with being put aside.
type stashState int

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
