package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// markedFile is a file that git was told not to look at for changes.
type markedFile struct {
	path string
	// assumeUnchanged is for `git update-index --assume-unchanged`. Without it
	// the mark is --skip-worktree, which a sparse checkout sets.
	assumeUnchanged bool
}

// markedFiles lists the files with either mark. `git ls-files -v` shows the first
// as a lowercase letter and the second as an S.
func markedFiles(ctx context.Context, repoPath string) ([]markedFile, error) {
	out, err := answer(ctx, repoPath, gitSubcmdLsFiles, "-v", flagNul)
	if err != nil {
		return nil, fmt.Errorf("listing the files: %w: %s", err, out)
	}
	var marked []markedFile
	for _, entry := range nulSeparated(out) {
		tag, path, found := strings.Cut(entry, " ")
		if !found || tag == "" {
			continue
		}
		if hidden := unicode.IsLower(rune(tag[0])); hidden || tag == "S" {
			marked = append(marked, markedFile{path: path, assumeUnchanged: hidden})
		}
	}
	return marked, nil
}

// AssumedUnchanged lists the files marked assume-unchanged. Git reports no edit
// of such a file, and overwrites it when a rebase is aborted.
func AssumedUnchanged(ctx context.Context, repoPath string) ([]string, error) {
	marked, err := markedFiles(ctx, repoPath)
	return pathsOf(slices.DeleteFunc(marked, func(f markedFile) bool { return !f.assumeUnchanged })), err
}

// markedInPlace lists the marked files that are in the working tree. In a sparse
// checkout most of them are not.
func markedInPlace(ctx context.Context, repoPath string) ([]string, error) {
	marked, err := markedFiles(ctx, repoPath)
	return pathsOf(slices.DeleteFunc(marked, func(f markedFile) bool {
		_, statErr := os.Lstat(filepath.Join(repoPath, f.path))
		return !f.assumeUnchanged && statErr != nil
	})), err
}

func pathsOf(files []markedFile) []string {
	var paths []string
	for _, f := range files {
		paths = append(paths, f.path)
	}
	return paths
}
