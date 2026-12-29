package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	gh "udit.ca/arcanum/internal/github"
	"udit.ca/arcanum/internal/notification"
)

const (
	famRepo    = "/srv/demo/app"
	famTree    = "/srv/demo/app-feature"
	famOutside = "/srv/demo/notes"
	famBranch  = "feature"
	famPRURL   = "https://github.com/test/repo/pull/7"
	famWait    = 5 * time.Second
)

var errRegistry = errors.New("registry unreadable")

// famCommit is fixed so that listing the worktrees twice changes nothing.
var famCommit = time.Now()

type fakeSource struct {
	mu       sync.Mutex
	sessions []familiar.Session
	missing  bool
	skipped  int
	err      error
}

func (f *fakeSource) Sessions() (familiar.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return familiar.Snapshot{Available: !f.missing, Sessions: slices.Clone(f.sessions), Skipped: f.skipped}, f.err
}

func (f *fakeSource) set(sessions ...familiar.Session) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions, f.err = sessions, nil
}

func (f *fakeSource) fail() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions, f.err = nil, errRegistry
}

// famGit lists a main checkout and one linked worktree for every repository,
// and sends each listed path to listed when that is not nil.
type famGit struct {
	mockGit
	mu     sync.Mutex
	calls  int
	listed chan string
}

func newFamGit() *famGit {
	g := &famGit{}
	g.listWorktrees = func(path string) ([]git.WorktreeInfo, error) {
		g.mu.Lock()
		g.calls++
		g.mu.Unlock()
		if g.listed != nil {
			g.listed <- path
		}
		return famWorktrees(), nil
	}
	return g
}

func (g *famGit) listings() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}

func famWorktrees() []git.WorktreeInfo {
	return []git.WorktreeInfo{
		{Path: famRepo, Branch: "main", IsMain: true},
		{Path: famTree, Branch: famBranch, LastCommitAt: famCommit},
	}
}

func famSession(id, cwd string, status familiar.SessionStatus) familiar.Session {
	return familiar.Session{ID: id, Name: "demo " + id, Cwd: cwd, Status: status}
}

func newFamServer(t *testing.T, g GitService, source familiar.Source) *Server {
	t.Helper()
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: famRepo}}}
	s := NewWithDeps(cfg, g, &mockScanner{}, func(*config.Config) error { return nil },
		WithSessionDir(t.TempDir()), WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()),
		WithTestSessionSource(source))
	s.logWriter = io.Discard
	t.Cleanup(s.Close)
	return s
}

func useGitHubRunner(t *testing.T) {
	t.Helper()
	old := git.DefaultRunner()
	git.SetRunner(&fakeGitHubRunner{})
	t.Cleanup(func() { git.SetRunner(old) })
}

func serve(t *testing.T, s *Server, method, path, body string, out any) int {
	t.Helper()
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	var resp *http.Response
	var err error
	switch method {
	case http.MethodDelete:
		resp = doDelete(t, ts.URL+path, body)
	case http.MethodPost:
		resp, err = http.Post(ts.URL+path, mimeApplicationJSON, strings.NewReader(body))
	default:
		resp, err = http.Get(ts.URL + path)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(famWait):
		t.Fatal("nothing received")
		var zero T
		return zero
	}
}

// awaitStored waits until the notification store has persisted want entries. It
// writes on its own goroutine, which would otherwise race the removal of the
// test's temporary directory.
func awaitStored(t *testing.T, s *Server, want int) {
	t.Helper()
	deadline := time.Now().Add(famWait)
	for time.Now().Before(deadline) {
		_, total, err := s.notifStore.List(notification.ListFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if total == want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("the store never held %d notifications", want)
}

func TestHandleListFamiliars(t *testing.T) {
	useGitHubRunner(t)
	source := &fakeSource{}
	source.set(
		famSession("one", famTree, familiar.StatusWaiting),
		famSession("two", famOutside, familiar.StatusBusy),
	)
	g := newFamGit()
	s := newFamServer(t, g, source)
	s.prCache = []prItem{
		{SearchPRInfo: gh.SearchPRInfo{Number: 7, URL: famPRURL, State: "OPEN", IsDraft: true,
			RepoFullName: "test/repo", HeadBranch: famBranch, BaseBranch: "main"}},
		// A fork's default branch is not the local one.
		{SearchPRInfo: gh.SearchPRInfo{Number: 8, RepoFullName: "test/repo", HeadBranch: "main", BaseBranch: "main"}},
	}

	var resp familiar.ListResponse
	for range 2 {
		if status := serve(t, s, http.MethodGet, "/api/familiars", "", &resp); status != http.StatusOK {
			t.Fatalf("status %d", status)
		}
	}
	if g.listings() != 1 {
		t.Errorf("listed %d times, want the cache to be used", g.listings())
	}
	if !resp.Available || len(resp.Rows) != 1 || len(resp.Unattached) != 1 {
		t.Fatalf("response = %+v", resp)
	}
	row := resp.Rows[0]
	if row.State != familiar.StateNeedsYou || row.RepoID != git.PathToID(famRepo) || row.Worktree.Path != famTree {
		t.Errorf("row = %+v", row)
	}
	want := familiar.PRRef{Number: 7, URL: famPRURL, State: "OPEN", IsDraft: true}
	if row.PR == nil || *row.PR != want {
		t.Errorf("PR = %+v, want %+v", row.PR, want)
	}
	if resp.Counts[familiar.StateNeedsYou] != 1 || resp.Counts[familiar.StateActive] != 1 {
		t.Errorf("counts = %v", resp.Counts)
	}
}

func TestHandleListFamiliarsSessionReads(t *testing.T) {
	tests := []struct {
		name          string
		prepare       func(s *Server, f *fakeSource)
		wantStatus    int
		wantAvailable bool
		wantState     familiar.WorktreeState
	}{
		{"no registry", func(_ *Server, f *fakeSource) { f.missing = true }, http.StatusOK, false, familiar.StateParked},
		{"unknown sessions", func(_ *Server, f *fakeSource) { f.fail() }, http.StatusInternalServerError, false, ""},
		{"last seen sessions", func(s *Server, f *fakeSource) {
			f.set(famSession("one", famTree, familiar.StatusBusy))
			s.familiars.watcher.Load().Poll()
			f.fail()
		}, http.StatusOK, true, familiar.StateActive},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := &fakeSource{}
			s := newFamServer(t, newFamGit(), source)
			s.loadMissingWorktrees(t.Context(), s.RepoPaths())
			tt.prepare(s, source)

			var resp familiar.ListResponse
			status := serve(t, s, http.MethodGet, "/api/familiars", "", &resp)
			if status != tt.wantStatus {
				t.Fatalf("status %d, want %d", status, tt.wantStatus)
			}
			if status != http.StatusOK {
				return
			}
			if resp.Available != tt.wantAvailable || len(resp.Rows) != 1 || resp.Rows[0].State != tt.wantState {
				t.Errorf("response = %+v", resp)
			}
		})
	}
}

func TestRefreshStalePRs(t *testing.T) {
	s := newFamServer(t, newFamGit(), &fakeSource{})
	s.refreshStalePRs() // no fetcher

	fetched := 0
	s.familiars.fetchPRs = func() { fetched++ }
	s.prCacheTime = time.Now()
	s.refreshStalePRs()
	if fetched != 0 {
		t.Fatal("fetched a fresh list")
	}
	s.prCacheTime = time.Time{}
	s.refreshStalePRs()
	s.refreshStalePRs()
	if fetched != 1 {
		t.Errorf("fetched %d times, want one attempt per delay", fetched)
	}
	// A fetch that failed leaves the list stale, and is retried well within
	// the TTL.
	s.familiars.prAttempt = time.Now().Add(-prRetryDelay - time.Second)
	s.refreshStalePRs()
	if fetched != 2 {
		t.Errorf("fetched %d times, want a retry after the delay", fetched)
	}
}

func TestPRCacheTTL(t *testing.T) {
	tests := []struct {
		name    string
		minutes int
		want    time.Duration
	}{
		{"set", 5, 5 * time.Minute},
		{"unset", 0, config.DefaultPRCacheTTLMinutes * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newFamServer(t, newFamGit(), &fakeSource{})
			s.cfg.PRCacheTTLMinutes = tt.minutes
			if got := s.prCacheTTL(); got != tt.want {
				t.Errorf("ttl = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWorktreeResponsesCarryStateAndSession(t *testing.T) {
	id := git.PathToID(famRepo)
	tests := []struct {
		name        string
		prepare     func(f *fakeSource)
		wantMain    familiar.WorktreeState
		wantTree    familiar.WorktreeState
		wantSession string
	}{
		{"no sessions", func(*fakeSource) {}, "", familiar.StateParked, ""},
		{"most urgent session", func(f *fakeSource) {
			f.set(
				famSession("busy", famTree, familiar.StatusBusy),
				famSession("waiting", famTree, familiar.StatusWaiting),
				famSession("main", famRepo, familiar.StatusIdle),
			)
		}, familiar.StateResting, familiar.StateNeedsYou, "waiting"},
		{"unknown sessions", func(f *fakeSource) { f.fail() }, "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := &fakeSource{}
			tt.prepare(source)
			s := newFamServer(t, newFamGit(), source)

			var body struct {
				Worktrees []familiar.Worktree `json:"worktrees"`
			}
			if status := serve(t, s, http.MethodGet, "/api/repos/"+id+"/worktrees", "", &body); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			if len(body.Worktrees) != 2 {
				t.Fatalf("worktrees = %+v", body.Worktrees)
			}
			main, tree := body.Worktrees[0], body.Worktrees[1]
			if main.State != tt.wantMain || tree.State != tt.wantTree {
				t.Errorf("states = %q, %q", main.State, tree.State)
			}
			gotSession := ""
			if tree.Session != nil {
				gotSession = tree.Session.ID
			}
			if gotSession != tt.wantSession {
				t.Errorf("session = %q, want %q", gotSession, tt.wantSession)
			}
		})
	}
}

func TestRemoveWorktreeReplacesTheCache(t *testing.T) {
	g := newFamGit()
	s := newFamServer(t, g, &fakeSource{})
	s.loadMissingWorktrees(t.Context(), s.RepoPaths())
	removed := false
	g.removeWorktree = func(string, string, bool) error {
		removed = true
		return nil
	}
	g.listWorktrees = func(string) ([]git.WorktreeInfo, error) {
		if removed {
			return famWorktrees()[:1], nil
		}
		return famWorktrees(), nil
	}

	path := "/api/repos/" + git.PathToID(famRepo) + "/worktrees"
	if status := serve(t, s, http.MethodDelete, path, `{"path":"`+famTree+`"}`, nil); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	state, _ := s.familiars.cache.Get(famRepo)
	if len(state.Worktrees) != 1 {
		t.Errorf("cache still holds %+v", state.Worktrees)
	}
	if got := s.takeRequested(); !slices.Equal(got, []string{famRepo}) {
		t.Errorf("requested %v", got)
	}
}

func TestFailedWorktreeChangeRequestsAListing(t *testing.T) {
	source := &fakeSource{}
	source.fail()
	s := newFamServer(t, newFamGit(), source)

	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	for _, id := range []string{git.PathToID(famRepo), "unknown"} {
		resp, err := http.Post(ts.URL+"/api/repos/"+id+"/worktrees/prune", mimeApplicationJSON, nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}
	if got := s.takeRequested(); !slices.Equal(got, []string{famRepo}) {
		t.Errorf("requested %v", got)
	}
}

func TestHandleListReposSummarisesWorktrees(t *testing.T) {
	linked := func(p string) (*git.RepoInfo, error) {
		return &git.RepoInfo{ID: git.PathToID(p), Path: p, Branch: "main", Worktrees: famWorktrees()}, nil
	}
	single := func(p string) (*git.RepoInfo, error) {
		return &git.RepoInfo{ID: git.PathToID(p), Path: p, Branch: "main"}, nil
	}
	tests := []struct {
		name      string
		info      func(string) (*git.RepoInfo, error)
		prepare   func(f *fakeSource)
		wantState familiar.WorktreeState
		wantCount int
	}{
		{"linked worktree", linked, func(*fakeSource) {}, familiar.StateParked, 1},
		{"waiting session", linked, func(f *fakeSource) {
			f.set(famSession("one", famTree, familiar.StatusWaiting))
		}, familiar.StateNeedsYou, 1},
		{"session in an only checkout", single, func(f *fakeSource) {
			f.set(famSession("one", famRepo, familiar.StatusBusy))
		}, familiar.StateActive, 0},
		{"no worktrees", single, func(*fakeSource) {}, "", 0},
		{"unknown sessions", linked, func(f *fakeSource) { f.fail() }, "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := &fakeSource{}
			tt.prepare(source)
			g := &mockGit{getRepoInfo: tt.info}
			s := newFamServer(t, g, source)

			var repos []repoResponse
			if status := serve(t, s, http.MethodGet, "/api/repos", "", &repos); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			if len(repos) != 1 || repos[0].RepoInfo == nil {
				t.Fatalf("repos = %+v", repos)
			}
			if repos[0].WorktreeState != tt.wantState || repos[0].WorktreeCount != tt.wantCount {
				t.Errorf("summary = %+v", repos[0].RepoSummary)
			}
		})
	}
}

func TestOnlyWorktree(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	listed := []git.WorktreeInfo{{Path: famRepo, IsMain: true, Head: "abc1234", Branch: "old"}}

	tests := []struct {
		name   string
		cached []git.WorktreeInfo
		path   string
		branch string
		want   git.WorktreeInfo
	}{
		{"keeps the last listing", listed, famRepo, "main",
			git.WorktreeInfo{Path: famRepo, IsMain: true, Head: "abc1234", Branch: "main", Ahead: 2}},
		{"resolves a symlink", nil, link, "main",
			git.WorktreeInfo{Path: resolved, IsMain: true, Branch: "main", Ahead: 2}},
		{"missing directory", nil, famRepo, "main",
			git.WorktreeInfo{Path: famRepo, IsMain: true, Branch: "main", Ahead: 2}},
		{"detached", famWorktrees(), famRepo, detachedBranch,
			git.WorktreeInfo{Path: famRepo, IsMain: true, Detached: true, Ahead: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := onlyWorktree(tt.cached, tt.path, &git.RepoInfo{Branch: tt.branch, Ahead: 2})
			if got != tt.want {
				t.Errorf("onlyWorktree = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestReadRepoInfoError(t *testing.T) {
	g := &mockGit{getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, errors.New("boom") }}
	s := newFamServer(t, g, &fakeSource{})
	if _, err := s.readRepoInfo(t.Context(), famRepo); err == nil {
		t.Fatal("want an error")
	}
	if _, ok := s.familiars.cache.Get(famRepo); ok {
		t.Error("a failed read was cached")
	}
}

func TestLoadWorktreesError(t *testing.T) {
	existing := t.TempDir()
	tests := []struct {
		name     string
		path     string
		wantKept int
	}{
		{"keeps the last listing", existing, 2},
		{"forgets a deleted repository", filepath.Join(existing, "gone"), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newFamGit()
			s := newFamServer(t, g, &fakeSource{})
			if _, err := s.loadWorktrees(t.Context(), tt.path); err != nil {
				t.Fatal(err)
			}
			g.listWorktrees = func(string) ([]git.WorktreeInfo, error) { return nil, errors.New("boom") }
			s.loadAndLog(t.Context(), tt.path)
			state, ok := s.familiars.cache.Get(tt.path)
			if !ok || len(state.Worktrees) != tt.wantKept {
				t.Errorf("cache = %+v, %v", state, ok)
			}
		})
	}
}

func TestWatchedReposRequestsWhatIsMissing(t *testing.T) {
	g := newFamGit()
	s := newFamServer(t, g, &fakeSource{})
	if repos := s.watchedRepos(); len(repos) != 0 {
		t.Fatalf("repos = %+v", repos)
	}
	if got := s.takeRequested(); !slices.Equal(got, []string{famRepo}) {
		t.Errorf("requested %v", got)
	}
	s.watchedRepos()
	if got := s.takeRequested(); len(got) != 0 {
		t.Errorf("requested %v a second time", got)
	}
	if g.listings() != 0 {
		t.Error("the poll ran git")
	}
}

func TestLatestSession(t *testing.T) {
	older := famSession("one", famRepo, familiar.StatusIdle)
	newer := famSession("one", famTree, familiar.StatusBusy)
	newer.StatusSince = time.Now()

	source := &fakeSource{}
	s := newFamServer(t, newFamGit(), source)
	source.set(older, newer)

	snap, err := s.liveSessions()
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := latestSession(snap.Sessions, "one"); !ok || got.Cwd != famTree {
		t.Errorf("latestSession = %+v, %v", got, ok)
	}
	if _, ok := latestSession(snap.Sessions, "other"); ok {
		t.Error("found an unknown id")
	}
	source.skipped = 2
	if snap, err := s.liveSessions(); err != nil || snap.Skipped != 2 {
		t.Errorf("liveSessions = %+v, %v, want the skipped files", snap, err)
	}
	source.fail()
	if _, err := s.liveSessions(); !errors.Is(err, errRegistry) {
		t.Errorf("failed read: %v", err)
	}
}

func TestSessionNotifications(t *testing.T) {
	s := newFamServer(t, newFamGit(), &fakeSource{})
	published := make(chan notification.Notification, 4)
	unsubscribe := s.eventBus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) {
		published <- e.Notification
	})
	defer unsubscribe()

	session := famSession("one", famTree, familiar.StatusWaiting)
	session.WaitingFor = "permission prompt"
	s.publishSessionWaiting(familiar.Familiar{RepoID: "repo-id", RepoName: "app", Session: &session})
	got := receive(t, published)
	if got.Type != familiar.EventSessionWaiting || got.Silent || got.RepoID != "repo-id" {
		t.Errorf("notification = %+v", got)
	}
	if got.Category() != familiar.SessionWaitingCategory || got.ActionURL != routeFamiliars {
		t.Errorf("category %q, action %q", got.Category(), got.ActionURL)
	}
	if got.Title != "demo one is waiting for you" || got.Detail != session.WaitingFor ||
		got.Metadata[metadataSessionID] != "one" {
		t.Errorf("notification = %+v", got)
	}

	s.publishSessionWaiting(familiar.Familiar{Session: &familiar.Session{ID: "two"}})
	if got := receive(t, published); got.Title != unnamedSession+" is waiting for you" {
		t.Errorf("title = %q", got.Title)
	}

	s.publishFamiliarChanged()
	if got := receive(t, published); got.Type != familiar.EventFamiliarChanged || !got.Silent {
		t.Errorf("notification = %+v", got)
	}
	awaitStored(t, s, 2) // the silent signal is not stored
}

func TestFamiliarWatcherEndToEnd(t *testing.T) {
	t.Parallel()
	source := &fakeSource{}
	source.set(famSession("one", famTree, familiar.StatusBusy))
	g := newFamGit()
	g.listed = make(chan string, 16)
	s := newFamServer(t, g, source)
	s.cfg.FamiliarPollInterval = 1

	types := make(chan notification.EventType, 16)
	filter := notification.SubscribeFilter{EventTypes: []notification.EventType{
		familiar.EventSessionWaiting, familiar.EventFamiliarChanged,
	}}
	unsubscribe := s.eventBus.Subscribe(filter, func(e notification.Event) { types <- e.Notification.Type })
	defer unsubscribe()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.StartFamiliarWatcher(ctx)
	s.StartFamiliarWatcher(ctx) // does nothing

	receive(t, g.listed) // the startup listing
	s.eventBus.Publish(notification.Event{Notification: notification.New(
		notification.EventRefreshComplete, notification.SeverityInfo, "refreshed")})
	receive(t, g.listed) // the listing after a refresh

	// The listing is reported as a change once a poll has seen it, so wait for
	// that before changing the sessions.
	if got := receive(t, types); got != familiar.EventFamiliarChanged {
		t.Fatalf("got %q", got)
	}
	source.set(famSession("one", famTree, familiar.StatusWaiting))
	got := []notification.EventType{receive(t, types), receive(t, types)}
	want := []notification.EventType{familiar.EventSessionWaiting, familiar.EventFamiliarChanged}
	if !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
	awaitStored(t, s, 2) // the refresh and the waiting session

	s.Close()
	s.Close() // stopping twice is safe
}

func TestDefaultSessionSource(t *testing.T) {
	logged := 0
	logf := func(string, ...any) { logged++ }

	t.Setenv("HOME", t.TempDir())
	if _, ok := defaultSessionSource(logf).(*familiar.Registry); !ok || logged != 0 {
		t.Errorf("want the registry, logged %d", logged)
	}
	t.Setenv("HOME", "")
	source := defaultSessionSource(logf)
	if snap, err := source.Sessions(); err == nil || len(snap.Sessions) != 0 || logged != 1 {
		t.Errorf("want unknown sessions and a warning, got %+v, %v, logged %d", snap, err, logged)
	}
}

// A session in a repository nested in another's worktree belongs to the nested
// one only.
func TestWorktreeViewsIgnoreNestedRepositories(t *testing.T) {
	nested := famTree + "/vendor/lib"
	source := &fakeSource{}
	source.set(famSession("one", nested, familiar.StatusBusy))
	g := newFamGit()
	s := newFamServer(t, g, source)
	s.cfg.Repos = append(s.cfg.Repos, config.RepoEntry{Path: nested})
	s.familiars.cache.Store(nested, s.familiars.cache.Ticket(), familiar.RepoState{
		Worktrees: []git.WorktreeInfo{{Path: nested, IsMain: true}},
	})

	for _, view := range s.worktreeViews(famRepo, famWorktrees()) {
		if view.Session != nil {
			t.Errorf("%s carries the nested repository's session", view.Path)
		}
	}
}

// Two tracked entries can be worktrees of one repository. The session in the
// shared worktree shows under either, and once in the list of all of them.
func TestSharedWorktrees(t *testing.T) {
	source := &fakeSource{}
	source.set(famSession("one", famTree, familiar.StatusBusy))
	g := newFamGit()
	g.getRepoInfo = func(p string) (*git.RepoInfo, error) {
		return &git.RepoInfo{ID: git.PathToID(p), Path: p, Branch: "main", Worktrees: famWorktrees()}, nil
	}
	s := newFamServer(t, g, source)
	s.cfg.Repos = append(s.cfg.Repos, config.RepoEntry{Path: famTree})

	var repos []repoResponse
	if status := serve(t, s, http.MethodGet, "/api/repos", "", &repos); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	for _, repo := range repos {
		if repo.WorktreeState != familiar.StateActive {
			t.Errorf("%s: state %q", repo.Path, repo.WorktreeState)
		}
	}
	for _, repoPath := range []string{famRepo, famTree} {
		views := s.worktreeViews(repoPath, famWorktrees())
		if views[1].State != familiar.StateActive || views[1].Session == nil {
			t.Errorf("%s: shared worktree = %+v", repoPath, views[1])
		}
	}
	var resp familiar.ListResponse
	if status := serve(t, s, http.MethodGet, "/api/familiars", "", &resp); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	if len(resp.Rows) != 1 || resp.Rows[0].State != familiar.StateActive {
		t.Errorf("rows = %+v", resp.Rows)
	}
}
