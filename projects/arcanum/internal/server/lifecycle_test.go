package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/repolock"
	"udit.ca/arcanum/internal/scheduler"
	"udit.ca/arcanum/internal/security"
	"udit.ca/arcanum/internal/testenv/gitfixture"
)

const (
	// drainBudget is far above what a drain takes that has nothing to wait for.
	drainBudget = 20 * time.Second
	// aMoment is long enough to see that something does not happen.
	aMoment = 100 * time.Millisecond
)

// syncLog is a log that background work can write to while a test reads it.
type syncLog struct {
	mu  sync.Mutex
	log strings.Builder
}

func (l *syncLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.log.Write(p)
}

func (l *syncLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.log.String()
}

// slowSync is a git whose syncs last until finish is closed or they are stopped.
// One that was stopped takes until cleanup is closed to end.
type slowSync struct {
	*mockGit
	started chan string
	finish  chan struct{}
	cleanup chan struct{}
	// ignoresStop is for a change that is past the point of being interrupted.
	ignoresStop bool
}

func newSlowSync() *slowSync {
	return &slowSync{
		mockGit: &mockGit{getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{ID: git.PathToID(p), Name: filepath.Base(p), Path: p}, nil
		}},
		started: make(chan string, 10), finish: make(chan struct{}), cleanup: make(chan struct{}),
	}
}

// GetRepoInfo fails once ctx has ended, as it does with git.
func (g *slowSync) GetRepoInfo(ctx context.Context, repoPath string) (*git.RepoInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return g.mockGit.GetRepoInfo(ctx, repoPath)
}

func (g *slowSync) Pull(ctx context.Context, repoPath string) error {
	_, err := g.SyncRepo(ctx, repoPath)
	return err
}

func (g *slowSync) AmendAndPush(ctx context.Context, repoPath, _ string, _ bool) error {
	return g.Pull(ctx, repoPath)
}

func (g *slowSync) SyncRepo(ctx context.Context, repoPath string, _ ...git.SyncOption) (*git.SyncResult, error) {
	g.started <- repoPath
	if g.ignoresStop {
		ctx = context.WithoutCancel(ctx)
	}
	select {
	case <-g.finish:
		return &git.SyncResult{Status: git.SyncStatusSkipped, Detail: "finished"}, nil
	case <-ctx.Done():
		<-g.cleanup
		return nil, context.Cause(ctx)
	}
}

func newDrainServer(t *testing.T, g GitService, repos ...string) (*Server, *syncLog) {
	t.Helper()
	cfg := &config.Config{MaxSessionSizeMB: 1}
	for _, repo := range repos {
		cfg.Repos = append(cfg.Repos, config.RepoEntry{Path: repo})
	}
	srv := NewWithDeps(cfg, g, &mockScanner{}, func(*config.Config) error { return nil },
		WithSecurityDir(t.TempDir()), WithSessionDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	log := &syncLog{}
	srv.logWriter = log
	t.Cleanup(srv.Close)
	return srv, log
}

// inBackground runs call and returns a channel for its result.
func inBackground[T any](call func() T) <-chan T {
	result := make(chan T, 1)
	go func() { result <- call() }()
	return result
}

func awaitFrom[T any](t *testing.T, what string, from <-chan T) T {
	t.Helper()
	select {
	case got := <-from:
		return got
	case <-time.After(drainBudget):
		t.Fatalf("no %s within %s", what, drainBudget)
		panic("unreachable")
	}
}

func requireNone[T any](t *testing.T, what string, from <-chan T) {
	t.Helper()
	select {
	case <-from:
		t.Fatal(what)
	case <-time.After(aMoment):
	}
}

// repoWithWorktree makes a repository with a linked worktree. Only one of them can
// be held at a time.
func repoWithWorktree(t *testing.T) (repo, worktree string) {
	t.Helper()
	repo = gitfixture.Repo(t, 1)
	worktrees, err := git.WorktreePaths(t.Context(), repo)
	if err != nil || len(worktrees) != 2 {
		t.Fatalf("worktrees = %v, %v", worktrees, err)
	}
	return repo, worktrees[1]
}

// TestDrainLetsASyncFinish drains during a sync of every repository: the one
// under way is finished, and nothing else is started. The other is a worktree of
// the same repository, so it waits for its turn.
func TestDrainLetsASyncFinish(t *testing.T) {
	g := newSlowSync()
	first, second := repoWithWorktree(t)
	srv, _ := newDrainServer(t, g, first, second)
	all := inBackground(func() *httptest.ResponseRecorder {
		return serveRecorder(srv, http.MethodPost, "/api/sync", "")
	})
	awaitFrom(t, "sync", g.started)

	drained := inBackground(func() bool { return srv.Drain(t.Context(), time.Hour, drainBudget) })
	requireNone(t, "drained during a sync", drained)
	for target, want := range map[string]int{
		"/api/repos/" + git.PathToID(second) + "/sync": http.StatusServiceUnavailable,
		"/api/post-sync": http.StatusServiceUnavailable,
	} {
		requireStatus(t, serveRecorder(srv, http.MethodPost, target, "{}"), want)
	}
	requireStatus(t, serveRecorder(srv, http.MethodGet, "/api/refresh-status", ""), http.StatusOK)

	close(g.finish)
	if !awaitFrom(t, "end of the drain", drained) {
		t.Error("Drain() = false, want everything ended")
	}
	body := awaitFrom(t, "answer", all).Body.String()
	if !strings.Contains(body, `"detail":"finished"`) || !strings.Contains(body, repolock.ErrClosed.Error()) {
		t.Errorf("body = %s, want one finished and the other not started", body)
	}
	if strings.Contains(body, `"error"`) {
		t.Errorf("body = %s, want no error for a repository that was not started", body)
	}
	if len(g.started) != 0 {
		t.Error("a sync was started while draining")
	}
}

// TestDrainAnswersAChangeThatWasMade drains during a change to one repository.
// The change is made, so its answer must not be that the server is stopping,
// even when it was made only after everything had been stopped.
func TestDrainAnswersAChangeThatWasMade(t *testing.T) {
	over, cancel := context.WithCancel(t.Context())
	cancel()
	for _, action := range []string{"sync", "pull", "amend"} {
		for name, hurry := range map[string]context.Context{"in time": t.Context(), "after the stop": over} {
			t.Run(action+" "+name, func(t *testing.T) {
				g := newSlowSync()
				g.ignoresStop = true
				repo := t.TempDir()
				srv, _ := newDrainServer(t, g, repo)
				answer := inBackground(func() *httptest.ResponseRecorder {
					return serveRecorder(srv, http.MethodPost, "/api/repos/"+git.PathToID(repo)+"/"+action, "{}")
				})
				awaitFrom(t, "change", g.started)
				drained := inBackground(func() bool { return srv.Drain(hurry, time.Hour, drainBudget) })
				if hurry.Err() != nil {
					awaitFrom(t, "stop", srv.workContext().Done())
				}
				requireNone(t, "drained during a change", drained)
				close(g.finish)
				if !awaitFrom(t, "end of the drain", drained) {
					t.Error("Drain() = false")
				}
				rr := awaitFrom(t, "answer", answer)
				requireStatus(t, rr, http.StatusOK)
				if !strings.Contains(rr.Body.String(), git.PathToID(repo)) {
					t.Errorf("body = %s, want the repository", rr.Body)
				}
			})
		}
	}
}

func TestAfterChangeEndsAfterTheGrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stopped, stop := context.WithCancel(t.Context())
		reading, cancel := afterChange(stopped)
		defer cancel()
		time.Sleep(time.Hour)
		stop()
		time.Sleep(readGrace - time.Second)
		if reading.Err() != nil {
			t.Fatal("the read ended before its grace was over")
		}
		time.Sleep(2 * time.Second)
		if reading.Err() == nil {
			t.Error("the read goes on after its grace")
		}
	})
}

// TestSyncOfOneRepositoryOnceClosed covers a request that waited for its turn
// when the locks were closed.
func TestSyncOfOneRepositoryOnceClosed(t *testing.T) {
	repo := t.TempDir()
	srv, _ := newDrainServer(t, newSlowSync(), repo)
	srv.locks.Close()
	requireStatus(t, serveRecorder(srv, http.MethodPost, "/api/repos/"+git.PathToID(repo)+"/sync", ""), http.StatusServiceUnavailable)
}

// TestDrainStopsASync covers a sync that does not finish in time, or that the
// user does not want to wait for. Drain returns once it has cleaned up, or when
// that takes too long.
func TestDrainStopsASync(t *testing.T) {
	over, cancel := context.WithCancel(t.Context())
	cancel()
	tests := []struct {
		name     string
		hurry    context.Context
		patience time.Duration
		grace    time.Duration
		stuck    bool
	}{
		{name: "patience is over", hurry: t.Context(), patience: time.Millisecond, grace: drainBudget},
		{name: "the user is in a hurry", hurry: over, patience: time.Hour, grace: drainBudget},
		{name: "it does not end", hurry: over, patience: time.Hour, grace: aMoment, stuck: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newSlowSync()
			repo := t.TempDir()
			srv, log := newDrainServer(t, g, repo)
			answer := inBackground(func() *httptest.ResponseRecorder {
				return serveRecorder(srv, http.MethodPost, "/api/repos/"+git.PathToID(repo)+"/sync", "")
			})
			awaitFrom(t, "sync", g.started)

			drained := inBackground(func() bool { return srv.Drain(tt.hurry, tt.patience, tt.grace) })
			if !tt.stuck {
				requireNone(t, "drained before the sync had cleaned up", drained)
				close(g.cleanup)
			}
			if got := awaitFrom(t, "end of the drain", drained); got == tt.stuck {
				t.Errorf("Drain() = %v, want %v", got, !tt.stuck)
			}
			if tt.stuck {
				close(g.cleanup)
			}
			if got := strings.Contains(log.String(), "WARNING"); got != tt.stuck {
				t.Errorf("log = %q, want a warning: %v", log, tt.stuck)
			}
			if rr := awaitFrom(t, "answer", answer); !strings.Contains(rr.Body.String(), errStopping.Error()) {
				t.Errorf("body = %s, want the reason", rr.Body.String())
			}
		})
	}
}

func TestDrainWithNothingToWaitFor(t *testing.T) {
	srv, log := newDrainServer(t, newSlowSync())
	sched := scheduler.New(nil, nil)
	srv.SetScheduler(sched)
	sched.Start(t.Context(), time.Hour, srv.RepoPaths)
	for range 2 {
		if !srv.Drain(t.Context(), time.Hour, drainBudget) {
			t.Error("Drain() = false")
		}
	}
	if sched.IsRunning() {
		t.Error("the scheduler still runs")
	}
	if log.String() != "" {
		t.Errorf("log = %q, want nothing about a wait that there was not", log)
	}
}

// TestDrainStopsScans checks that a scan does not keep a drain waiting, and is
// over when that ends.
func TestDrainStopsScans(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	installHangingBash(t, started)
	srv, _ := newDrainServer(t, newSlowSync())
	srv.securityScanner.ScanAsync("repo", t.TempDir(), "main", security.ScanOptions{})
	awaitPath(t, started)

	if !awaitFrom(t, "end of the drain", inBackground(func() bool { return srv.Drain(t.Context(), time.Hour, drainBudget) })) {
		t.Error("Drain() = false, want the scan ended")
	}
	if got := srv.securityScanner.Status("repo"); got != security.StatusFailed {
		t.Errorf("Status() = %s, want failed", got)
	}
}

// installHangingBash puts a bash first on PATH that creates started and hangs.
func installHangingBash(t *testing.T, started string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\n: > '" + started + "'\nexec sleep 60\n"
	if err := os.WriteFile(filepath.Join(bin, "bash"), []byte(script), 0o755); err != nil { //nolint:gosec // it has to be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func awaitPath(t *testing.T, path string) {
	t.Helper()
	for end := time.Now().Add(drainBudget); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return
		}
	}
	t.Fatalf("%s did not appear", path)
}

// TestDrainStopsACommand drains while a client watches the output of a command.
// The client is told why it ended, and so is the history.
func TestDrainStopsACommand(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	installHangingBash(t, started)
	repo := t.TempDir()
	srv, _ := newDrainServer(t, newSlowSync(), repo)
	ts := httptest.NewUnstartedServer(srv.Handler())
	ts.Config.BaseContext = srv.BaseContext
	ts.Start()
	defer ts.Close()

	output := inBackground(func() string {
		resp, err := http.Post(ts.URL+"/api/command/run", mimeApplicationJSON, strings.NewReader(`{"command":"git status","repo":"`+repo+`"}`))
		if err != nil {
			return err.Error()
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		return string(body)
	})
	awaitPath(t, started)
	srv.Drain(t.Context(), time.Hour, drainBudget)

	want := "Stopped: " + errStopping.Error()
	if got := awaitFrom(t, "end of the output", output); !strings.Contains(got, want) || !strings.Contains(got, "event: done") {
		t.Errorf("output = %s, want %q and its end", got, want)
	}
	srv.Close()
	saved, err := srv.sessions.Load(git.PathToID(repo))
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Entries) != 1 || saved.Entries[0].ExitCode != exitCodeStopped {
		t.Errorf("history = %+v, want the command that was stopped", saved.Entries)
	}
}

func TestWhileHeldOnceTheLocksAreClosed(t *testing.T) {
	srv, _ := newDrainServer(t, newSlowSync())
	srv.locks.Close()
	err := srv.whileHeld(newLocalRequest(http.MethodPost, "/", nil), t.TempDir(), func(context.Context) error {
		t.Error("ran")
		return nil
	})
	rr := httptest.NewRecorder()
	writeChangeError(rr, err)
	requireStatus(t, rr, http.StatusServiceUnavailable)
}

// TestNothingStartsAfterClose covers what a request can still ask for in the
// background once the server is closed.
func TestNothingStartsAfterClose(t *testing.T) {
	srv, log := newDrainServer(t, newSlowSync())
	srv.Close()
	if srv.startBG(func(context.Context) { t.Error("ran") }) {
		t.Error("startBG() = true")
	}
	srv.followSyncs([]string{t.TempDir()}, nil)
	srv.triggerPRRefresh()
	if srv.prRefreshing {
		t.Error("a refresh that did not start blocks the next")
	}
	<-srv.StartZellijReaper(t.Context(), time.Hour, 0)
	if strings.Contains(log.String(), "Ecosystem detection") {
		t.Errorf("log = %q", log)
	}
}

// TestDetectionOfAStoppedServer checks that it saves nothing from only some of
// the repositories.
func TestDetectionOfAStoppedServer(t *testing.T) {
	srv, log := newDrainServer(t, newSlowSync())
	srv.stop()
	srv.followSyncs([]string{t.TempDir()}, nil)
	srv.Close()
	if strings.Contains(log.String(), "complete") {
		t.Errorf("log = %q, want the detection to stop", log)
	}
}

func TestCloseWithin(t *testing.T) {
	srv, _ := newDrainServer(t, newSlowSync())
	release := make(chan struct{})
	srv.startBG(func(context.Context) { <-release })
	soon, cancel := context.WithTimeout(t.Context(), aMoment)
	defer cancel()
	if srv.CloseWithin(soon) {
		t.Error("CloseWithin() = true while work runs")
	}
	close(release)
	if !srv.CloseWithin(t.Context()) {
		t.Error("CloseWithin() = false")
	}
}
