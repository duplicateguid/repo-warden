package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// clear resets the working tree to HEAD, once it is certain that the entry has
// everything the reset takes away.
func (s *autoStash) clear(ctx context.Context, repoPath string) error {
	if err := s.holdsChanges(ctx, repoPath); err != nil {
		return err
	}
	s.state = stashClearing
	if err := hardReset(ctx, repoPath, gitRefHead); err != nil {
		return err
	}
	s.state = stashCleared
	return nil
}

// holdsChanges fails when a reset would lose something that is not in the entry:
// a tracked file that was edited since, or an untracked one in the way of a
// tracked one.
func (s *autoStash) holdsChanges(ctx context.Context, repoPath string) error {
	changed, missing, err := changedFiles(ctx, repoPath, gitRefHead)
	if err != nil {
		return err
	}
	unstashed, _, err := changedFiles(ctx, repoPath, s.sha)
	if err != nil {
		return err
	}
	differs := map[string]bool{}
	for _, path := range changed {
		differs[path] = true
	}
	for _, path := range unstashed {
		if differs[path] {
			return fmt.Errorf("%s has changes that are not in the stash", path)
		}
	}
	return nothingInTheWay(ctx, repoPath, missing)
}

// changedFiles compares the tracked files in the working tree with commit, and
// returns those with other content and those that are missing. Submodules are
// not part of a stash.
func changedFiles(ctx context.Context, repoPath, commit string) (changed, missing []string, err error) {
	// The setting would have git warn in the middle of the output.
	out, err := run(ctx, repoPath, "-c", "core.safecrlf=false", "diff", "--name-status", "-z", "--no-renames", flagIgnoreSubmodules, commit, endOfOptions)
	if err != nil {
		return nil, nil, fmt.Errorf("comparing with %s: %w: %s", commit, err, out)
	}
	if out == "" {
		return nil, nil, nil
	}
	for pair := range slices.Chunk(strings.Split(strings.TrimSuffix(out, "\x00"), "\x00"), 2) {
		switch {
		case len(pair) != 2 || len(pair[0]) != 1:
			return nil, nil, fmt.Errorf("comparing with %s: unexpected output: %s", commit, out)
		case pair[0] == "D":
			missing = append(missing, pair[1])
		default:
			changed = append(changed, pair[1])
		}
	}
	return changed, missing, nil
}

// flagIgnoreSubmodules has a diff leave out what a stash leaves out.
const flagIgnoreSubmodules = "--ignore-submodules=all"

// pathBatch keeps the arguments of one command below the system's limit.
const pathBatch = 100

// nothingInTheWay fails when something untracked is where a reset writes one of
// the missing files again. Git deletes it for that, a whole directory included.
// It gets there when the user replaces a file by a directory, or a directory by
// a file, or takes a file out of the index only.
func nothingInTheWay(ctx context.Context, repoPath string, missing []string) error {
	var occupied []string
	for _, path := range missing {
		if at := occupant(repoPath, path); at != "" {
			occupied = append(occupied, ":(top,literal)"+at)
		}
	}
	for batch := range slices.Chunk(occupied, pathBatch) {
		out, err := run(ctx, repoPath, append([]string{"ls-files", "--others", "-z", endOfOptions}, batch...)...)
		if err != nil {
			return fmt.Errorf("looking for untracked files: %w: %s", err, out)
		}
		if untracked, _, _ := strings.Cut(out, "\x00"); untracked != "" {
			return fmt.Errorf("%s is not tracked, but is in the place of a tracked file", untracked)
		}
	}
	return nil
}

// occupant returns what is at path, or in the place of a directory above it, and
// "" when path is free.
func occupant(repoPath, path string) string {
	for i, r := range path + "/" {
		if r != '/' {
			continue
		}
		info, err := os.Lstat(filepath.Join(repoPath, path[:i]))
		if err != nil {
			return ""
		}
		if i == len(path) || !info.IsDir() {
			return path[:i]
		}
	}
	return ""
}

// restore puts the changes back into the working tree.
func (s *autoStash) restore(ctx context.Context, repoPath string) error {
	switch s.state {
	case stashStored:
		return nil
	case stashClearing:
		if err := s.clear(ctx, repoPath); err != nil {
			return err
		}
	case stashCleared:
	}
	return s.apply(ctx, repoPath)
}

// apply merges the changes into the working tree, and stages again what was.
func (s *autoStash) apply(ctx context.Context, repoPath string) error {
	_, err := run(ctx, repoPath, gitSubcmdStash, stashApply, "--quiet", "--index", s.sha)
	if err == nil {
		return nil
	}
	if stopped := onlyInterrupted(err); stopped != nil {
		return stopped
	}
	if conflicts := conflictsIn(ctx, repoPath); conflicts != nil {
		return conflicts
	}
	// What was staged is a patch to the index, which must fit as it is. If it
	// does not, git has changed nothing yet, and the files can still be merged.
	out, err := run(ctx, repoPath, gitSubcmdStash, stashApply, "--quiet", s.sha)
	if err == nil {
		return s.stagedIsBack(ctx, repoPath)
	}
	if conflicts := conflictsIn(ctx, repoPath); conflicts != nil {
		return conflicts
	}
	return fmt.Errorf("git stash apply: %w: %s", err, out)
}

// conflictsIn returns an error that names the files with a conflict, or nil.
func conflictsIn(ctx context.Context, repoPath string) error {
	out, err := run(ctx, repoPath, "diff", "--name-only", "-z", "--diff-filter=U")
	if err != nil {
		return fmt.Errorf("looking for conflicts: %w: %s", err, out)
	}
	if out == "" {
		return nil
	}
	files := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	return fmt.Errorf("resolve the conflicts in %s", strings.Join(files, ", "))
}

// stagedIsBack fails when the files were restored without the index and the
// index had content of its own, which the files then do not have.
func (s *autoStash) stagedIsBack(ctx context.Context, repoPath string) error {
	out, err := run(ctx, repoPath, "diff", "--name-only", flagIgnoreSubmodules, s.sha+"^2", s.sha)
	if err != nil {
		return fmt.Errorf("comparing with what was staged: %w: %s", err, out)
	}
	if out != "" {
		return errors.New("what was staged conflicts with the update, and is not staged any more")
	}
	return nil
}
