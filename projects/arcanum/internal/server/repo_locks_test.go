package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/repolock"
	"udit.ca/arcanum/internal/scheduler"
)

// blockingRunner is git for a sync of an up-to-date default branch, whose fetch
// lasts until release is closed.
type blockingRunner struct {
	fetching chan struct{}
	release  chan struct{}

	mu      sync.Mutex
	fetches int
}

func (r *blockingRunner) Run(_ context.Context, repoPath string, args ...string) (string, error) {
	switch {
	case args[0] == "fetch":
		r.mu.Lock()
		r.fetches++
		first := r.fetches == 1
		r.mu.Unlock()
		if first {
			close(r.fetching)
		}
		<-r.release
	case args[0] == "symbolic-ref":
		return "refs/remotes/origin/main", nil
	case args[0] == "rev-list":
		return "0\t0", nil
	case slices.Contains(args, "--git-common-dir"):
		return repoPath, nil
	case slices.Contains(args, "--git-dir"):
		return "/nonexistent", nil
	case slices.Contains(args, "--show-current"):
		return "main", nil
	}
	return "", nil
}

func (r *blockingRunner) fetchCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.fetches
}

// realSync syncs with package git, and does the rest like the mock.
type realSync struct{ *mockGit }

func (realSync) SyncRepo(ctx context.Context, repoPath string, options ...git.SyncOption) (*git.SyncResult, error) {
	return git.SyncRepo(ctx, repoPath, options...)
}

// runEnd is a log that says when a scheduled run is over.
type runEnd struct {
	once sync.Once
	over chan struct{}
}

func (l *runEnd) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "Auto-sync stopped") {
		l.once.Do(func() { close(l.over) })
	}
	return len(p), nil
}

// TestRequestsDuringAScheduledSync overlaps every request that changes a
// repository with a scheduled sync of it.
func TestRequestsDuringAScheduledSync(t *testing.T) {
	repo := t.TempDir()
	id := git.PathToID(repo)
	runner := &blockingRunner{fetching: make(chan struct{}), release: make(chan struct{})}
	git.SetRunner(runner)
	t.Cleanup(func() { git.SetRunner(nil) })
	ran := func() error { return errors.New("ran while the repository was busy") }
	mock := &mockGit{
		getRepoInfo:  func(p string) (*git.RepoInfo, error) { return &git.RepoInfo{Path: p}, nil },
		pull:         func(string) error { return ran() },
		amendAndPush: func(string, string, bool) error { return ran() },
	}
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repo}}}, realSync{mock}, &mockScanner{},
		func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(srv.Close)

	log := &runEnd{over: make(chan struct{})}
	sched := scheduler.New(nil, log)
	srv.SetScheduler(sched)
	sched.Start(t.Context(), time.Millisecond, srv.RepoPaths)
	<-runner.fetching
	defer func() {
		sched.Stop()
		close(runner.release)
		<-log.over
	}()

	tests := []struct {
		name       string
		target     string
		wantStatus int
		wantBody   string
	}{
		{name: "sync", target: "/api/repos/" + id + "/sync", wantStatus: http.StatusOK, wantBody: `"status":"skipped","detail":"already syncing","busy":true`},
		{name: "sync all", target: "/api/sync", wantStatus: http.StatusOK, wantBody: `"status":"skipped","detail":"already syncing","busy":true`},
		{name: "manual refresh", target: "/api/refresh", wantStatus: http.StatusOK, wantBody: `"status":"skipped","detail":"already syncing","busy":true`},
		{name: "pull", target: "/api/repos/" + id + "/pull", wantStatus: http.StatusConflict, wantBody: repolock.ErrBusy.Error()},
		{name: "amend", target: "/api/repos/" + id + "/amend", wantStatus: http.StatusConflict, wantBody: repolock.ErrBusy.Error()},
		{name: "refresh branches", target: "/api/repos/" + id + "/refresh-branches", wantStatus: http.StatusConflict, wantBody: repolock.ErrBusy.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := serveRecorder(srv, http.MethodPost, tt.target, "")
			requireStatus(t, rr, tt.wantStatus)
			if !strings.Contains(rr.Body.String(), tt.wantBody) {
				t.Errorf("body = %s, want %s", rr.Body.String(), tt.wantBody)
			}
		})
	}
	if got := runner.fetchCount(); got != 1 {
		t.Errorf("fetches = %d, want only that of the scheduled sync", got)
	}
}

// watchedContext counts the functions that wait for its end.
type watchedContext struct {
	context.Context
	waiting atomic.Int32
}

// Value hides the context underneath, so that context.AfterFunc registers here.
func (c *watchedContext) Value(any) any { return nil }

func (c *watchedContext) AfterFunc(f func()) (stop func() bool) {
	c.waiting.Add(1)
	stopUnderneath := context.AfterFunc(c.Context, f)
	return func() bool {
		c.waiting.Add(-1)
		return stopUnderneath()
	}
}

// The context a change runs under lasts as long as the server, so a read that is
// done must not stay registered with it.
func TestAfterChangeLetsGoOfTheContext(t *testing.T) {
	parent, end := context.WithCancel(t.Context())
	defer end()
	watched := &watchedContext{Context: parent}

	for range 3 {
		reading, cancel := afterChange(watched)
		if got := watched.waiting.Load(); got != 1 {
			t.Fatalf("registered = %d during a read, want 1", got)
		}
		cancel()
		if !errors.Is(reading.Err(), context.Canceled) {
			t.Errorf("Err() = %v after cancel, want context.Canceled", reading.Err())
		}
		if got := watched.waiting.Load(); got != 0 {
			t.Fatalf("registered = %d after cancel, want none", got)
		}
	}
}

// TestRequestsLeaveTheRepositoryFree checks that each request lets go of the
// repository, whether or not what it did worked.
func TestRequestsLeaveTheRepositoryFree(t *testing.T) {
	repo := t.TempDir()
	id := git.PathToID(repo)
	git.SetRunner(&mockRunner{run: func(string, ...string) (string, error) { return "", errors.New("boom") }})
	t.Cleanup(func() { git.SetRunner(nil) })
	fail := errors.New("boom")
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repo}}}, &mockGit{
		getRepoInfo:  func(p string) (*git.RepoInfo, error) { return &git.RepoInfo{Path: p}, nil },
		pull:         func(string) error { return fail },
		amendAndPush: func(string, string, bool) error { return fail },
		syncRepo:     func(string) (*git.SyncResult, error) { return nil, fail },
	}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(srv.Close)

	tests := []struct {
		action     string
		wantStatus int
	}{
		{action: "sync", wantStatus: http.StatusInternalServerError},
		{action: "pull", wantStatus: http.StatusInternalServerError},
		{action: "amend", wantStatus: http.StatusInternalServerError},
		{action: "refresh-branches", wantStatus: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, http.MethodPost, "/api/repos/"+id+"/"+tt.action, ""), tt.wantStatus)
			release, err := srv.locks.Acquire(t.Context(), repo)
			if err != nil {
				t.Fatalf("Acquire() after the request: %v", err)
			}
			release()
		})
	}
}

// siblingRunner says that every path is a worktree of one repository.
func siblingRunner(t *testing.T) {
	t.Helper()
	commonDir := t.TempDir()
	git.SetRunner(&mockRunner{run: func(string, ...string) (string, error) { return commonDir, nil }})
	t.Cleanup(func() { git.SetRunner(nil) })
}

// TestQueuedRequestsEndWithTheRequest has each changing request wait for another
// worktree of its repository, and its client leave.
func TestQueuedRequestsEndWithTheRequest(t *testing.T) {
	siblingRunner(t)
	sibling, repo := t.TempDir(), t.TempDir()
	id := git.PathToID(repo)
	var ran []string
	change := func(what string) error { ran = append(ran, what); return nil }
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repo}}}, &mockGit{
		getRepoInfo:  func(p string) (*git.RepoInfo, error) { return &git.RepoInfo{Path: p}, nil },
		pull:         func(string) error { return change("pull") },
		amendAndPush: func(string, string, bool) error { return change("amend") },
		syncRepo:     func(string) (*git.SyncResult, error) { return nil, change("sync") },
	}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(srv.Close)
	release, err := srv.locks.Acquire(t.Context(), sibling)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	gone, leave := context.WithCancel(t.Context())
	leave()

	for _, action := range []string{"sync", "pull", "amend", "refresh-branches"} {
		t.Run(action, func(t *testing.T) {
			rr := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rr, newLocalRequest(http.MethodPost, "/api/repos/"+id+"/"+action, nil).WithContext(gone))
			requireStatus(t, rr, http.StatusInternalServerError)
			if !strings.Contains(rr.Body.String(), context.Canceled.Error()) {
				t.Errorf("body = %s, want the end of the request", rr.Body.String())
			}
		})
	}
	if len(ran) != 0 {
		t.Errorf("ran %v after the client left", ran)
	}
}

func TestWhileHeldDoesNotEndTheChangeWithTheRequest(t *testing.T) {
	siblingRunner(t)
	srv := testServerWithRepos(t, &config.Config{})
	gone, leave := context.WithCancel(t.Context())
	leave()
	ran := false

	err := srv.whileHeld(newLocalRequest(http.MethodPost, "/", nil).WithContext(gone), t.TempDir(), func(ctx context.Context) error {
		ran = true
		return ctx.Err()
	})

	if err != nil || !ran {
		t.Errorf("whileHeld() = %v, ran %v; want the change run to its end", err, ran)
	}
}
