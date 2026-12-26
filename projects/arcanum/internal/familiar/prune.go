package familiar

import (
	"fmt"
	"path/filepath"
	"time"

	"udit.ca/arcanum/internal/git"
)

// Why a prune leaves a worktree in place.
const (
	PruneSkipSession = "a live agent session is in it"
	PruneSkipLocked  = "it is locked"
	PruneSkipDirty   = "it has uncommitted changes"
	PruneSkipNested  = "another worktree is inside it"
	// pruneSkipStateFmt takes the state of the worktree.
	pruneSkipStateFmt = "it is %s, not landed or orphaned"
)

// PlanPrune decides what a prune of one repository's worktrees removes: the
// landed and the orphaned ones. The main and bare worktrees are never
// candidates and appear in neither result. Every other worktree is either in
// remove or in skipped with the reason, in the order given. skipped is never
// nil.
//
// A worktree is kept when a live session is in it, when it is locked, when it
// has uncommitted changes, or when another worktree's directory is inside it
// (removing it would take that one's files too), whatever its state. sessions must be complete:
// the caller refuses to prune when the sessions could not all be read.
func PlanPrune(worktrees []git.WorktreeInfo, sessions []Session, now time.Time, staleAfter time.Duration) (remove []git.WorktreeInfo, skipped []PruneSkip) {
	skipped = []PruneSkip{}
	for _, wt := range worktrees {
		if wt.IsMain || wt.IsBare {
			continue
		}
		reason := pruneSkipReason(wt, sessions, now, staleAfter)
		if reason == "" && holdsAnother(wt, worktrees) {
			reason = PruneSkipNested
		}
		if reason != "" {
			skipped = append(skipped, PruneSkip{Path: wt.Path, Reason: reason})
			continue
		}
		remove = append(remove, wt)
	}
	return remove, skipped
}

// pruneSkipReason says why a linked worktree is not to be pruned, or "" when
// it is.
func pruneSkipReason(wt git.WorktreeInfo, sessions []Session, now time.Time, staleAfter time.Duration) string {
	if HasSessionIn(wt.Path, sessions) {
		return PruneSkipSession
	}
	if wt.Locked {
		return PruneSkipLocked
	}
	// Classify already keeps a dirty worktree parked or at risk. The check is
	// repeated here so that a change to the states cannot offer one to a prune.
	if wt.UncommittedChanges > 0 || wt.Status == git.StatusConflict {
		return PruneSkipDirty
	}
	state := Classify(wt, nil, now, staleAfter)
	switch state {
	case StateLanded, StateOrphaned:
		return ""
	case StateNeedsYou, StateActive, StateResting, StateAtRisk, StateParked:
		// Kept, as is a state this code does not know.
	}
	return fmt.Sprintf(pruneSkipStateFmt, state)
}

// holdsAnother reports whether the directory of another of the worktrees is
// below that of wt. Git ignores such a directory when it is in .gitignore, as
// .claude/worktrees commonly is, and would delete it with the worktree.
func holdsAnother(wt git.WorktreeInfo, worktrees []git.WorktreeInfo) bool {
	dirs := spellings(wt.Path)
	for _, other := range worktrees {
		if filepath.Clean(other.Path) != filepath.Clean(wt.Path) && containsAny(dirs, spellings(other.Path)) {
			return true
		}
	}
	return false
}

// HasSessionIn reports whether a live session's directory is dir or below it.
// The paths are compared as written and with their symlinks resolved, so a
// session that reached the directory through a symlink counts. A session whose
// directory is unknown or relative could be anywhere, and counts as well.
func HasSessionIn(dir string, sessions []Session) bool {
	dirs := spellings(dir)
	for _, s := range sessions {
		if !filepath.IsAbs(s.Cwd) || containsAny(dirs, spellings(s.Cwd)) {
			return true
		}
	}
	return false
}

// containsAny reports whether any of paths is one of dirs or below it.
func containsAny(dirs, paths []string) bool {
	for _, dir := range dirs {
		for _, path := range paths {
			if pathContains(dir, path) {
				return true
			}
		}
	}
	return false
}

// spellings returns path cleaned, and also with its symlinks resolved when
// that differs.
func spellings(path string) []string {
	cleaned := filepath.Clean(path)
	if resolved := resolveExisting(cleaned); resolved != cleaned {
		return []string{cleaned, resolved}
	}
	return []string{cleaned}
}

// resolveExisting resolves the symlinks in the part of an absolute path that
// exists, and keeps the rest as written: the directory of a session or of an
// orphaned worktree may be gone.
func resolveExisting(path string) string {
	rest := ""
	for current := path; ; {
		if resolved, err := filepath.EvalSymlinks(current); err == nil {
			return filepath.Join(resolved, rest)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return path
		}
		rest = filepath.Join(filepath.Base(current), rest)
		current = parent
	}
}
