package server

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/security"
)

const (
	dailyTestWait   = 5 * time.Second
	dailyTestPeriod = time.Millisecond
	day             = 24 * time.Hour
)

// queuedScan is one call of fakeBackgroundScanner.ScanBackground. Closing ended
// ends the scan.
type queuedScan struct {
	repoID, repoPath string
	opts             security.ScanOptions
	ended            chan struct{}
}

// fakeBackgroundScanner hands each background scan to the test, which ends it.
type fakeBackgroundScanner struct {
	statuses map[string]security.ScanStatus // set before the job starts
	queued   chan queuedScan
}

func newFakeBackgroundScanner() *fakeBackgroundScanner {
	return &fakeBackgroundScanner{
		statuses: map[string]security.ScanStatus{},
		queued:   make(chan queuedScan, 16),
	}
}

func (f *fakeBackgroundScanner) Status(repoID string) security.ScanStatus {
	if status, ok := f.statuses[repoID]; ok {
		return status
	}
	return security.StatusIdle
}

func (f *fakeBackgroundScanner) ScanBackground(repoID, repoPath, _ string, opts security.ScanOptions) <-chan struct{} {
	ended := make(chan struct{})
	f.queued <- queuedScan{repoID: repoID, repoPath: repoPath, opts: opts, ended: ended}
	return ended
}

// next returns the next queued scan.
func (f *fakeBackgroundScanner) next(t *testing.T) queuedScan {
	t.Helper()
	select {
	case scan := <-f.queued:
		return scan
	case <-time.After(dailyTestWait):
		t.Fatal("no scan was queued")
		return queuedScan{}
	}
}

// dailyScanServer is a server with daily_scan on that tracks a new directory for
// each of names, and returns their paths in that order.
func dailyScanServer(t *testing.T, names ...string) (*Server, []string) {
	t.Helper()
	cfg := &config.Config{DailyScan: true}
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = filepath.Join(t.TempDir(), name)
		if err := os.Mkdir(paths[i], 0o755); err != nil {
			t.Fatal(err)
		}
		cfg.Repos = append(cfg.Repos, config.RepoEntry{Path: paths[i]})
	}
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{},
		func(*config.Config) error { return nil },
		WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()),
		WithSyncStateDir(t.TempDir()))
	srv.logWriter = io.Discard
	t.Cleanup(srv.Close)
	return srv, paths
}

func storeScan(t *testing.T, srv *Server, repoPath string, age time.Duration, status security.ScanStatus) {
	t.Helper()
	err := srv.securityStore.Save(&security.ScanResult{
		RepoID:    git.PathToID(repoPath),
		RepoPath:  repoPath,
		ScannedAt: time.Now().Add(-age),
		Status:    status,
	})
	if err != nil {
		t.Fatal(err)
	}
}

// runPass runs one look for due repositories, ending each scan at once, and
// returns the paths that were queued.
func runPass(t *testing.T, ctx context.Context, srv *Server, scanner *fakeBackgroundScanner) []string {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.scanDueRepos(ctx, scanner)
	}()
	var queued []string
	for {
		select {
		case scan := <-scanner.queued:
			queued = append(queued, scan.repoPath)
			close(scan.ended)
		case <-done:
			return queued
		case <-time.After(dailyTestWait):
			t.Fatal("the pass did not end")
		}
	}
}

func TestDueReposAreOldestFirst(t *testing.T) {
	srv, paths := dailyScanServer(t, "day-old", "fresh", "never", "old", "fresh-failure", "old-failure")
	dayOld, fresh, never, old, freshFailure, oldFailure := paths[0], paths[1], paths[2], paths[3], paths[4], paths[5]
	storeScan(t, srv, dayOld, day+time.Hour, security.StatusComplete)
	storeScan(t, srv, fresh, day-time.Hour, security.StatusComplete)
	storeScan(t, srv, old, 3*day, security.StatusComplete)
	storeScan(t, srv, freshFailure, time.Hour, security.StatusFailed)
	storeScan(t, srv, oldFailure, 2*day, security.StatusFailed)

	want := []string{never, old, oldFailure, dayOld}
	if got := srv.dueRepos(); !slices.Equal(got, want) {
		t.Errorf("dueRepos() = %v, want %v", got, want)
	}
}

func TestScanDueTreatsAnUnreadableResultAsDue(t *testing.T) {
	dir := t.TempDir()
	srv, paths := dailyScanServer(t, "corrupt")
	srv.securityStore = security.NewStoreWithDir(dir)
	repoID := git.PathToID(paths[0])
	if err := os.WriteFile(filepath.Join(dir, repoID+".json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	scannedAt, due := srv.scanDue(repoID)

	if !due || !scannedAt.IsZero() {
		t.Errorf("scanDue() = %v, %v, want the zero time and true", scannedAt, due)
	}
}

func TestScanDueReposQueuesOneScanAtATime(t *testing.T) {
	srv, paths := dailyScanServer(t, "first", "second")
	storeScan(t, srv, paths[0], 3*day, security.StatusComplete)
	storeScan(t, srv, paths[1], 2*day, security.StatusComplete)
	scanner := newFakeBackgroundScanner()
	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.scanDueRepos(context.Background(), scanner)
	}()

	first := scanner.next(t)
	if first.repoPath != paths[0] || first.repoID != git.PathToID(paths[0]) {
		t.Errorf("first scan of %s (%s), want %s", first.repoPath, first.repoID, paths[0])
	}
	if first.opts.Rebuild || first.opts.Repeat {
		t.Errorf("opts = %+v, want no rebuild and no repeat", first.opts)
	}
	select {
	case second := <-scanner.queued:
		t.Fatalf("%s was queued before the first scan ended", second.repoPath)
	case <-time.After(50 * time.Millisecond):
	}
	close(first.ended)
	second := scanner.next(t)
	if second.repoPath != paths[1] {
		t.Errorf("second scan of %s, want %s", second.repoPath, paths[1])
	}
	close(second.ended)
	<-done
}

func TestScanDueReposSkipsBusyRepositories(t *testing.T) {
	tests := []struct {
		status security.ScanStatus
		queued bool
	}{
		{security.StatusBuilding, false},
		{security.StatusScanning, false},
		{security.StatusIdle, true},
		{security.StatusComplete, true},
		{security.StatusFailed, true},
	}
	for _, tc := range tests {
		t.Run(string(tc.status), func(t *testing.T) {
			srv, paths := dailyScanServer(t, "repo")
			scanner := newFakeBackgroundScanner()
			scanner.statuses[git.PathToID(paths[0])] = tc.status

			queued := runPass(t, context.Background(), srv, scanner)

			if got := len(queued) == 1; got != tc.queued {
				t.Errorf("queued %v, want queued = %v", queued, tc.queued)
			}
		})
	}
}

// What has changed while an earlier scan ran decides whether a repository that
// was listed is still scanned.
func TestScanDueReposChecksAgainAfterEachScan(t *testing.T) {
	tests := map[string]func(t *testing.T, srv *Server, second string){
		"scanned meanwhile": func(t *testing.T, srv *Server, second string) {
			storeScan(t, srv, second, 0, security.StatusComplete)
		},
		"directory gone": func(t *testing.T, _ *Server, second string) {
			if err := os.Remove(second); err != nil {
				t.Fatal(err)
			}
		},
		"no longer tracked": func(_ *testing.T, srv *Server, _ string) {
			srv.readConfig(func() { srv.cfg.Repos = srv.cfg.Repos[:1] })
		},
		"daily scan turned off": func(_ *testing.T, srv *Server, _ string) {
			srv.readConfig(func() { srv.cfg.DailyScan = false })
		},
		"server draining": func(_ *testing.T, srv *Server, _ string) {
			srv.draining.Store(true)
		},
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			srv, paths := dailyScanServer(t, "first", "second")
			scanner := newFakeBackgroundScanner()
			done := make(chan struct{})
			go func() {
				defer close(done)
				srv.scanDueRepos(context.Background(), scanner)
			}()
			first := scanner.next(t)

			change(t, srv, paths[1])
			close(first.ended)

			select {
			case <-done:
			case <-time.After(dailyTestWait):
				t.Fatal("the pass did not end")
			}
			if len(scanner.queued) != 0 {
				t.Errorf("queued %s, want nothing", (<-scanner.queued).repoPath)
			}
		})
	}
}

func TestScanDueReposDoesNothing(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := map[string]struct {
		ctx   context.Context
		setUp func(srv *Server)
	}{
		"while daily_scan is off": {context.Background(), func(srv *Server) { srv.cfg.DailyScan = false }},
		"while draining":          {context.Background(), func(srv *Server) { srv.draining.Store(true) }},
		"once stopped":            {cancelled, func(*Server) {}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			srv, _ := dailyScanServer(t, "repo")
			tc.setUp(srv)

			if queued := runPass(t, tc.ctx, srv, newFakeBackgroundScanner()); len(queued) != 0 {
				t.Errorf("queued %v, want nothing", queued)
			}
		})
	}
}

func TestScanIfStillDueQueuesNothingOnceStopped(t *testing.T) {
	srv, paths := dailyScanServer(t, "repo")
	scanner := newFakeBackgroundScanner()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	srv.scanIfStillDue(ctx, scanner, paths[0])

	if len(scanner.queued) != 0 {
		t.Error("a scan was queued after the stop")
	}
}

func TestRunDailyScanLooksAgainAndEndsWithTheServer(t *testing.T) {
	srv, paths := dailyScanServer(t, "repo")
	scanner := newFakeBackgroundScanner()
	ended := make(chan struct{})
	srv.startBG(func(ctx context.Context) {
		defer close(ended)
		srv.runDailyScan(ctx, scanner, dailyTestPeriod, dailyTestPeriod)
	})

	// Nothing stores a result, so the next look finds the repository due again.
	close(scanner.next(t).ended)
	held := scanner.next(t)
	if held.repoPath != paths[0] {
		t.Errorf("queued %s, want %s", held.repoPath, paths[0])
	}

	// The scan it waits for never ends.
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		srv.Close()
	}()
	for _, c := range []chan struct{}{closed, ended} {
		select {
		case <-c:
		case <-time.After(dailyTestWait):
			t.Fatal("the daily scan did not end with the server")
		}
	}
}

// awaitStart waits for the file that a command leaves once it runs.
func awaitStart(t *testing.T, path string) {
	t.Helper()
	for end := time.Now().Add(dailyTestWait); time.Now().Before(end); time.Sleep(dailyTestPeriod) {
		if _, err := os.Stat(path); err == nil {
			return
		}
	}
	t.Fatal("the scan did not start")
}

// The service stopping in the middle of a daily scan, run by the server's own
// scanner, loses nothing: the repository is scanned again after the restart.
func TestStopDuringADailyScanLeavesTheRepositoryDue(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for bash is a POSIX sh script")
	}
	srv, paths := dailyScanServer(t, "repo")
	storeScan(t, srv, paths[0], 2*day, security.StatusComplete)
	bin := t.TempDir()
	started := filepath.Join(bin, "started")
	script := "#!/bin/sh\n: > '" + started + "'\nexec sleep 60\n"
	if err := os.WriteFile(filepath.Join(bin, "bash"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	srv.startBG(func(ctx context.Context) {
		srv.runDailyScan(ctx, srv.securityScanner, dailyTestPeriod, day)
	})
	awaitStart(t, started)

	ctx, cancel := context.WithTimeout(context.Background(), dailyTestWait)
	defer cancel()
	if !srv.CloseWithin(ctx) {
		t.Fatal("Close did not end")
	}

	result, err := srv.securityStore.Get(git.PathToID(paths[0]))
	if err != nil || result == nil || result.Status != security.StatusComplete {
		t.Fatalf("result = %+v, %v, want the last one", result, err)
	}
	if _, due := srv.scanDue(git.PathToID(paths[0])); !due {
		t.Error("the repository is no longer due")
	}
}

func TestStartDailyScanEndsWithTheServer(t *testing.T) {
	srv, _ := dailyScanServer(t)
	srv.StartDailyScan()

	ctx, cancel := context.WithTimeout(context.Background(), dailyTestWait)
	defer cancel()
	if !srv.CloseWithin(ctx) {
		t.Fatal("Close did not end")
	}
}

func TestUpdateConfigSetsDailyScanOnlyWhenNamed(t *testing.T) {
	tests := []struct {
		body string
		want bool
	}{
		{`{"daily_scan":false}`, false},
		{`{"daily_scan":true}`, true},
		{`{"theme":"arcanum"}`, true},
	}
	for _, tc := range tests {
		t.Run(tc.body, func(t *testing.T) {
			srv, _ := dailyScanServer(t)

			rr := serveRecorder(srv, http.MethodPut, "/api/config", tc.body)

			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", rr.Code, rr.Body.String())
			}
			if got := srv.cfg.DailyScan; got != tc.want {
				t.Errorf("daily_scan = %v, want %v", got, tc.want)
			}
		})
	}
}
