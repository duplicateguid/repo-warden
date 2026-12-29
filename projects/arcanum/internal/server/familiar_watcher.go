package server

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/notification"
)

// initFamiliars sets up the familiars state. Nothing runs until
// StartFamiliarWatcher.
func (s *Server) initFamiliars(source familiar.Source, lineageDirs familiar.LineageDirs, fetchPRs func()) {
	s.familiars = &familiarService{
		cache:       familiar.NewCache(),
		fetchPRs:    fetchPRs,
		lineageDirs: lineageDirs,
		dirty:       map[string]bool{},
		moved:       map[string]bool{},
		asked:       map[string]bool{},
		kick:        make(chan struct{}, 1),
	}
	if located, ok := source.(interface{ Dir() string }); ok {
		s.familiars.registryDir = located.Dir()
	}
	s.familiars.superviseEvery = s.familiarPollEvery
	s.familiars.newWatcher = func() *familiar.Watcher {
		return familiar.NewWatcher(source, familiar.WatcherOptions{
			Repos:      s.watchedRepos,
			StaleAfter: s.worktreeStaleAfter,
			Interval:   s.familiarPollEvery,
			// A poll can still be under way when the aspect is disabled.
			Changed: func() {
				if s.familiarsEnabled() {
					s.publishFamiliarChanged()
				}
			},
			Waiting: func(row familiar.Familiar) {
				if s.familiarsEnabled() {
					s.publishSessionWaiting(row)
				}
			},
			Moved: s.requestMoved,
		})
	}
	s.familiars.watcher.Store(s.familiars.newWatcher())
}

// StartFamiliarWatcher polls the agent sessions, publishing familiar_changed
// and session_waiting, while the Familiars aspect is enabled, until ctx is done
// or the server is closed. Later calls do nothing.
func (s *Server) StartFamiliarWatcher(ctx context.Context) {
	f := s.familiars
	f.runMu.Lock()
	defer f.runMu.Unlock()
	if f.cancel != nil {
		return
	}
	f.ctx, f.cancel = context.WithCancel(ctx)
	ctx = f.ctx
	if s.eventBus != nil {
		filter := notification.SubscribeFilter{EventTypes: []notification.EventType{notification.EventRefreshComplete}}
		f.unsubscribe = s.eventBus.Subscribe(filter, func(notification.Event) { s.requestAllWorktrees() })
	}
	// The first poll requests every repository that has not been listed.
	f.running.Add(2)
	go func() {
		defer f.running.Done()
		s.listRequestedWorktrees(ctx)
	}()
	go func() {
		defer f.running.Done()
		s.superviseFamiliarWatcher(ctx)
	}()
	s.syncPollingLocked()
}

// superviseFamiliarWatcher starts and stops the polling when the aspect is
// enabled or disabled by another process, until ctx is done.
func (s *Server) superviseFamiliarWatcher(ctx context.Context) {
	for {
		timer := time.NewTimer(s.familiars.superviseEvery())
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		s.syncFamiliarWatcher()
	}
}

// syncFamiliarWatcher makes the polling match whether the aspect is enabled.
// Before StartFamiliarWatcher and after the server is closed it does nothing.
func (s *Server) syncFamiliarWatcher() {
	s.familiars.runMu.Lock()
	defer s.familiars.runMu.Unlock()
	s.syncPollingLocked()
}

// syncPollingLocked is syncFamiliarWatcher for a caller that holds runMu.
func (s *Server) syncPollingLocked() {
	f := s.familiars
	if f.ctx == nil || f.ctx.Err() != nil {
		return
	}
	enabled := s.familiarsEnabled()
	switch {
	case enabled && f.stopPolling == nil:
		s.startPollingLocked()
	case !enabled && f.stopPolling != nil:
		f.stopPolling()
		f.stopPolling = nil
		f.watcher.Store(f.newWatcher())
		f.lineage.Store(nil)
	}
}

func (s *Server) startPollingLocked() {
	f := s.familiars
	ctx, cancel := context.WithCancel(f.ctx)
	watcher := f.watcher.Load()
	done := make(chan struct{})
	go func() {
		defer close(done)
		watcher.Run(ctx)
	}()
	f.stopPolling = func() {
		cancel()
		<-done
	}
}

// stopFamiliarWatcher stops what StartFamiliarWatcher started and waits for it.
func (s *Server) stopFamiliarWatcher() {
	f := s.familiars
	f.runMu.Lock()
	if f.cancel == nil {
		f.runMu.Unlock()
		return
	}
	f.cancel()
	if f.unsubscribe != nil {
		f.unsubscribe()
	}
	f.runMu.Unlock()

	// Without the lock: the supervisor may be waiting for it.
	f.running.Wait()

	f.runMu.Lock()
	defer f.runMu.Unlock()
	if f.stopPolling != nil {
		f.stopPolling()
		f.stopPolling = nil
	}
}

// watchedRepos is what the poll joins sessions to. It runs no git: a
// repository that has not been listed yet is requested instead, once.
func (s *Server) watchedRepos() []familiar.Repo {
	paths := s.RepoPaths()
	s.requestWorktrees(s.notYetAsked(s.familiars.cache.Missing(paths))...)
	return s.familiars.cache.Repos(paths)
}

// notYetAsked returns the paths it has not returned before.
func (s *Server) notYetAsked(paths []string) []string {
	f := s.familiars
	f.dirtyMu.Lock()
	defer f.dirtyMu.Unlock()
	var unasked []string
	for _, path := range paths {
		if !f.asked[path] {
			f.asked[path] = true
			unasked = append(unasked, path)
		}
	}
	return unasked
}

func (s *Server) familiarPollEvery() (interval time.Duration) {
	s.readConfig(func() { interval = s.cfg.FamiliarPollEvery() })
	return interval
}

func (s *Server) publishFamiliarChanged() {
	notification.PublishIfBus(s.eventBus, notification.New(
		familiar.EventFamiliarChanged,
		notification.SeverityInfo,
		titleFamiliarsChanged,
		notification.AsSilent(),
	))
}

func (s *Server) publishSessionWaiting(row familiar.Familiar) {
	notification.PublishIfBus(s.eventBus, notification.New(
		familiar.EventSessionWaiting,
		notification.SeverityWarning,
		fmt.Sprintf(titleSessionWaitingFmt, cmp.Or(row.Session.Name, row.RepoName, unnamedSession)),
		notification.WithDetail(row.Session.WaitingFor),
		notification.WithRepoID(row.RepoID),
		notification.WithMetadata(metadataSessionID, row.Session.ID),
		notification.WithActionURL(routeFamiliars),
	))
}
