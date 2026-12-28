package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	stashMessage = "arcanum-auto-stash"
	stashRef     = "refs/stash"
)

// strandedError says that the user's uncommitted changes are in a stash and not
// in the working tree.
type strandedError struct {
	stash string
	err   error
}

func (e *strandedError) Error() string {
	return fmt.Sprintf("your uncommitted changes are in a stash; restore them with `git stash apply %s`: %s", e.stash, e.err)
}

func (e *strandedError) Unwrap() error { return e.err }

// stashChanges runs `git stash push -u` to stash all uncommitted changes (including untracked files).
// Returns true if a stash was actually created.
//
// On an error the changes are in the working tree, unless it is a
// *strandedError. Git stores the entry first and then clears the working tree,
// so a push that fails or is stopped can have done the one and not the other.
func stashChanges(ctx context.Context, repoPath string) (bool, error) {
	before, err := latestStash(ctx, repoPath)
	if err != nil {
		return false, err
	}
	out, err := run(ctx, repoPath, "stash", "push", "-u", "-m", stashMessage)
	if err != nil {
		err = fmt.Errorf("git stash push: %w: %s", err, out)
		return false, errors.Join(err, undoStash(context.WithoutCancel(ctx), repoPath, before))
	}
	// "No local changes to save" means nothing was stashed.
	return !strings.Contains(out, "No local changes"), nil
}

// latestStash returns the SHA of the newest stash entry, and "" when there is
// none.
func latestStash(ctx context.Context, repoPath string) (string, error) {
	sha, err := run(ctx, repoPath, gitSubcmdRevParse, "--verify", "--quiet", stashRef)
	if err != nil {
		return "", onlyInterrupted(err)
	}
	return sha, nil
}

// undoStash puts the changes back after a failed push, when an entry was stored
// since before.
func undoStash(ctx context.Context, repoPath, before string) error {
	sha, err := latestStash(ctx, repoPath)
	if err != nil {
		return &strandedError{stash: stashRef, err: fmt.Errorf("could not tell whether the stash was stored: %w", err)}
	}
	if sha == "" || sha == before {
		return nil
	}
	subject, err := run(ctx, repoPath, "log", "-1", "--format=%s", sha)
	if err == nil && !strings.HasSuffix(subject, stashMessage) {
		// Worktrees share the stash, and this entry is someone else's.
		return nil
	}
	if err == nil {
		err = finishStash(ctx, repoPath, sha)
	}
	if err == nil {
		err = popStash(ctx, repoPath)
	}
	if err != nil {
		return &strandedError{stash: sha, err: err}
	}
	return nil
}

// finishStash clears the working tree of what the entry holds, as the push
// would have, so that the entry can be popped.
func finishStash(ctx context.Context, repoPath, sha string) error {
	if err := hardReset(ctx, repoPath, gitRefHead); err != nil {
		return err
	}
	// The third parent has the untracked files, and exists only if there are
	// any.
	tree, err := run(ctx, repoPath, "ls-tree", "-r", "-z", "--full-tree", sha+"^3")
	if err != nil {
		return onlyInterrupted(err)
	}
	blobs := map[string]string{}
	for _, entry := range strings.Split(tree, "\x00") {
		meta, path, _ := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		info, err := os.Lstat(filepath.Join(repoPath, path))
		if err == nil && info.Mode().IsRegular() && len(fields) == 3 {
			blobs[path] = fields[2]
		}
	}
	return removeStashed(ctx, repoPath, blobs)
}

// hashBatch keeps the arguments of one command below the system's limit.
const hashBatch = 100

// removeStashed deletes the files that still have the content they were stashed
// with. `git clean` would do for the push, but this runs later: a file that was
// written since then is in no stash.
func removeStashed(ctx context.Context, repoPath string, blobs map[string]string) error {
	paths := make([]string, 0, len(blobs))
	for path := range blobs {
		paths = append(paths, path)
	}
	for batch := range slices.Chunk(paths, hashBatch) {
		out, err := run(ctx, repoPath, append([]string{"hash-object", endOfOptions}, batch...)...)
		if err != nil {
			return fmt.Errorf("comparing with the stash: %w: %s", err, out)
		}
		hashes := strings.Fields(out)
		if len(hashes) != len(batch) {
			return fmt.Errorf("comparing with the stash: unexpected output: %s", out)
		}
		for i, hash := range hashes {
			if hash != blobs[batch[i]] {
				continue
			}
			if err := os.Remove(filepath.Join(repoPath, batch[i])); err != nil {
				return err
			}
		}
	}
	return nil
}

// popStash restores the most recent stash entry. Should only be called when
// stashChanges returned true.
func popStash(ctx context.Context, repoPath string) error {
	out, err := run(ctx, repoPath, "stash", "pop")
	if err != nil {
		return fmt.Errorf("git stash pop: %w: %s", err, out)
	}
	return nil
}

// restoreStash gives the user's changes back at the end of a sync, however it
// ended, and returns what the sync is to return.
func restoreStash(ctx context.Context, repoPath string, result *SyncResult, err error) (*SyncResult, error) {
	ctx = context.WithoutCancel(ctx)
	popErr := popStash(ctx, repoPath)
	if popErr == nil || (err == nil && !boundedexec.Interrupted(popErr)) {
		// #97 decides how a sync that went well reports changes that conflict
		// with what it brought in.
		return result, err
	}
	stash, _ := latestStash(ctx, repoPath)
	if stash == "" {
		stash = stashRef
	}
	return nil, errors.Join(err, &strandedError{stash: stash, err: popErr})
}
