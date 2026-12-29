package refresh

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/parallel"
	"udit.ca/arcanum/internal/repolock"
	"udit.ca/arcanum/internal/syncstate"
)

// errNoResult is the error of a sync that returned neither a result nor an error.
var errNoResult = errors.New("the sync returned no result")

// SyncedRepo is what came of one repository in a run of SyncAll.
type SyncedRepo struct {
	Path string
	// Result is nil when Err is set, and only then.
	Result *git.SyncResult
	Err    error
	// Excluded says that the run left the repository out, as it was told to.
	Excluded bool
}

// Attempted reports whether the run synced the repository, or tried to. It did
// not when the repository was excluded or was being changed already.
func (r SyncedRepo) Attempted() bool {
	return !r.Excluded && (r.Result == nil || !r.Result.Busy)
}

// Failed reports whether the sync failed, was blocked, or left uncommitted
// changes in a stash.
func (r SyncedRepo) Failed() bool {
	if r.Err != nil {
		return true
	}
	switch r.Result.Status {
	case git.SyncStatusFailed, git.SyncStatusUnrestored, git.SyncStatusBlocked:
		return true
	}
	return false
}

// SyncAll runs sync for each of repos, several at once, and returns what came of
// them in the same order. It is the one loop behind every sync of many
// repositories in the daemon. A repository that excluded, which may be nil, names
// is reported as skipped. So is one that sync could not hold.
//
// Worktrees of one repository are not to be synced at once: sync has to hold what
// it works on, for which there is SyncHeld.
func SyncAll(repos []string, excluded func(repoPath string) bool, sync func(repoPath string) (*git.SyncResult, error)) []SyncedRepo {
	return parallel.Map(repos, func(_ int, repoPath string) SyncedRepo {
		if excluded != nil && excluded(repoPath) {
			left := &git.SyncResult{Status: git.SyncStatusSkipped, Detail: config.AutoSyncExcludedDetail}
			return SyncedRepo{Path: repoPath, Result: left, Excluded: true}
		}
		result, err := sync(repoPath)
		switch {
		case errors.Is(err, repolock.ErrBusy), errors.Is(err, repolock.ErrClosed):
			return SyncedRepo{Path: repoPath, Result: NotStarted(err)}
		case err != nil:
			return SyncedRepo{Path: repoPath, Err: err}
		case result == nil:
			return SyncedRepo{Path: repoPath, Err: errNoResult}
		}
		return SyncedRepo{Path: repoPath, Result: result}
	})
}

// NotStarted is the result of a sync that did not start because of err, the
// error of repolock.Locks.Acquire.
func NotStarted(err error) *git.SyncResult {
	return &git.SyncResult{Status: git.SyncStatusSkipped, Detail: err.Error(), Busy: true}
}

// SyncHeld runs sync with the repository at repoPath held in locks, keeps in
// states whether the repository is blocked, and tells bus when it has just become
// so, or when the sync left the user's uncommitted changes in a stash. Every sync
// of the daemon goes through it. ctx is for the wait until the repository is
// free: when that fails, sync does not run, and the error is that of
// repolock.Locks.Acquire.
func SyncHeld(ctx context.Context, locks *repolock.Locks, bus *notification.EventBus, states *syncstate.Store, repoPath string, sync func() (*git.SyncResult, error)) (*git.SyncResult, error) {
	release, err := locks.Acquire(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	defer release()
	result, err := sync()
	if err == nil && result != nil {
		keep(bus, states, repoPath, result)
	}
	return result, err
}

// keep records what came of a sync, and publishes what the user is to know at
// once, since a run that is stopped reports nothing at its end.
func keep(bus *notification.EventBus, states *syncstate.Store, repoPath string, result *git.SyncResult) {
	id, name := git.PathToID(repoPath), filepath.Base(repoPath)
	if states.Record(id, result) {
		block := result.Blocked
		notification.PublishIfBus(bus, notification.Blocked(id, name, block.Detail, block.Files, block.FileCount))
	}
	if result.Status == git.SyncStatusUnrestored {
		notification.PublishIfBus(bus, notification.Unrestored(id, name, result.Detail))
	}
}

// ChangedPaths returns the repositories in which a sync changed something, which
// can be ones whose sync failed after that. See git.SyncResult.Changed.
func ChangedPaths(synced []SyncedRepo) []string {
	var changed []string
	for _, repo := range synced {
		if repo.Result != nil && repo.Result.Changed {
			changed = append(changed, repo.Path)
		}
	}
	return changed
}

// SummarizeSyncs counts what came of a run. A repository that failed is one
// error.
func SummarizeSyncs(synced []SyncedRepo) *Summary {
	summary := &Summary{Repos: make([]RepoResult, 0, len(synced)), TotalRepos: len(synced)}
	for _, repo := range synced {
		result := repo.repoResult()
		summary.Repos = append(summary.Repos, result)

		if repo.Failed() {
			summary.TotalErrors++
		}
		for _, branch := range result.Branches {
			switch branch.Status {
			case StatusUpdated:
				summary.TotalUpdated++
			case StatusUpToDate:
				summary.TotalUpToDate++
			case StatusSkipped:
				summary.TotalSkipped++
			case StatusNoUpstream:
				summary.TotalNoUpstream++
			case StatusError, StatusUnrestored, StatusBlocked:
				// Counted by the error of the repository.
			}
		}
	}
	summary.FinishedAt = time.Now()
	return summary
}

// repoResult puts what came of a sync in the terms of a refresh.
func (r SyncedRepo) repoResult() RepoResult {
	if r.Err != nil {
		return RepoResult{Path: r.Path, Error: r.Err.Error()}
	}
	repo := RepoResult{Path: r.Path, Busy: r.Result.Busy}
	branch := BranchResult{Name: filepath.Base(r.Path), Detail: r.Result.Detail}
	switch r.Result.Status {
	case git.SyncStatusSynced, git.SyncStatusCleaned:
		branch.Status = StatusUpdated
	case git.SyncStatusUnchanged:
		branch.Status = StatusUpToDate
	case git.SyncStatusSkipped:
		branch.Status = StatusSkipped
		if r.Result.DivergedBranch != "" {
			branch.Name, branch.Diverged = r.Result.DivergedBranch, true
		}
	case git.SyncStatusFailed:
		branch.Status = StatusError
		repo.Error = r.Result.Detail
	case git.SyncStatusUnrestored:
		branch.Status = StatusUnrestored
		repo.Error = r.Result.Detail
	case git.SyncStatusBlocked:
		branch.Status = StatusBlocked
		repo.Error = r.Result.Detail
	}
	repo.Branches = []BranchResult{branch}
	return repo
}
