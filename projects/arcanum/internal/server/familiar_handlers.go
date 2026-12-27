package server

// Familiars are the live agent sessions and the worktrees they are in. A
// familiar.Watcher polls the session registry, and a familiar.Cache holds what
// git last said about each repository, so that the poll runs no git. The cache
// is written by the requests that list worktrees anyway, and by one background
// goroutine that lists them when asked: at startup, after a refresh of the
// repositories, when a session appears in or leaves a directory, and after a
// worktree removal or prune.
//
// The Familiars aspect can be disabled. The watcher then does not run and the
// sessions are not shown, but the worktree cache is still kept, and removing or
// pruning a worktree still reads the registry.

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/parallel"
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

	// dirty holds the repositories whose worktrees are to be listed again, and
	// kick wakes the goroutine that lists them.
	dirtyMu sync.Mutex
	dirty   map[string]bool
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

// repoResponse is a repository as the repository list sends it.
type repoResponse struct {
	*git.RepoInfo
	familiar.RepoSummary
}

// prKey identifies the branch a pull request is for.
type prKey struct {
	repo, branch string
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

// initFamiliars sets up the familiars state. Nothing runs until
// StartFamiliarWatcher.
func (s *Server) initFamiliars(source familiar.Source, lineageDirs familiar.LineageDirs, fetchPRs func()) {
	s.familiars = &familiarService{
		cache:       familiar.NewCache(),
		fetchPRs:    fetchPRs,
		lineageDirs: lineageDirs,
		dirty:       map[string]bool{},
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
			Moved: s.requestAllWorktrees,
		})
	}
	s.familiars.watcher.Store(s.familiars.newWatcher())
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

// loadWorktrees lists the worktrees of a repository and remembers them.
func (s *Server) loadWorktrees(repoPath string) ([]git.WorktreeInfo, error) {
	cache := s.familiars.cache
	ticket := cache.Ticket()
	worktrees, err := s.git.ListWorktrees(repoPath)
	if err != nil {
		// Remember a repository that could not be listed, so that the poll
		// does not ask for it again and again.
		if _, known := cache.Get(repoPath); !known || !isExistingDir(repoPath) {
			cache.Store(repoPath, ticket, familiar.RepoState{})
		}
		return nil, err
	}
	cache.Store(repoPath, ticket, familiar.RepoState{Worktrees: worktrees, Remote: git.GetRepoFullName(repoPath)})
	return worktrees, nil
}

// readRepoInfo is GetRepoInfo, remembering the worktrees it found.
func (s *Server) readRepoInfo(repoPath string) (*git.RepoInfo, error) {
	cache := s.familiars.cache
	ticket := cache.Ticket()
	info, err := s.git.GetRepoInfo(repoPath)
	if err != nil {
		return nil, err
	}
	state := familiar.RepoState{Worktrees: info.Worktrees, Remote: extractRepoFullName(info.RemoteURL)}
	if len(state.Worktrees) == 0 {
		cached, _ := cache.Get(repoPath)
		state.Worktrees = []git.WorktreeInfo{onlyWorktree(cached.Worktrees, repoPath, info)}
	}
	cache.Store(repoPath, ticket, state)
	return info, nil
}

// onlyWorktree is the main checkout of a repository without linked worktrees,
// which git.RepoInfo does not list. What the RepoInfo lacks is kept from the
// last listing.
func onlyWorktree(cached []git.WorktreeInfo, repoPath string, info *git.RepoInfo) git.WorktreeInfo {
	wt := git.WorktreeInfo{IsMain: true}
	if len(cached) == 1 && cached[0].IsMain {
		wt = cached[0]
	} else if resolved, err := filepath.EvalSymlinks(repoPath); err == nil {
		// Sessions report resolved directories, as git does.
		wt.Path = resolved
	} else {
		wt.Path = repoPath
	}
	wt.Branch, wt.Detached = info.Branch, info.Branch == detachedBranch
	if wt.Detached {
		wt.Branch = ""
	}
	wt.Status, wt.UncommittedChanges = info.Status, info.UncommittedChanges
	wt.Ahead, wt.Behind = info.Ahead, info.Behind
	return wt
}

// loadMissingWorktrees lists the repositories that have not been listed yet. A
// repository that cannot be listed has no rows.
func (s *Server) loadMissingWorktrees(paths []string) {
	parallel.Map(s.familiars.cache.Missing(paths), func(_ int, repoPath string) struct{} {
		s.loadAndLog(repoPath)
		return struct{}{}
	})
}

func (s *Server) loadAndLog(repoPath string) {
	if _, err := s.loadWorktrees(repoPath); err != nil {
		s.logf("familiars: %s: %v\n", repoPath, err)
	}
}

func (s *Server) logf(format string, args ...any) {
	_, _ = fmt.Fprintf(s.logWriter, format, args...)
}

// requestWorktrees has the background goroutine list these repositories again.
// It does not block.
func (s *Server) requestWorktrees(paths ...string) {
	if len(paths) == 0 {
		return
	}
	f := s.familiars
	f.dirtyMu.Lock()
	for _, path := range paths {
		f.dirty[path] = true
	}
	f.dirtyMu.Unlock()
	select {
	case f.kick <- struct{}{}:
	default:
	}
}

func (s *Server) requestAllWorktrees() {
	s.requestWorktrees(s.RepoPaths()...)
}

// takeRequested returns the repositories waiting to be listed, and clears them.
func (s *Server) takeRequested() []string {
	f := s.familiars
	f.dirtyMu.Lock()
	defer f.dirtyMu.Unlock()
	paths := make([]string, 0, len(f.dirty))
	for path := range f.dirty {
		paths = append(paths, path)
	}
	clear(f.dirty)
	return paths
}

// listRequestedWorktrees lists what requestWorktrees asks for until ctx is done.
func (s *Server) listRequestedWorktrees(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.familiars.kick:
		}
		parallel.Map(s.takeRequested(), func(_ int, repoPath string) struct{} {
			if ctx.Err() == nil {
				s.loadAndLog(repoPath)
			}
			return struct{}{}
		})
		if ctx.Err() == nil {
			s.reloadLineage()
		}
	}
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

// refreshingWorktrees runs next, which changes a repository's worktrees, and
// then has them listed again, so that a change that failed part of the way is
// not missed.
func (s *Server) refreshingWorktrees(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r)
		if repoPath := s.findRepoByID(chi.URLParam(r, "id")); repoPath != "" {
			s.requestWorktrees(repoPath)
		}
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

func (s *Server) worktreeStaleAfter() (staleAfter time.Duration) {
	s.readConfig(func() { staleAfter = s.cfg.WorktreeStaleAfter() })
	return staleAfter
}

func (s *Server) familiarPollEvery() (interval time.Duration) {
	s.readConfig(func() { interval = s.cfg.FamiliarPollEvery() })
	return interval
}

func (s *Server) joinFamiliars(repos []familiar.Repo, sessions []familiar.Session) familiar.ListResponse {
	return familiar.Join(repos, sessions, time.Now(), s.worktreeStaleAfter())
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

// handleListFamiliars returns every session and worktree across repositories.
func (s *Server) handleListFamiliars(w http.ResponseWriter, _ *http.Request) {
	s.reloadConfigIfChanged()
	if !s.familiarsEnabled() {
		// Not available: no rows, and every count at zero.
		writeJSON(w, http.StatusOK, s.joinFamiliars(nil, nil))
		return
	}
	paths := s.RepoPaths()
	s.loadMissingWorktrees(paths)

	snap, err := s.liveSessions()
	if sessionsUnknown(snap, err) {
		writeJSON(w, http.StatusInternalServerError, errorBody(errReadSessions+err.Error()))
		return
	}

	resp := s.joinFamiliars(s.familiars.cache.Repos(paths), snap.Sessions)
	resp.Available = snap.Available
	s.stampReadTimes(paths, &resp)
	s.currentLineage().Annotate(&resp, s.familiars.watcher.Load().NameOf)
	s.attachPRs(paths, resp.Rows)
	s.attachCleanup(paths, resp.Rows, snap, err)
	s.refreshStalePRs()
	writeJSON(w, http.StatusOK, resp)
}

// attachPRs sets the pull request of each row whose branch has one in the
// cached pull request list.
func (s *Server) attachPRs(paths []string, rows []familiar.Familiar) {
	remotes := make(map[string]string, len(paths))
	for _, path := range paths {
		state, _ := s.familiars.cache.Get(path)
		remotes[git.PathToID(path)] = state.Remote
	}
	prs := s.prsByBranch()
	for i := range rows {
		wt := rows[i].Worktree
		if wt == nil {
			continue
		}
		if ref, ok := prs[prKey{repo: remotes[rows[i].RepoID], branch: wt.Branch}]; ok {
			rows[i].PR = &ref
		}
	}
}

// attachCleanup sets on each row with a linked worktree what a clean-up would
// do with it: the decision of the prune endpoint, over the cached worktrees.
// snap and readErr are what reading the sessions returned.
func (s *Server) attachCleanup(paths []string, rows []familiar.Familiar, snap familiar.Snapshot, readErr error) {
	pruner := s.pruner()
	decisions := make(map[string]map[string]familiar.Cleanup, len(paths))
	for _, path := range paths {
		state, _ := s.familiars.cache.Get(path)
		decisions[git.PathToID(path)] = pruner.Preview(path, state.Worktrees, snap, readErr)
	}
	for i := range rows {
		wt := rows[i].Worktree
		if wt == nil {
			continue
		}
		if decision, ok := decisions[rows[i].RepoID][wt.Path]; ok {
			rows[i].Cleanup = &decision
		}
	}
}

// prsByBranch indexes the cached pull requests by the branch they are for.
func (s *Server) prsByBranch() map[prKey]familiar.PRRef {
	s.prCacheMu.RLock()
	defer s.prCacheMu.RUnlock()
	prs := make(map[prKey]familiar.PRRef, len(s.prCache))
	for _, pr := range s.prCache {
		// A head branch named like its base is a fork's default branch, not
		// the local branch of that name.
		if pr.RepoFullName == "" || pr.HeadBranch == "" || pr.HeadBranch == pr.BaseBranch {
			continue
		}
		prs[prKey{repo: pr.RepoFullName, branch: pr.HeadBranch}] = familiar.PRRef{
			Number: pr.Number, URL: pr.URL, State: pr.State, IsDraft: pr.IsDraft,
			Title: pr.Title, Checks: pr.CheckStatus, Review: pr.ReviewDecision,
		}
	}
	return prs
}

// refreshStalePRs fetches the pull request list in the background when it has
// outlived its TTL, trying at most once per prRetryDelay. Its completion is
// announced, so the rows pick the pull requests up on the next request.
func (s *Server) refreshStalePRs() {
	f := s.familiars
	if f.fetchPRs == nil {
		return
	}
	ttl := s.prCacheTTL()
	s.prCacheMu.RLock()
	stale := time.Since(s.prCacheTime) > ttl
	s.prCacheMu.RUnlock()

	f.prMu.Lock()
	due := stale && time.Since(f.prAttempt) > prRetryDelay
	if due {
		f.prAttempt = time.Now()
	}
	f.prMu.Unlock()
	if due {
		f.fetchPRs()
	}
}

// worktreeViews adds to each worktree of the repository at repoPath its state,
// most urgent session and pull request. When the sessions are unknown the
// worktrees are returned without them.
func (s *Server) worktreeViews(repoPath string, worktrees []git.WorktreeInfo) []familiar.Worktree {
	views := make([]familiar.Worktree, len(worktrees))
	for i, wt := range worktrees {
		views[i] = familiar.Worktree{WorktreeInfo: wt}
	}
	snap, err := s.shownSessions()
	if sessionsUnknown(snap, err) {
		return views
	}
	// With the aspect off no sessions are read, so none can be ruled out.
	sessionsConsidered := s.familiarsEnabled()

	paths := s.RepoPaths()
	rows := s.repoRows(paths, repoPath, worktrees, snap.Sessions)
	s.attachPRs(paths, rows)

	byPath := make(map[string]familiar.Familiar, len(rows))
	// Rows are most urgent first, so the first of a worktree is its state.
	for i := len(rows) - 1; i >= 0; i-- {
		byPath[rows[i].Worktree.Path] = rows[i]
	}
	for i := range views {
		row, ok := byPath[views[i].Path]
		if !ok {
			continue
		}
		views[i].State, views[i].StateSince = row.State, row.StateSince
		views[i].Session, views[i].PR = row.Session, row.PR
		views[i].NothingToLose = sessionsConsidered && row.NothingToLose
	}
	return views
}

// repoRows are the rows of one repository, joined among all of them so that a
// session in a nested repository is not counted for the outer one. The
// repository comes first, so that it keeps the worktrees another entry lists
// too.
func (s *Server) repoRows(paths []string, repoPath string, worktrees []git.WorktreeInfo, sessions []familiar.Session) []familiar.Familiar {
	var others []string
	for _, path := range paths {
		if path != repoPath {
			others = append(others, path)
		}
	}
	repo := familiar.NewRepo(repoPath, worktrees)
	repos := append([]familiar.Repo{repo}, s.familiars.cache.Repos(others)...)

	var rows []familiar.Familiar
	for _, row := range s.joinFamiliars(repos, sessions).Rows {
		if row.RepoID == repo.ID {
			rows = append(rows, row)
		}
	}
	return rows
}

// summariseRepos adds to each listed repository what its card shows of its
// worktrees. repos is in the order of paths.
func (s *Server) summariseRepos(paths []string, repos []*git.RepoInfo) []repoResponse {
	states := s.worktreeStates(paths)
	out := make([]repoResponse, len(repos))
	for i, info := range repos {
		out[i] = repoResponse{RepoInfo: info, RepoSummary: familiar.RepoSummary{
			WorktreeState: s.mostUrgentOf(paths[i], states),
			WorktreeCount: linkedCount(info.Worktrees),
		}}
	}
	return out
}

// worktreeStates is the most urgent state of each worktree by path, empty when
// the sessions are unknown.
func (s *Server) worktreeStates(paths []string) map[string]familiar.WorktreeState {
	states := map[string]familiar.WorktreeState{}
	snap, err := s.shownSessions()
	if sessionsUnknown(snap, err) {
		return states
	}
	// Rows are most urgent first.
	for _, row := range s.joinFamiliars(s.familiars.cache.Repos(paths), snap.Sessions).Rows {
		if _, seen := states[row.Worktree.Path]; !seen {
			states[row.Worktree.Path] = row.State
		}
	}
	return states
}

// mostUrgentOf is the most urgent of the states of a repository's worktrees,
// which it may share with another entry.
func (s *Server) mostUrgentOf(repoPath string, states map[string]familiar.WorktreeState) familiar.WorktreeState {
	var most familiar.WorktreeState
	cached, _ := s.familiars.cache.Get(repoPath)
	for _, wt := range cached.Worktrees {
		if state, ok := states[wt.Path]; ok && state.Urgency() < most.Urgency() {
			most = state
		}
	}
	return most
}

// linkedCount counts the worktrees other than the main checkout.
func linkedCount(worktrees []git.WorktreeInfo) int {
	count := 0
	for _, wt := range worktrees {
		if !wt.IsMain {
			count++
		}
	}
	return count
}
