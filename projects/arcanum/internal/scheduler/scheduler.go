package scheduler

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/refresh"
	"udit.ca/arcanum/internal/repolock"
	"udit.ca/arcanum/internal/syncstate"
)

const logTimeLayout = "2006/01/02 15:04:05"

// Scheduler runs periodic repo refresh in the background.
type Scheduler struct {
	mu            sync.RWMutex
	interval      time.Duration
	repos         func() []string
	excluded      func(repoPath string) bool
	afterSync     func(ctx context.Context, synced Synced)
	runner        git.Runner
	logWriter     io.Writer
	lastRefreshed time.Time
	lastResult    *refresh.Summary
	run           *run // the loop that was started last and not stopped, if any
	ended         <-chan struct{}
	eventBus      *notification.EventBus
	locks         *repolock.Locks
	syncStates    *syncstate.Store
	sync          SyncFunc
}

// SyncFunc syncs the repository at repoPath, which the caller holds. git.SyncRepo
// is the one a Scheduler has unless SetSync gives it another.
type SyncFunc func(ctx context.Context, repoPath string) (*git.SyncResult, error)

func syncRepo(ctx context.Context, repoPath string) (*git.SyncResult, error) {
	return git.SyncRepo(ctx, repoPath)
}

// Synced says what one run of the schedule did, by the paths of the repositories.
// Those that were excluded or busy are in none of the lists.
type Synced struct {
	// OK are the repositories whose sync went well, had nothing to do or was
	// skipped.
	OK []string
	// Failed are those whose sync failed or was blocked.
	Failed []string
	// Changed are those, of either kind, in which the sync changed something.
	Changed []string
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
		runner:     runner,
		logWriter:  logWriter,
		locks:      repolock.New(),
		syncStates: syncstate.NewStore(),
		ended:      noLoop,
		sync:       syncRepo,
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
// are done. It runs before the refresh events are published, and its context ends
// when the scheduler is stopped. A run that was stopped does not call it.
func (s *Scheduler) SetAfterSync(afterSync func(ctx context.Context, synced Synced)) {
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

// SetSyncStates sets where the scheduled syncs keep which repositories are
// blocked, which is shared with whatever else reads it in this process.
func (s *Scheduler) SetSyncStates(states *syncstate.Store) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncStates = states
}

// SetSync sets what syncs a repository in a scheduled run.
func (s *Scheduler) SetSync(sync SyncFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sync = sync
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

	synced := s.syncAllRepos(ctx, repoList, excluded)

	if ctx.Err() != nil || locks.Closed() {
		// The repositories that were not reached did not fail, so there is no
		// result to report for the run.
		_, _ = fmt.Fprintf(s.logWriter, "%s Auto-sync stopped before it was done\n",
			time.Now().Format(logTimeLayout))
		return
	}

	summary := refresh.SummarizeSyncs(synced)
	s.mu.Lock()
	s.lastRefreshed = summary.FinishedAt
	s.lastResult = summary
	bus := s.eventBus
	s.mu.Unlock()

	if afterSync != nil {
		afterSync(ctx, splitSynced(synced))
	}
	s.emitRefreshEvents(bus, summary)

	_, _ = fmt.Fprintf(s.logWriter, "%s Auto-sync complete: %d updated, %d up-to-date, %d skipped, %d errors\n",
		time.Now().Format(logTimeLayout),
		summary.TotalUpdated, summary.TotalUpToDate,
		summary.TotalSkipped, summary.TotalErrors)
}

// splitSynced separates the repositories of a run by what came of them.
func splitSynced(repos []refresh.SyncedRepo) Synced {
	synced := Synced{Changed: refresh.ChangedPaths(repos)}
	for _, repo := range repos {
		switch {
		case !repo.Attempted():
		case repo.Failed():
			synced.Failed = append(synced.Failed, repo.Path)
		default:
			synced.OK = append(synced.OK, repo.Path)
		}
	}
	return synced
}

// syncAllRepos syncs each repo, holding it.
func (s *Scheduler) syncAllRepos(ctx context.Context, repos []string, excluded func(string) bool) []refresh.SyncedRepo {
	s.mu.RLock()
	bus, locks, states, syncOne := s.eventBus, s.locks, s.syncStates, s.sync
	s.mu.RUnlock()
	return refresh.SyncAll(repos, excluded, func(repoPath string) (*git.SyncResult, error) {
		return refresh.SyncHeld(ctx, locks, bus, states, repoPath, func() (*git.SyncResult, error) {
			return syncOne(ctx, repoPath)
		})
	})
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
// A blocked repository has an event of its own.
func (s *Scheduler) emitRepoEvents(bus *notification.EventBus, repo *refresh.RepoResult) {
	toldAlready := slices.ContainsFunc(repo.Branches, func(branch refresh.BranchResult) bool {
		return branch.Status == refresh.StatusBlocked
	})
	if repo.Error != "" && !toldAlready {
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
				fmt.Sprintf("Branch %s diverged from %s in %s",
					branch.Name, cmp.Or(branch.DivergedFrom, "upstream"), filepath.Base(repo.Path)),
				notification.WithRepoID(git.PathToID(repo.Path)),
				notification.WithMetadata("branch", branch.Name),
			))
		}
	}
}
