package git

import (
	"context"
	"fmt"
	"os"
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

// pathBatch keeps the arguments of one command below the system's limit.
const pathBatch = 100

// untrackedAt returns the first untracked file that is at one of the paths, or
// in the place of a directory above one, and "" when there is none. The options
// are those of `git ls-files`, to pick among the untracked files.
func untrackedAt(ctx context.Context, repoPath string, paths []string, options ...string) (string, error) {
	var occupied []string
	for _, path := range paths {
		if at := occupant(repoPath, path); at != "" {
			occupied = append(occupied, literalPath+at)
		}
	}
	args := append([]string{gitSubcmdLsFiles, "--others", flagNul}, options...)
	args = append(args, endOfOptions)
	for batch := range slices.Chunk(occupied, pathBatch) {
		out, err := answer(ctx, repoPath, append(slices.Clone(args), batch...)...)
		if err != nil {
			return "", fmt.Errorf("looking for untracked files: %w: %s", err, out)
		}
		if found := nulSeparated(out); len(found) > 0 {
			return found[0], nil
		}
	}
	return "", nil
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
