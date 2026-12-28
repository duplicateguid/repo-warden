package familiar

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"udit.ca/arcanum/internal/git"
)

// Why a prune leaves a worktree in place.
const (
	PruneSkipSession  = "a live agent session is in it"
	PruneSkipSubagent = "it is a Claude subagent worktree, and an agent session is live in this repository"
	PruneSkipLocked   = "it is locked"
	PruneSkipDirty    = "it has uncommitted changes"
	PruneSkipNested   = "another worktree or tracked repository is inside it"
	// PruneSkipUnpushed is for a parked worktree when parked ones were asked for.
	PruneSkipUnpushed = "it is parked, and its branch has no upstream or has commits that are not pushed"
	// PruneSkipBroken is for a directory that lost its .git file: git lists it
	// as prunable, but refuses to remove it even when forced.
	PruneSkipBroken = "its directory exists but git no longer recognises it as a worktree; run `git worktree prune` in the repository to drop the entry and keep the directory"
	// pruneSkipStateFmt takes the state of the worktree.
	pruneSkipStateFmt = "it is %s, not landed or orphaned"

	// subagentPrefix starts the name of a worktree Claude makes for a subagent,
	// under claudeWorktreesDir. A subagent has no entry in the session registry.
	subagentPrefix = "agent-"
)

// PruneRequest is what PlanPrune decides on.
type PruneRequest struct {
	// Worktrees are all the worktrees of one repository.
	Worktrees []git.WorktreeInfo
	// Sessions are the live sessions. They must be complete: the caller
	// refuses to prune when the sessions could not all be read.
	Sessions []Session
	// Protected are directories outside this repository's own list that must
	// not be deleted along with a worktree: the other tracked repositories and
	// their worktrees.
	Protected  []string
	Now        time.Time
	StaleAfter time.Duration
	// IncludeParked also removes the parked worktrees with nothing to lose.
	// Only a prune the user asked for sets it.
	IncludeParked bool
}

// PlanPrune decides what a prune of one repository's worktrees removes: the
// landed and the orphaned ones, and with IncludeParked also the parked ones
// that are clean and fully pushed. The main and bare worktrees are never
// candidates and appear in neither result. Every other worktree is either in
// remove or in skipped with the reason, in the order given. skipped is never
// nil.
//
// Whatever its state, a worktree is kept when a live session is in it, when it
// is a subagent's and a session is live anywhere in the repository, when it is
// locked, when it has uncommitted changes, when git could not remove it, or
// when another worktree or a protected directory is inside it (removing it
// would take those files too).
func PlanPrune(req PruneRequest) (remove []git.WorktreeInfo, skipped []PruneSkip) {
	skipped = []PruneSkip{}
	for _, wt := range req.Worktrees {
		if wt.IsMain || wt.IsBare {
			continue
		}
		if reason := pruneSkipReason(wt, req); reason != "" {
			skipped = append(skipped, PruneSkip{Path: wt.Path, Reason: reason})
			continue
		}
		remove = append(remove, wt)
	}
	return remove, skipped
}

// pruneSkipReason says why a linked worktree is not to be pruned, or "" when
// it is.
func pruneSkipReason(wt git.WorktreeInfo, req PruneRequest) string {
	if reason := SessionSkipReason(wt, req.Worktrees, req.Sessions); reason != "" {
		return reason
	}
	if wt.Locked {
		return PruneSkipLocked
	}
	// Classify already keeps a dirty worktree parked or at risk. The check is
	// repeated here so that a change to the states cannot offer one to a prune.
	if wt.UncommittedChanges > 0 || wt.Status == git.StatusConflict {
		return PruneSkipDirty
	}
	if wt.Prunable && exists(wt.Path) {
		return PruneSkipBroken
	}
	state := Classify(wt, nil, req.Now, req.StaleAfter)
	if reason := stateSkipReason(wt, state, req.IncludeParked); reason != "" {
		return reason
	}
	if holdsAnother(wt, req.Worktrees, req.Protected) {
		return PruneSkipNested
	}
	return ""
}

// stateSkipReason says why the state of a worktree keeps it from being pruned,
// or "" when it does not.
func stateSkipReason(wt git.WorktreeInfo, state WorktreeState, includeParked bool) string {
	switch state {
	case StateLanded, StateOrphaned:
		return ""
	case StateParked:
		if !includeParked {
			break
		}
		if !fullyPushed(wt) {
			return PruneSkipUnpushed
		}
		return ""
	case StateNeedsYou, StateActive, StateResting, StateAtRisk:
		// Kept, as is a state this code does not know.
	}
	return fmt.Sprintf(pruneSkipStateFmt, state)
}

// fullyPushed reports whether removing the worktree's branch checkout loses no
// commit: the branch has an upstream and holds nothing that the upstream or a
// remote lacks, or it is fresh and holds nothing of its own.
func fullyPushed(wt git.WorktreeInfo) bool {
	return wt.Fresh || (wt.HasUpstream && wt.Ahead == 0 && !wt.Unpushed)
}

// nothingToLose reports whether wt is a parked worktree that a prune with
// req.IncludeParked would remove: clean, fully pushed, not locked, with
// nothing inside it and no live session in it.
func nothingToLose(wt git.WorktreeInfo, req PruneRequest) bool {
	if wt.IsMain || wt.IsBare || !fullyPushed(wt) {
		return false
	}
	req.IncludeParked = true
	return Classify(wt, nil, req.Now, req.StaleAfter) == StateParked && pruneSkipReason(wt, req) == ""
}

// SessionSkipReason says why the live sessions keep a worktree from being
// pruned, or "" when they do not. worktrees are all the worktrees of its
// repository. A prune asks again just before each removal, with sessions read
// then.
func SessionSkipReason(wt git.WorktreeInfo, worktrees []git.WorktreeInfo, sessions []Session) string {
	if HasSessionIn(wt.Path, sessions) {
		return PruneSkipSession
	}
	if isSubagentWorktree(wt, worktrees) && sessionInAny(worktrees, sessions) {
		return PruneSkipSubagent
	}
	return ""
}

// isSubagentWorktree reports whether Claude made the worktree for a subagent:
// it is named agent-* directly under the main checkout's .claude/worktrees.
// The agent working in it is not in the session registry, so its parent
// session, somewhere in the repository, stands for it.
func isSubagentWorktree(wt git.WorktreeInfo, worktrees []git.WorktreeInfo) bool {
	if !strings.HasPrefix(filepath.Base(filepath.Clean(wt.Path)), subagentPrefix) {
		return false
	}
	parents := spellings(filepath.Dir(filepath.Clean(wt.Path)))
	for _, other := range worktrees {
		if other.IsMain && slices.ContainsFunc(spellings(filepath.Join(other.Path, claudeWorktreesDir)), func(dir string) bool {
			return slices.Contains(parents, dir)
		}) {
			return true
		}
	}
	return false
}

// sessionInAny reports whether a live session is in any of the worktrees.
func sessionInAny(worktrees []git.WorktreeInfo, sessions []Session) bool {
	return slices.ContainsFunc(worktrees, func(wt git.WorktreeInfo) bool {
		return HasSessionIn(wt.Path, sessions)
	})
}

// exists reports whether there is anything at path. A path that cannot be
// examined counts as there.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// holdsAnother reports whether the directory of another of the worktrees, or
// a protected directory, is below that of wt. Git ignores such a directory
// when it is in .gitignore, as .claude/worktrees commonly is, and would delete
// it with the worktree.
func holdsAnother(wt git.WorktreeInfo, worktrees []git.WorktreeInfo, protected []string) bool {
	dirs := spellings(wt.Path)
	own := filepath.Clean(wt.Path)
	holds := func(path string) bool {
		return path != "" && filepath.Clean(path) != own && containsAny(dirs, spellings(path))
	}
	for _, other := range worktrees {
		if holds(other.Path) {
			return true
		}
	}
	return slices.ContainsFunc(protected, holds)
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
