package scheduler

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/parallel"
	"udit.ca/arcanum/internal/refresh"
	"udit.ca/arcanum/internal/repolock"
)

const logTimeLayout = "2006/01/02 15:04:05"

// Scheduler runs periodic repo refresh in the background.
type Scheduler struct {
	mu            sync.RWMutex
	interval      time.Duration
	repos         func() []string
	excluded      func(repoPath string) bool
	afterSync     func(ctx context.Context, synced, failed []string)
	runner        git.Runner
	logWriter     io.Writer
	lastRefreshed time.Time
	lastResult    *refresh.Summary
	run           *run // the loop that was started last and not stopped, if any
	ended         <-chan struct{}
	eventBus      *notification.EventBus
	locks         *repolock.Locks
}

// run is one loop, from Start to its end.
type run struct {
	cancel  context.CancelFunc
	changed chan struct{} // holds one notice that the interval was set
}

// noLoop is the ended of a scheduler that was never started.
var noLoop = func() <-chan struct{} {
	ended := make(chan struct{})
	close(ended)
	return ended
}()

// New creates a scheduler. It does not start automatically — call Start().
func New(runner git.Runner, logWriter io.Writer) *Scheduler {
	if logWriter == nil {
		logWriter = io.Discard
	}
	return &Scheduler{
		runner:    runner,
		logWriter: logWriter,
		locks:     repolock.New(),
		ended:     noLoop,
	}
}

// Start begins the periodic refresh loop. With interval <= 0 it syncs nothing
// until SetInterval turns the schedule on. A loop that was started before is
// stopped, and has ended before the new one syncs.
func (s *Scheduler) Start(ctx context.Context, interval time.Duration, repos func() []string) {
	before := s.Stop()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.interval = interval
	s.repos = repos

	ctx, cancel := context.WithCancel(ctx)
	current, ended := &run{cancel: cancel, changed: make(chan struct{}, 1)}, make(chan struct{})
	s.run, s.ended = current, ended
	go func() {
		defer close(ended)
		defer s.finished(current)
		<-before
		s.loop(ctx, current.changed)
	}()
}

// Stop halts the scheduler, and a sync under way with it: see git.SyncRepo for
// what that leaves. It does not wait for either: the channel it returns is
// closed once both have ended. Safe to call multiple times.
func (s *Scheduler) Stop() (ended <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run != nil {
		s.run.cancel()
		s.run = nil
	}
	return s.ended
}

// finished notes the end of a loop, unless another was started since.
func (s *Scheduler) finished(ended *run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ended.cancel()
	if s.run == ended {
		s.run = nil
	}
}

// LastRefreshed returns the time of the last completed refresh.
func (s *Scheduler) LastRefreshed() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastRefreshed
}

// LastResult returns the summary from the last completed refresh.
func (s *Scheduler) LastResult() *refresh.Summary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastResult
}

// IsRunning returns whether syncs are scheduled: the loop was started and not
// stopped, and its interval is positive.
func (s *Scheduler) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.run != nil && s.interval > 0
}

// Interval returns the current refresh interval.
func (s *Scheduler) Interval() time.Duration {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.interval
}

// SetInterval changes how often the loop that Start began syncs, and turns its
// schedule off when interval <= 0. The next run is one interval from now, or
// from the end of a run under way, which goes on. Setting the interval it has
// already leaves the schedule as it is. It does not start a loop, so it has no
// effect on what runs after Stop.
func (s *Scheduler) SetInterval(interval time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.interval = interval
	if s.run == nil {
		return
	}
	select {
	case s.run.changed <- struct{}{}:
	default: // the loop has a notice to read already
	}
}

// SetLastResult updates the last result (used when a manual refresh is triggered externally).
func (s *Scheduler) SetLastResult(summary *refresh.Summary) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastRefreshed = summary.FinishedAt
	s.lastResult = summary
}

// SetExcludeFunc sets a predicate; repos for which it returns true are not
// synced and are reported as skipped. A nil predicate excludes nothing.
func (s *Scheduler) SetExcludeFunc(excluded func(repoPath string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.excluded = excluded
}

// SetAfterSync sets a function each run of the schedule calls once its syncs
// are done, with the repositories that were synced and those whose sync failed.
// Excluded repositories are in neither. It runs before the refresh events are
// published, and its context ends when the scheduler is stopped. A run that was
// stopped does not call it.
func (s *Scheduler) SetAfterSync(afterSync func(ctx context.Context, synced, failed []string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.afterSync = afterSync
}

// SetLocks has the scheduled syncs hold each repository in locks, which is
// shared with whatever else changes repositories in this process. Once locks are
// closed, a run finishes the syncs it has started and starts no more.
func (s *Scheduler) SetLocks(locks *repolock.Locks) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.locks = locks
}

// SetEventBus sets the event bus for publishing refresh notifications.
func (s *Scheduler) SetEventBus(bus *notification.EventBus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.eventBus = bus
}

// loop syncs each time the interval is over, until ctx ends.
func (s *Scheduler) loop(ctx context.Context, changed <-chan struct{}) {
	interval := s.Interval()
	timer := time.NewTimer(0)
	defer timer.Stop()
	arm(timer, interval)

	for {
		select {
		case <-ctx.Done():
			return
		case <-changed:
			if next := s.Interval(); next != interval {
				interval = next
				arm(timer, interval)
			}
		case <-timer.C:
			// The schedule may have been turned off as the timer fired.
			if s.Interval() > 0 {
				s.doRefresh(ctx)
			}
			interval = s.Interval()
			arm(timer, interval)
		}
	}
}

// arm has timer fire once interval is over, or never if interval is not positive.
func arm(timer *time.Timer, interval time.Duration) {
	timer.Stop()
	if interval > 0 {
		timer.Reset(interval)
	}
}

func (s *Scheduler) doRefresh(ctx context.Context) {
	s.mu.RLock()
	repos := s.repos
	excluded := s.excluded
	afterSync := s.afterSync
	locks := s.locks
	s.mu.RUnlock()

	if repos == nil || locks.Closed() {
		return
	}

	repoList := repos()
	if len(repoList) == 0 {
		return
	}

	_, _ = fmt.Fprintf(s.logWriter, "%s Auto-sync: syncing %d repos...\n",
		time.Now().Format(logTimeLayout), len(repoList))

	summary := s.syncAllRepos(ctx, repoList, excluded)

	if ctx.Err() != nil || locks.Closed() {
		// The repositories that were not reached did not fail, so there is no
		// result to report for the run.
		_, _ = fmt.Fprintf(s.logWriter, "%s Auto-sync stopped before it was done\n",
			time.Now().Format(logTimeLayout))
		return
	}

	s.mu.Lock()
	s.lastRefreshed = summary.FinishedAt
	s.lastResult = summary
	bus := s.eventBus
	s.mu.Unlock()

	if afterSync != nil {
		synced, failed := splitSynced(summary, excluded)
		afterSync(ctx, synced, failed)
	}
	s.emitRefreshEvents(bus, summary)

	_, _ = fmt.Fprintf(s.logWriter, "%s Auto-sync complete: %d updated, %d up-to-date, %d skipped, %d errors\n",
		time.Now().Format(logTimeLayout),
		summary.TotalUpdated, summary.TotalUpToDate,
		summary.TotalSkipped, summary.TotalErrors)
}

// splitSynced separates the repositories of a run into those synced and those
// whose sync failed, leaving out the excluded ones and the busy ones, which the
// run did not sync.
func splitSynced(summary *refresh.Summary, excluded func(string) bool) (synced, failed []string) {
	for _, repo := range summary.Repos {
		switch {
		case excluded != nil && excluded(repo.Path):
		case repo.Busy:
		case repo.Error != "":
			failed = append(failed, repo.Path)
		default:
			synced = append(synced, repo.Path)
		}
	}
	return synced, failed
}

// syncAllRepos runs git.SyncRepo on each repo and builds a refresh.Summary
// so existing event emission and status tracking remain compatible.
func (s *Scheduler) syncAllRepos(ctx context.Context, repos []string, excluded func(string) bool) *refresh.Summary {
	// git.SyncRepo runs a network fetch plus a rebase per repo and touches only
	// per-repo state, so fan the work out across a bounded pool. Results are
	// index-ordered and aggregated single-threaded, keeping counts deterministic.
	s.mu.RLock()
	bus, locks := s.eventBus, s.locks
	s.mu.RUnlock()
	results := parallel.Map(repos, func(_ int, repoPath string) refresh.RepoResult {
		if excluded != nil && excluded(repoPath) {
			return syncResultToRepoResult(repoPath, &git.SyncResult{
				Status: git.SyncStatusSkipped,
				Detail: config.AutoSyncExcludedDetail,
			}, nil)
		}
		return syncHeld(ctx, repoPath, locks, bus)
	})

	return summarize(results)
}

// summarize counts the results of a run. A repository that failed is one error.
func summarize(results []refresh.RepoResult) *refresh.Summary {
	summary := &refresh.Summary{Repos: make([]refresh.RepoResult, 0, len(results))}
	for _, rr := range results {
		summary.Repos = append(summary.Repos, rr)

		if rr.Error != "" {
			summary.TotalErrors++
		}
		for _, br := range rr.Branches {
			switch br.Status {
			case refresh.StatusUpdated:
				summary.TotalUpdated++
			case refresh.StatusUpToDate:
				summary.TotalUpToDate++
			case refresh.StatusSkipped:
				summary.TotalSkipped++
			case refresh.StatusNoUpstream:
				summary.TotalNoUpstream++
			case refresh.StatusError, refresh.StatusUnrestored:
				// Counted by the error of the repository.
			}
		}
	}
	summary.TotalRepos = len(results)
	summary.FinishedAt = time.Now()
	return summary
}

// syncHeld syncs one repository while holding it. The lock keeps worktrees of
// one repository from running at once, and a checkout that someone else is
// changing is left to them.
func syncHeld(ctx context.Context, repoPath string, locks *repolock.Locks, bus *notification.EventBus) refresh.RepoResult {
	release, err := locks.Acquire(ctx, repoPath)
	if err != nil {
		return refresh.NotRun(repoPath, err)
	}
	defer release()
	result, err := git.SyncRepo(ctx, repoPath)
	if err == nil && result.Status == git.SyncStatusUnrestored {
		// Now, since a run that is stopped reports nothing at its end.
		notification.PublishIfBus(bus, notification.Unrestored(git.PathToID(repoPath), filepath.Base(repoPath), result.Detail))
	}
	return syncResultToRepoResult(repoPath, result, err)
}

// syncResultToRepoResult maps a git.SyncResult to a refresh.RepoResult so the
// scheduler's event and summary infrastructure stays compatible.
func syncResultToRepoResult(repoPath string, result *git.SyncResult, err error) refresh.RepoResult {
	rr := refresh.RepoResult{Path: repoPath}
	if err != nil {
		rr.Error = err.Error()
		return rr
	}
	if result == nil {
		rr.Error = "nil result"
		return rr
	}

	br := refresh.BranchResult{
		Name:   filepath.Base(repoPath),
		Detail: result.Detail,
	}
	switch result.Status {
	case git.SyncStatusSynced, git.SyncStatusCleaned:
		br.Status = refresh.StatusUpdated
	case git.SyncStatusSkipped:
		br.Status = refresh.StatusSkipped
		if result.DivergedBranch != "" {
			br.Name, br.Diverged = result.DivergedBranch, true
		}
	case git.SyncStatusFailed:
		br.Status = refresh.StatusError
		rr.Error = result.Detail
	case git.SyncStatusUnrestored:
		br.Status = refresh.StatusUnrestored
		rr.Error = result.Detail
	}
	rr.Branches = append(rr.Branches, br)
	return rr
}

// emitRefreshEvents publishes notification events based on the refresh summary.
func (s *Scheduler) emitRefreshEvents(bus *notification.EventBus, summary *refresh.Summary) {
	if bus == nil || summary == nil {
		return
	}

	notification.PublishIfBus(bus, notification.New(
		notification.EventRefreshComplete,
		notification.SeverityInfo,
		fmt.Sprintf("Auto-refresh: %d updated, %d errors across %d repos",
			summary.TotalUpdated, summary.TotalErrors, summary.TotalRepos),
		notification.WithMetadata("totalRepos", strconv.Itoa(summary.TotalRepos)),
		notification.WithMetadata("updated", strconv.Itoa(summary.TotalUpdated)),
		notification.WithMetadata("upToDate", strconv.Itoa(summary.TotalUpToDate)),
		notification.WithMetadata("skipped", strconv.Itoa(summary.TotalSkipped)),
		notification.WithMetadata("errors", strconv.Itoa(summary.TotalErrors)),
	))

	for i := range summary.Repos {
		s.emitRepoEvents(bus, &summary.Repos[i])
	}
}

// emitRepoEvents publishes error and diverged events for a single repo result.
// Uncommitted changes left in a stash have had their own event already.
func (s *Scheduler) emitRepoEvents(bus *notification.EventBus, repo *refresh.RepoResult) {
	unrestored := slices.ContainsFunc(repo.Branches, func(branch refresh.BranchResult) bool {
		return branch.Status == refresh.StatusUnrestored
	})
	if repo.Error != "" && !unrestored {
		notification.PublishIfBus(bus, notification.New(
			notification.EventRefreshError,
			notification.SeverityError,
			fmt.Sprintf("Refresh failed for %s", filepath.Base(repo.Path)),
			notification.WithDetail(repo.Error),
			notification.WithRepoID(git.PathToID(repo.Path)),
		))
	}

	for _, branch := range repo.Branches {
		if branch.Diverged {
			notification.PublishIfBus(bus, notification.New(
				notification.EventRefreshDiverged,
				notification.SeverityWarning,
				fmt.Sprintf("Branch %s diverged from upstream in %s", branch.Name, filepath.Base(repo.Path)),
				notification.WithRepoID(git.PathToID(repo.Path)),
				notification.WithMetadata("branch", branch.Name),
			))
		}
	}
}
