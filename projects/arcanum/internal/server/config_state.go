package server

import (
	"maps"
	"net/http"
	"slices"

	"udit.ca/arcanum/internal/config"
)

// updateConfig applies mutate to the live config and persists the result while
// holding cfgMu, so a mutation can never interleave with another writer's save.
func (s *Server) updateConfig(mutate func()) error {
	return s.updateConfigIf(func() bool {
		mutate()
		return true
	})
}

// updateConfigIf is updateConfig for callers that only know inside the critical
// section whether anything actually changed. Returning false skips the save, so
// a sweep that found nothing to update does not rewrite config.yaml. If the
// save fails the previous config is restored, so live state never diverges from
// what was persisted.
func (s *Server) updateConfigIf(mutate func() bool) error {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	// Fold in any edit another process made first, so this save extends it
	// instead of overwriting it with the daemon's older in-memory copy.
	s.reloadConfigIfChangedLocked()
	prev := *s.cfg
	// Clone what mutations edit in place; the copy above shares it.
	prev.AutoSyncExcludedRepos = slices.Clone(s.cfg.AutoSyncExcludedRepos)
	prev.Repos = slices.Clone(s.cfg.Repos)
	prev.Cantrips = maps.Clone(s.cfg.Cantrips)
	if !mutate() {
		return nil
	}
	if err := s.save(s.cfg); err != nil {
		// Persistence failed, so the live config must not keep a state the
		// caller was told was rejected (e.g. an unfrozen repo).
		*s.cfg = prev
		return err
	}
	s.cfgSource.markSeen()
	s.applyRunningConfigLocked()
	return nil
}

// applyRunningConfigLocked applies the settings that take effect without a
// restart to what was built or started with them. The caller holds cfgMu.
func (s *Server) applyRunningConfigLocked() {
	s.applySessionLimitLocked()
	s.applyRefreshIntervalLocked()
}

// applyRefreshIntervalLocked hands the configured refresh interval to the
// scheduler. It does not wait for a run under way, which takes cfgMu itself. The
// caller holds cfgMu.
func (s *Server) applyRefreshIntervalLocked() {
	if s.scheduler != nil {
		s.scheduler.SetInterval(s.cfg.RefreshEvery())
	}
}

// applySessionLimitLocked hands the configured session size limit to the
// running store, which otherwise keeps the one it was built with. The caller
// holds cfgMu.
func (s *Server) applySessionLimitLocked() {
	if s.sessions != nil {
		s.sessions.SetMaxSizeMB(s.cfg.MaxSessionSizeMB)
	}
}

// configRejection is a failure raised from inside a config critical section.
// The handler renders it after the lock is released, which keeps validation,
// mutation, and persistence in one atomic step without holding cfgMu across
// response writing.
type configRejection struct {
	status int
	msg    string
}

// mutateConfig runs a check-then-write mutation under cfgMu and persists the
// config when it succeeds. Handlers that must validate against current config
// state (a name that already exists, a key that does not) use it so no other
// writer can save between their check and their write. Like updateConfig it
// folds in external edits first and rolls back when the save fails.
func (s *Server) mutateConfig(mutate func() *configRejection) *configRejection {
	var bad *configRejection
	err := s.updateConfigIf(func() bool {
		bad = mutate()
		return bad == nil
	})
	if bad != nil {
		return bad
	}
	if err != nil {
		return &configRejection{status: http.StatusInternalServerError, msg: errSaveFailed}
	}
	return nil
}

// readConfig runs fn while holding cfgMu, for callers that read config fields a
// concurrent writer may be mutating.
func (s *Server) readConfig(fn func()) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	fn()
}

// RepoPaths returns a copy of the tracked repository paths, read under cfgMu.
// Like the other accessors it must not be called while holding the lock.
func (s *Server) RepoPaths() (paths []string) {
	s.readConfig(func() { paths = s.cfg.RepoPaths() })
	return paths
}

// repoSnapshot returns the tracked paths and their ecosystem metadata as of one
// moment, so a concurrent writer cannot make the two disagree.
func (s *Server) repoSnapshot() (paths []string, index map[string]config.RepoEcosystemInfo) {
	s.readConfig(func() {
		paths = s.cfg.RepoPaths()
		index = s.cfg.RepoEcosystemIndex()
	})
	return paths, index
}

// repoEcosystems returns one repository's ecosystem tags and paths.
func (s *Server) repoEcosystems(repoPath string) (tags []string, paths map[string][]string) {
	s.readConfig(func() {
		tags = s.cfg.RepoEcosystems(repoPath)
		paths = s.cfg.RepoEcosystemPaths(repoPath)
	})
	return tags, paths
}

// IsAutoSyncExcluded reports whether repoID is excluded from bulk sync. It
// reads under cfgMu and releases it before returning, so callers never hold the
// lock across Git operations.
func (s *Server) IsAutoSyncExcluded(repoID string) bool {
	excluded := false
	s.readConfig(func() { excluded = s.cfg.IsAutoSyncExcluded(repoID) })
	return excluded
}
