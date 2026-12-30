package git

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	gitSubcmdLsFiles = "ls-files"
	flagNul          = "-z"
	// literalPath is the start of a pathspec that names one path from the top of
	// the repository, whatever characters it has.
	literalPath = ":(top,literal)"
)

// conflictCopySuffix is what a rebase adds to the path of a file of the new base
// that conflicts with a directory of a replayed commit, to move it aside: git
// calls that side HEAD. The other side gets the hash and the subject of the
// commit, which cannot be told before the rebase.
const conflictCopySuffix = "~HEAD"

// pathBatch keeps the arguments of one command below the system's limit.
const pathBatch = 100

// untrackedAt returns the untracked files, ignored or not, that are at one of the
// paths or in the place of a directory above one. For a file in an untracked
// repository inside this one it returns the directory of that repository, since
// git lists nothing below it.
func untrackedAt(ctx context.Context, repoPath string, paths []string) ([]string, error) {
	var occupied, nested, untracked []string
	for _, name := range paths {
		if at := occupant(repoPath, name); at != "" {
			occupied = append(occupied, at)
			nested = append(nested, repositoriesAbove(repoPath, at)...)
		}
	}
	for batch := range slices.Chunk(sortedOnce(occupied), pathBatch) {
		found, err := untrackedFiles(ctx, repoPath, batch...)
		if err != nil {
			return nil, err
		}
		for _, name := range found {
			untracked = append(untracked, strings.TrimSuffix(name, "/"))
		}
	}
	// One at a time: git does not list a repository when it is also asked for a
	// path below it.
	for _, dir := range sortedOnce(nested) {
		found, err := untrackedFiles(ctx, repoPath, dir)
		if err != nil {
			return nil, err
		}
		// Where git tracks files in the directory, it lists the others instead.
		if slices.Contains(found, dir+"/") {
			untracked = append(untracked, dir)
		}
	}
	return sortedOnce(untracked), nil
}

// conflictCopies returns where git can write such a copy for one of the writes:
// beside its path, and beside each directory above it, which can be a file on the
// other side.
func conflictCopies(writes []write) []string {
	var copies []string
	for _, w := range writes {
		for _, name := range append(directoriesAbove(w.path), w.path) {
			copies = append(copies, name+conflictCopySuffix)
		}
	}
	return sortedOnce(copies)
}

// sortedOnce sorts names in place and returns each of them once.
func sortedOnce(names []string) []string {
	slices.Sort(names)
	return slices.Compact(names)
}

// untrackedFiles lists the untracked files, ignored or not, that are at or below
// the names. A repository is listed as its directory, with a slash at the end.
func untrackedFiles(ctx context.Context, repoPath string, names ...string) ([]string, error) {
	args := []string{gitSubcmdLsFiles, "--others", flagNul, endOfOptions}
	for _, name := range names {
		args = append(args, literalPath+name)
	}
	out, err := answer(ctx, repoPath, args...)
	if err != nil {
		return nil, fmt.Errorf("looking for untracked files: %w: %s", err, out)
	}
	return nulSeparated(out), nil
}

// repositoriesAbove returns the directories above name, below the top of the
// repository, that are a repository themselves.
func repositoriesAbove(repoPath, name string) []string {
	var dirs []string
	for _, dir := range directoriesAbove(name) {
		if _, err := os.Lstat(filepath.Join(repoPath, dir, ".git")); err == nil {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// directoriesAbove returns the directories that name is in, below the top of the
// repository.
func directoriesAbove(name string) []string {
	var dirs []string
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		dirs = append(dirs, dir)
	}
	return dirs
}

// nulSeparated splits what git printed with -z into its entries.
func nulSeparated(out string) []string {
	out = strings.TrimSuffix(out, "\x00")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\x00")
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
