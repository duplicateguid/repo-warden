package server

// Familiars are the live agent sessions and the worktrees they are in. A
// familiar.Watcher polls the session registry, and a familiar.Cache holds what git
// last said about each repository, so that the poll runs no git. Requests that
// list worktrees write the cache, and so does one background goroutine that lists
// them when asked.
//
// With the Familiars aspect disabled the watcher does not run and no sessions are
// shown, but the cache is kept, and removing or pruning a worktree still reads the
// registry.

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/instructions"
)

const (
	// routeFamiliars is both the API route under /api and the page a session
	// notification opens.
	routeFamiliars = "/familiars"

	errReadSessions        = "reading the agent sessions failed: "
	titleFamiliarsChanged  = "Agent sessions changed"
	titleSessionWaitingFmt = "%s is waiting for you"
	unnamedSession         = "An agent session"
	metadataSessionID      = "sessionId"

	// detachedBranch is the branch git.RepoInfo gives a detached HEAD.
	detachedBranch = "HEAD"

	// prRetryDelay spaces the attempts to fetch a stale pull request list, so
	// that a failed fetch is retried long before the list's TTL has passed.
	prRetryDelay = 2 * time.Minute
)

// unfindableSessions is the Source of a server that cannot tell where the
// session registry is. Its sessions are unknown rather than none.
type unfindableSessions struct{ err error }

func (u unfindableSessions) Sessions() (familiar.Snapshot, error) {
	return familiar.Snapshot{Sessions: []familiar.Session{}}, u.err
}

// noSessions is the Source of a test server without one.
type noSessions struct{}

func (noSessions) Sessions() (familiar.Snapshot, error) {
	return familiar.Snapshot{Sessions: []familiar.Session{}}, nil
}

// familiarService is the state behind the familiars endpoints and watcher.
type familiarService struct {
	cache *familiar.Cache
	// watcher is replaced each time polling stops, so that it remembers no
	// session from before the aspect was disabled.
	watcher    atomic.Pointer[familiar.Watcher]
	newWatcher func() *familiar.Watcher
	// disabled is what the aspect's manifest last said.
	disabled atomic.Bool
	// superviseEvery is how often the manifest is checked for a change.
	superviseEvery func() time.Duration
	// lineage is who started whom, as last read; nil before the first read.
	// lineageMu serialises the reads.
	lineage     atomic.Pointer[familiar.Lineage]
	lineageMu   sync.Mutex
	lineageDirs familiar.LineageDirs
	// registryDir is where the sessions are read from, "" when the source
	// does not say.
	registryDir string

	// fetchPRs starts a background fetch of the pull request list. Nil leaves
	// the list as it is.
	fetchPRs  func()
	prMu      sync.Mutex
	prAttempt time.Time

	// dirty holds the repositories whose worktrees are to be listed again, moved
	// the directories whose repositories are, and kick wakes the goroutine that
	// lists them.
	dirtyMu sync.Mutex
	dirty   map[string]bool
	moved   map[string]bool
	kick    chan struct{}
	// asked holds the unlisted repositories the poll has already requested.
	asked map[string]bool

	// refresh joins the calls of a manual refresh.
	refresh refreshGate

	// runMu guards the fields below. ctx is what StartFamiliarWatcher was
	// given, and stopPolling is nil while the watcher is not running.
	runMu       sync.Mutex
	ctx         context.Context
	cancel      context.CancelFunc
	stopPolling func()
	unsubscribe func()
	running     sync.WaitGroup
}

// defaultSessionSource reads the registry Claude Code keeps.
func defaultSessionSource(logf func(format string, args ...any)) familiar.Source {
	dir, err := familiar.DefaultRegistryDir()
	if err != nil {
		logf("WARNING: familiars: %v\n", err)
		return unfindableSessions{err: err}
	}
	return familiar.NewRegistry(dir, nil)
}

// familiarsEnabled reports whether the Familiars aspect is enabled. It reads the
// manifest, so that a change by `arc aspect` is seen. One that cannot be read
// keeps the last answer, which starts as enabled: the aspect ships that way.
func (s *Server) familiarsEnabled() bool {
	if enabled, ok := s.aspectManager.EnabledOnDisk(codex.FamiliarsAspectName); ok {
		s.familiars.disabled.Store(!enabled)
	}
	return !s.familiars.disabled.Load()
}

// liveSessions returns the live sessions, including one the registry has only
// just lost. When the error is not nil the sessions are unknown: the snapshot
// then holds those last seen. When the snapshot's Skipped is above zero some
// registry files could not be read, so a session may be missing from it. In
// either case no worktree may be taken to be free: a prune must refuse when
// err != nil or Skipped > 0.
func (s *Server) liveSessions() (familiar.Snapshot, error) {
	return s.familiars.watcher.Load().Sessions()
}

// shownSessions is liveSessions for showing them: none, without reading the
// registry, while the Familiars aspect is disabled. A removal or a prune must
// use liveSessions.
func (s *Server) shownSessions() (familiar.Snapshot, error) {
	if !s.familiarsEnabled() {
		return familiar.Snapshot{}, nil
	}
	return s.liveSessions()
}

// anyToolHome reports whether Claude Code or Copilot is set up, from the same
// directories as the instructions report. It only looks for the two
// directories, so a request does not wait for a report to be built.
func (s *Server) anyToolHome() bool {
	opts, err := s.instructions.options()
	if err != nil {
		s.logf("familiars: %v\n", err)
		return false
	}
	return instructions.AnyToolHome(opts)
}

// latestSession returns the session with the given id. When several entries
// carry it, the one whose status changed last is returned.
func latestSession(sessions []familiar.Session, id string) (latest familiar.Session, found bool) {
	for _, session := range sessions {
		if session.ID == id && (!found || session.StatusSince.After(latest.StatusSince)) {
			latest, found = session, true
		}
	}
	return latest, found
}

// sessionsUnknown reports whether a failed read left nothing to go by.
func sessionsUnknown(snap familiar.Snapshot, err error) bool {
	return err != nil && len(snap.Sessions) == 0
}

func (s *Server) logf(format string, args ...any) {
	_, _ = fmt.Fprintf(s.logWriter, format, args...)
}

// reloadLineage reads again who started whom, on the worktree cadence rather
// than the session poll's. It reads nothing while the aspect is disabled.
func (s *Server) reloadLineage() {
	if !s.familiarsEnabled() {
		return
	}
	f := s.familiars
	f.lineageMu.Lock()
	defer f.lineageMu.Unlock()
	lineage := familiar.ReadLineage(f.lineageDirs)
	if previous := f.lineage.Swap(&lineage); previous != nil && !lineage.Equal(*previous) {
		s.publishFamiliarChanged()
	}
}

// currentLineage is what was last read, reading it first if nothing has been.
func (s *Server) currentLineage() familiar.Lineage {
	if s.familiars.lineage.Load() == nil {
		s.reloadLineage()
	}
	if lineage := s.familiars.lineage.Load(); lineage != nil {
		return *lineage
	}
	return familiar.Lineage{}
}

func (s *Server) worktreeStaleAfter() (staleAfter time.Duration) {
	s.readConfig(func() { staleAfter = s.cfg.WorktreeStaleAfter() })
	return staleAfter
}

func (s *Server) joinFamiliars(repos []familiar.Repo, sessions []familiar.Session) familiar.ListResponse {
	return familiar.Join(repos, sessions, time.Now(), s.worktreeStaleAfter())
}

// handleListFamiliars returns every session and worktree across repositories.
func (s *Server) handleListFamiliars(w http.ResponseWriter, r *http.Request) {
	s.reloadConfigIfChanged()
	if !s.familiarsEnabled() {
		// Not available: no rows, and every count at zero.
		writeJSON(w, http.StatusOK, s.joinFamiliars(nil, nil))
		return
	}
	paths := s.RepoPaths()
	s.loadMissingWorktrees(r.Context(), paths)

	snap, err := s.liveSessions()
	if sessionsUnknown(snap, err) {
		writeJSON(w, http.StatusInternalServerError, errorBody(errReadSessions+err.Error()))
		return
	}

	resp := s.joinFamiliars(s.familiars.cache.Repos(paths), snap.Sessions)
	resp.Available = snap.Available
	resp.ToolFound = s.anyToolHome()
	s.stampReadTimes(paths, &resp)
	s.currentLineage().Annotate(&resp, s.familiars.watcher.Load().NameOf)
	s.attachPRs(paths, resp.Rows)
	s.attachCleanup(r.Context(), paths, resp.Rows, snap, err)
	s.refreshStalePRs()
	writeJSON(w, http.StatusOK, resp)
}
