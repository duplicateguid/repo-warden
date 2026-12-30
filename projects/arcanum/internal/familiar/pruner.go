package familiar

// The one prune of a repository's worktrees, run by the API, by the scheduled
// sync and by `arc sync`.

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"time"

	"udit.ca/arcanum/internal/git"
)

// Why no worktree may be taken to be free of a session. A prune that finds
// this at its start removes nothing; one that finds it later leaves the
// worktrees it has not yet removed.
const (
	PruneNothing         = "nothing was pruned, because "
	PruneKeptBecause     = "it was left, because "
	PruneSessionsUnknown = "the agent sessions could not be read, so no worktree can be taken to be free of one: "
	PruneRegistrySkipped = "%d session registry file(s) in %s could not be read, so a live agent session may be missing from the list; repair or delete the unreadable files there and try again"
	// PruneUnlisted takes a repository and the error of listing its worktrees.
	PruneUnlisted      = "the worktrees of %s could not be listed, and one of them may be inside a worktree that would be removed: %w"
	UnknownRegistryDir = "the session registry directory"

	// reportPrefix starts every line of ReportPrune.
	reportPrefix = "worktree prune: "
	// pruneSkipUnlisted is for a worktree that was gone when its turn came.
	pruneSkipUnlisted = "it is no longer a worktree of the repository"
	// pruneSyncFailed is why a repository is not pruned after its sync.
	pruneSyncFailed = "not pruned, because its sync failed"
)

// PruneRefusedError is a prune that removed nothing because the live sessions,
// or the directories it must not delete, are not all known.
type PruneRefusedError struct {
	Reason string
}

func (e *PruneRefusedError) Error() string {
	return PruneNothing + e.Reason
}

// PruneRefusal says why a prune may not go ahead given what was read of the
// sessions, or "" when it may. registryDir may be empty.
func PruneRefusal(snap Snapshot, err error, registryDir string) string {
	if err != nil {
		return PruneSessionsUnknown + err.Error()
	}
	if snap.Skipped > 0 {
		return fmt.Sprintf(PruneRegistrySkipped, snap.Skipped, cmp.Or(registryDir, UnknownRegistryDir))
	}
	return ""
}

// ProtectedDirs are the directories of the tracked repositories other than
// repoPath and of their worktrees. A prune of repoPath must not delete one
// along with a worktree it lies in, where git would take it for ignored files.
// When worktreesOf fails for a repository, some of them are not known, so there
// must be no prune.
func ProtectedDirs(paths []string, repoPath string, worktreesOf func(path string) ([]string, error)) ([]string, error) {
	var dirs []string
	for _, path := range paths {
		if path == repoPath {
			continue
		}
		worktrees, err := worktreesOf(path)
		if err != nil {
			return nil, fmt.Errorf(PruneUnlisted, path, err)
		}
		dirs = append(append(dirs, path), worktrees...)
	}
	return dirs, nil
}

// ListOnce is worktreesOf asking about each path once, and giving the first
// answer, error or not, from then on. It serves the prunes of one pass: each
// asks about every other repository, and one that does not answer takes as long
// to say so every time. It is not safe for concurrent use.
func ListOnce(worktreesOf func(path string) ([]string, error)) func(path string) ([]string, error) {
	type answer struct {
		worktrees []string
		err       error
	}
	answers := map[string]answer{}
	return func(path string) ([]string, error) {
		got, asked := answers[path]
		if !asked {
			got.worktrees, got.err = worktreesOf(path)
			answers[path] = got
		}
		return got.worktrees, got.err
	}
}

// Pruner removes the landed and orphaned worktrees of a repository, and on
// request the parked ones with nothing to lose.
type Pruner struct {
	ListWorktrees func(ctx context.Context, repoPath string) ([]git.WorktreeInfo, error)
	// RemoveWorktree removes without force.
	RemoveWorktree func(ctx context.Context, repoPath, worktreePath string) error
	// Hold, when set, keeps others from changing a worktree until release is
	// called. Each removal is made with its worktree held, and one that cannot
	// be held is left, with the error as the reason.
	Hold func(repoPath, worktreePath string) (release func(), err error)
	// Sessions reads the live sessions.
	Sessions    func() (Snapshot, error)
	RegistryDir string
	// Protected are the directories given to PlanPrune as PruneRequest.Protected.
	// An error means that they are not all known, and nothing is pruned.
	Protected  func(repoPath string) ([]string, error)
	StaleAfter time.Duration
	// IncludeParked is PruneRequest.IncludeParked. The scheduled clean-up and
	// arc sync leave it false.
	IncludeParked bool
}

// Prune removes what PlanPrune allows and reports what it removed and what it
// left, with the reason. Neither slice is nil when the error is.
//
// Nothing is removed unless every live session and every protected directory is
// known: the error is then a *PruneRefusedError. The worktrees and sessions are
// read again before each removal, and a worktree that PlanPrune no longer picks
// is left. Git removes without --force, so it refuses a worktree that became dirty or locked
// after it was listed. Files git ignores do not make a worktree dirty: they are
// deleted with it.
func (p Pruner) Prune(ctx context.Context, repoPath string) (removed []string, skipped []PruneSkip, err error) {
	worktrees, err := p.ListWorktrees(ctx, repoPath)
	if err != nil {
		return nil, nil, err
	}
	// The sessions are read after the listing, which takes the longer.
	snap, err := p.Sessions()
	if refusal := PruneRefusal(snap, err, p.RegistryDir); refusal != "" {
		return nil, nil, &PruneRefusedError{Reason: refusal}
	}

	protected, err := p.Protected(repoPath)
	if err != nil {
		return nil, nil, &PruneRefusedError{Reason: err.Error()}
	}

	remove, skipped := PlanPrune(p.request(worktrees, protected, snap.Sessions))
	removed = []string{}
	for _, wt := range remove {
		if reason := p.pruneOne(ctx, repoPath, wt.Path, protected); reason != "" {
			skipped = append(skipped, PruneSkip{Path: wt.Path, Reason: reason})
			continue
		}
		removed = append(removed, wt.Path)
	}
	return removed, skipped, nil
}

// request is what Prune gives PlanPrune.
func (p Pruner) request(worktrees []git.WorktreeInfo, protected []string, sessions []Session) PruneRequest {
	return PruneRequest{
		Worktrees:     worktrees,
		Sessions:      sessions,
		Protected:     protected,
		Now:           time.Now(),
		StaleAfter:    p.StaleAfter,
		IncludeParked: p.IncludeParked,
	}
}

// Preview says what Prune would do with each linked worktree of a repository,
// by path, given worktrees and sessions the caller has already read: it runs no
// git and removes nothing. snap and err are what reading the sessions returned.
// It cannot foresee git refusing a removal.
func (p Pruner) Preview(repoPath string, worktrees []git.WorktreeInfo, snap Snapshot, err error) map[string]Cleanup {
	refusal := PruneRefusal(snap, err, p.RegistryDir)
	protected, err := p.Protected(repoPath)
	if err != nil && refusal == "" {
		refusal = err.Error()
	}
	remove, skipped := PlanPrune(p.request(worktrees, protected, snap.Sessions))
	decisions := make(map[string]Cleanup, len(remove)+len(skipped))
	for _, skip := range skipped {
		decisions[skip.Path] = Cleanup{KeptReason: skip.Reason}
	}
	picked := Cleanup{WouldRemove: true}
	if refusal != "" {
		picked = Cleanup{KeptReason: PruneNothing + refusal}
	}
	for _, wt := range remove {
		decisions[wt.Path] = picked
	}
	return decisions
}

// pruneOne removes one worktree a prune picked and returns "", or leaves it and
// returns the reason. It is held for that, and looked at again once it is.
func (p Pruner) pruneOne(ctx context.Context, repoPath, path string, protected []string) string {
	release, err := p.hold(repoPath, path)
	if err != nil {
		return err.Error()
	}
	defer release()
	if reason := p.recheck(ctx, repoPath, path, protected); reason != "" {
		return reason
	}
	if err := p.RemoveWorktree(ctx, repoPath, path); err != nil {
		return err.Error()
	}
	return ""
}

// recheck says why the worktree at path is no longer to be removed, or "" when
// it still is. A removal can take long, and so can the wait to hold a worktree:
// meanwhile a session can have moved in, or a commit can have been made that,
// in a detached worktree, the removal would lose.
func (p Pruner) recheck(ctx context.Context, repoPath, path string, protected []string) string {
	worktrees, err := p.ListWorktrees(ctx, repoPath)
	if err != nil {
		return PruneKeptBecause + err.Error()
	}
	// The sessions are read after the listing, which takes the longer.
	snap, err := p.Sessions()
	if refusal := PruneRefusal(snap, err, p.RegistryDir); refusal != "" {
		return PruneKeptBecause + refusal
	}
	remove, skipped := PlanPrune(p.request(worktrees, protected, snap.Sessions))
	if slices.ContainsFunc(remove, func(wt git.WorktreeInfo) bool { return wt.Path == path }) {
		return ""
	}
	for _, skip := range skipped {
		if skip.Path == path {
			return skip.Reason
		}
	}
	return pruneSkipUnlisted
}

// hold is Hold, which may be nil.
func (p Pruner) hold(repoPath, worktreePath string) (func(), error) {
	if p.Hold == nil {
		return func() {}, nil
	}
	return p.Hold(repoPath, worktreePath)
}

// ReportPrune prunes one repository and writes what was removed, what was kept
// and why, or why nothing was done. A failure is only reported: the next run
// tries again. It returns how many worktrees were removed.
func (p Pruner) ReportPrune(ctx context.Context, w io.Writer, repoPath string) int {
	name := filepath.Base(repoPath)
	removed, skipped, err := p.Prune(ctx, repoPath)
	if err != nil {
		_, _ = fmt.Fprintf(w, "%s%s: %v\n", reportPrefix, name, err)
		return 0
	}
	for _, path := range removed {
		_, _ = fmt.Fprintf(w, "%s%s: removed %s\n", reportPrefix, name, path)
	}
	for _, skip := range skipped {
		_, _ = fmt.Fprintf(w, "%s%s: kept %s: %s\n", reportPrefix, name, skip.Path, skip.Reason)
	}
	return len(removed)
}

// ReportSyncFailed writes that a repository was left alone because the sync
// before its prune failed.
func ReportSyncFailed(w io.Writer, repoPath string) {
	_, _ = fmt.Fprintf(w, "%s%s: %s\n", reportPrefix, filepath.Base(repoPath), pruneSyncFailed)
}
