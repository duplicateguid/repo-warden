package scanner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const gitDirName = ".git"

// Directories to skip during scanning.
var ignoreDirs = map[string]bool{
	"node_modules": true,
	"vendor":       true,
	".cache":       true,
	".npm":         true,
	".pnpm":        true,
	"__pycache__":  true,
	".venv":        true,
	"venv":         true,
	".tox":         true,
	"dist":         true,
	"build":        true,
	".gradle":      true,
	".m2":          true,
	"target":       true,
}

// shouldSkipDir returns true if the directory should be skipped during scanning.
func shouldSkipDir(name string) bool {
	if name == "." || name == gitDirName {
		return false
	}
	if strings.HasPrefix(name, ".") {
		return true
	}
	return ignoreDirs[name]
}

// gitEntryKind classifies the `.git` entry inside a directory using a single
// os.Stat call, avoiding the redundant stats that separate isGitRepo and
// isWorktree checks would incur on every directory visited during a scan.
type gitEntryKind int

const (
	gitEntryNone     gitEntryKind = iota // no .git entry
	gitEntryRepo                         // .git is a directory → standalone repo
	gitEntryWorktree                     // .git is a gitlink file → linked worktree
	gitEntryOther                        // .git exists but is neither (e.g. plain file)
)

// classifyGitEntry stats path/.git exactly once and reports what kind of git
// entry (if any) it represents.
func classifyGitEntry(path string) gitEntryKind {
	gitPath := filepath.Join(path, gitDirName)
	info, err := os.Stat(gitPath)
	if err != nil {
		return gitEntryNone
	}
	if info.IsDir() {
		return gitEntryRepo
	}
	data, err := os.ReadFile(gitPath)
	if err != nil {
		return gitEntryOther
	}
	if strings.HasPrefix(strings.TrimSpace(string(data)), "gitdir:") {
		return gitEntryWorktree
	}
	return gitEntryOther
}

// isGitRepo checks if the given directory contains a .git subdirectory.
func isGitRepo(path string) bool {
	return classifyGitEntry(path) == gitEntryRepo
}

// isWorktree reports whether path is a linked git worktree, identified by a
// .git *file* (a gitlink) rather than a .git directory. Linked worktrees are
// surfaced under their parent repository, so they must not be registered as
// standalone top-level repos.
func isWorktree(path string) bool {
	return classifyGitEntry(path) == gitEntryWorktree
}

// ErrRootUnavailable reports a scan root that does not exist or is not a
// directory. Callers must treat it differently from "scanned, found nothing":
// pruning tracked repos against an unavailable root (a typo, an unmounted
// drive) would silently forget every repo under it.
var ErrRootUnavailable = errors.New("scan root does not exist or is not a directory")

// Scan recursively walks root and returns paths of directories that are git repos.
// A root that is missing or not a directory fails with ErrRootUnavailable.
func Scan(root string) ([]string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if info, statErr := os.Stat(absRoot); statErr != nil || !info.IsDir() {
		return nil, fmt.Errorf("%w: %s", ErrRootUnavailable, absRoot)
	}

	repos := make([]string, 0, 64)
	err = filepath.WalkDir(absRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}

		if shouldSkipDir(d.Name()) {
			return filepath.SkipDir
		}

		if d.Name() == gitDirName {
			return nil
		}

		// Classify the .git entry with a single stat. Linked worktrees are
		// listed under their parent repo, so skip their subtree without
		// registering them as standalone repos.
		switch classifyGitEntry(path) {
		case gitEntryWorktree:
			return filepath.SkipDir
		case gitEntryRepo:
			repos = append(repos, path)
			return filepath.SkipDir
		case gitEntryNone, gitEntryOther:
			// Not a repo boundary; keep descending.
		}

		return nil
	})

	return repos, err
}
