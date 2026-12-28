package git

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	stashMessage   = "arcanum-auto-stash"
	gitSubcmdStash = "stash"
	stashList      = "list"

	// Another process that takes an entry off the stash can remove ours by
	// mistake and put it back, as drop does, so one that must be there is looked
	// for more than once.
	stashLookups    = 4
	stashLookupWait = 50 * time.Millisecond
)

// autoStash is an entry of the stash that holds what a sync put aside.
//
// Every worktree of a repository shares one stash, and any of them, or the
// user, may push to it at any time. The position of an entry therefore says
// nothing about whose it is. The message names it, being different for each
// push, and the SHA is what it is restored from.
type autoStash struct {
	message string
	// sha is empty when the entry could not be looked up.
	sha string
}

func newAutoStash() *autoStash {
	return &autoStash{message: stashMessage + " " + rand.Text()}
}

// strandedError says that the user's uncommitted changes are in a stash and not
// in the working tree.
type strandedError struct {
	stash autoStash
	err   error
}

func (e *strandedError) Error() string {
	if e.stash.sha == "" {
		return fmt.Sprintf("your uncommitted changes may be in a stash; look for %q in `git stash list`: %s", e.stash.message, e.err)
	}
	return fmt.Sprintf("your uncommitted changes are in a stash; restore them with `git stash apply %s`: %s", e.stash.sha, e.err)
}

func (e *strandedError) Unwrap() error { return e.err }

// stashChanges runs `git stash push -u` to put all uncommitted changes aside,
// untracked files included. It returns nil when there were none.
//
// On an error the changes are in the working tree, unless it is a
// *strandedError. Git stores the entry first and then clears the working tree,
// so a push that fails or is stopped can have done the one and not the other.
func stashChanges(ctx context.Context, repoPath string) (*autoStash, error) {
	release, err := lockStash(ctx, repoPath, false)
	if err != nil {
		return nil, err
	}
	s := newAutoStash()
	out, err := run(ctx, repoPath, gitSubcmdStash, "push", "-u", "-m", s.message)
	release()
	ctx = context.WithoutCancel(ctx)
	if err != nil {
		err = fmt.Errorf("git stash push: %w: %s", err, out)
		return nil, errors.Join(err, s.undo(ctx, repoPath))
	}
	if !strings.Contains(out, s.message) {
		// Git names the entry it stored, in every language, so there is none.
		return nil, nil
	}
	if err := s.find(ctx, repoPath); err != nil {
		return nil, &strandedError{stash: *s, err: err}
	}
	if s.sha == "" {
		return nil, &strandedError{stash: *s, err: errors.New("the stash that was just stored is not in the list")}
	}
	return s, nil
}

// find looks the entry up by its message and sets sha, which stays empty when
// it is not in the stash.
func (s *autoStash) find(ctx context.Context, repoPath string) error {
	for attempt := range stashLookups {
		if attempt > 0 {
			time.Sleep(stashLookupWait)
		}
		entries, err := listStash(ctx, repoPath)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if strings.HasSuffix(entry.message, s.message) {
				s.sha = entry.sha
				return nil
			}
		}
	}
	return nil
}

// listStash returns the entries of the stash, newest first, so that the index
// of one is its n in stash@{n}. That holds only until someone changes the stash.
func listStash(ctx context.Context, repoPath string) ([]autoStash, error) {
	out, err := run(ctx, repoPath, gitSubcmdStash, stashList, "--format=%H %gs")
	if err != nil {
		return nil, fmt.Errorf("git stash list: %w: %s", err, out)
	}
	var entries []autoStash
	for line := range strings.Lines(out) {
		sha, message, _ := strings.Cut(strings.TrimSpace(line), " ")
		entries = append(entries, autoStash{sha: sha, message: message})
	}
	return entries, nil
}

// undo puts the changes back after a failed push. When the entry was not
// stored, the working tree still has them and is not touched.
func (s *autoStash) undo(ctx context.Context, repoPath string) error {
	if err := s.find(ctx, repoPath); err != nil {
		return &strandedError{stash: *s, err: fmt.Errorf("could not tell whether the stash was stored: %w", err)}
	}
	if s.sha == "" {
		return nil
	}
	err := s.finish(ctx, repoPath)
	if err == nil {
		err = s.pop(ctx, repoPath)
	}
	if err != nil {
		return &strandedError{stash: *s, err: err}
	}
	return nil
}

// finish clears the working tree of what the entry holds, as the push would
// have, so that the entry can be restored. It clears nothing else.
func (s *autoStash) finish(ctx context.Context, repoPath string) error {
	if err := s.holdsTrackedChanges(ctx, repoPath); err != nil {
		return err
	}
	if err := hardReset(ctx, repoPath, gitRefHead); err != nil {
		return err
	}
	return s.clearUntracked(ctx, repoPath)
}

// clearUntracked deletes the untracked files that the entry holds.
func (s *autoStash) clearUntracked(ctx context.Context, repoPath string) error {
	// The third parent has them, and exists only if there are any.
	tree, err := run(ctx, repoPath, "ls-tree", "-r", "-z", "--full-tree", s.sha+"^3")
	if err != nil {
		return onlyInterrupted(err)
	}
	blobs := map[string]string{}
	for _, entry := range strings.Split(tree, "\x00") {
		meta, path, _ := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		info, err := os.Lstat(filepath.Join(repoPath, path))
		if err != nil || len(fields) != 3 {
			continue
		}
		switch blob := fields[2]; {
		case info.Mode().IsRegular():
			blobs[path] = blob
		case info.Mode()&fs.ModeSymlink != 0:
			if err := removeStashedLink(ctx, repoPath, path, blob); err != nil {
				return err
			}
		}
	}
	return removeStashed(ctx, repoPath, blobs)
}

// removeStashedLink deletes a symbolic link that still has the target it was
// stashed with, which is what its blob holds.
func removeStashedLink(ctx context.Context, repoPath, path, blob string) error {
	name := filepath.Join(repoPath, path)
	target, err := os.Readlink(name)
	if err != nil {
		return err
	}
	stashed, err := run(ctx, repoPath, "cat-file", "blob", blob)
	if err != nil {
		return fmt.Errorf("comparing with the stash: %w: %s", err, stashed)
	}
	if stashed != target {
		return nil
	}
	return os.Remove(name)
}

// holdsTrackedChanges fails when a tracked file is neither as committed nor as
// stashed. It was edited since, and a reset would lose that.
func (s *autoStash) holdsTrackedChanges(ctx context.Context, repoPath string) error {
	changed, err := changedFiles(ctx, repoPath, gitRefHead)
	if err != nil {
		return err
	}
	unstashed, err := changedFiles(ctx, repoPath, s.sha)
	if err != nil {
		return err
	}
	for path := range changed {
		if unstashed[path] {
			return fmt.Errorf("%s has changes that are not in the stash", path)
		}
	}
	return nil
}

// changedFiles returns the files in the working tree whose content is not that
// of commit. One that is missing has no content to lose, and submodules are not
// part of a stash.
func changedFiles(ctx context.Context, repoPath, commit string) (map[string]bool, error) {
	out, err := run(ctx, repoPath, "diff", "--name-status", "-z", "--no-renames", "--ignore-submodules=all", commit, endOfOptions)
	if err != nil {
		return nil, fmt.Errorf("comparing with %s: %w: %s", commit, err, out)
	}
	files := map[string]bool{}
	for pair := range slices.Chunk(strings.Split(out, "\x00"), 2) {
		if len(pair) == 2 && pair[0] != "D" {
			files[pair[1]] = true
		}
	}
	return files, nil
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

// pop restores the entry and takes it off the stash. It is applied by its SHA:
// `git stash pop` takes a position, which can be someone else's entry by the
// time git gets to it.
func (s *autoStash) pop(ctx context.Context, repoPath string) error {
	out, err := run(ctx, repoPath, gitSubcmdStash, "apply", s.sha)
	if err != nil {
		return fmt.Errorf("git stash apply: %w: %s", err, out)
	}
	s.drop(ctx, repoPath)
	return nil
}

var fullSHA = regexp.MustCompile(`\b[0-9a-f]{40,64}\b`)

// drop takes the entry off the stash once its changes are back. Git can only do
// that by position, so when someone else pushed in between, what it dropped is
// put back and ours is looked for again. An entry that stays after all is one
// too many, which loses nothing.
func (s *autoStash) drop(ctx context.Context, repoPath string) {
	release, err := lockStash(ctx, repoPath, true)
	if err != nil {
		return
	}
	defer release()
	for attempt := range stashLookups {
		if attempt > 0 {
			time.Sleep(stashLookupWait)
		}
		entries, err := listStash(ctx, repoPath)
		if err != nil {
			return
		}
		at := slices.IndexFunc(entries, func(entry autoStash) bool { return entry.sha == s.sha })
		if at < 0 {
			return
		}
		out, err := run(ctx, repoPath, gitSubcmdStash, "drop", fmt.Sprintf("stash@{%d}", at))
		if err != nil && !boundedexec.Interrupted(err) {
			// Someone else may have the stash locked.
			continue
		}
		dropped := fullSHA.FindString(out)
		if err != nil || dropped == "" || dropped == s.sha {
			return
		}
		message, _ := run(ctx, repoPath, "log", "-1", "--format=%s", dropped)
		_, _ = run(ctx, repoPath, gitSubcmdStash, "store", "-m", message, dropped)
	}
}

// restoreStash gives the user's changes back at the end of a sync, however it
// ended, and returns what the sync is to return.
func restoreStash(ctx context.Context, repoPath string, s *autoStash, result *SyncResult, err error) (*SyncResult, error) {
	popErr := s.pop(context.WithoutCancel(ctx), repoPath)
	if popErr == nil || (err == nil && !boundedexec.Interrupted(popErr)) {
		// #97 decides how a sync that went well reports changes that conflict
		// with what it brought in.
		return result, err
	}
	return nil, errors.Join(err, &strandedError{stash: *s, err: popErr})
}
