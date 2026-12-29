package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/refresh"
	"udit.ca/arcanum/internal/scheduler"
	"udit.ca/arcanum/internal/security"
)

const (
	logScanQueued = "Security scan: queuing"
	logDetected   = "Ecosystem detection: complete"
	logBuild      = "gol build"
	logScan       = "gol validate security"
)

// syncEndpoints are the requests that sync the repository at repoPath.
func syncEndpoints(repoPath string) []string {
	return []string{"/api/sync", "/api/refresh", "/api/repos/" + git.PathToID(repoPath) + "/sync"}
}

// newFollowServer tracks repo, whose syncs end with result.
func newFollowServer(t *testing.T, repo string, result *git.SyncResult) (*Server, *syncLog) {
	t.Helper()
	return newDrainServer(t, &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) { return &git.RepoInfo{ID: git.PathToID(p), Path: p}, nil },
		syncRepo:    func(string) (*git.SyncResult, error) { return result, nil },
	}, repo)
}

// TestSyncScansOnlyWhatItChanged covers every endpoint that syncs. The repository
// was never scanned, and that is no reason to scan it either.
func TestSyncScansOnlyWhatItChanged(t *testing.T) {
	tests := []struct {
		name       string
		result     git.SyncResult
		wantScan   bool
		wantDetect bool
	}{
		{name: "synced", result: git.SyncResult{Status: git.SyncStatusSynced, Changed: true}, wantScan: true, wantDetect: true},
		{name: "cleaned", result: git.SyncResult{Status: git.SyncStatusCleaned, Changed: true}, wantScan: true, wantDetect: true},
		{name: "unchanged", result: git.SyncResult{Status: git.SyncStatusUnchanged}, wantDetect: true},
		{name: "skipped", result: git.SyncResult{Status: git.SyncStatusSkipped}},
		{name: "failed", result: git.SyncResult{Status: git.SyncStatusFailed}},
		{name: "failed after it moved the branch", result: git.SyncResult{Status: git.SyncStatusFailed, Changed: true}, wantScan: true, wantDetect: true},
		{name: "left changes in a stash", result: git.SyncResult{Status: git.SyncStatusUnrestored, Changed: true}, wantScan: true, wantDetect: true},
		{name: "not synced for an old stash", result: git.SyncResult{Status: git.SyncStatusUnrestored}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			installFakeBash(t, filepath.Join(t.TempDir(), "bash.log"))
			repo := t.TempDir()
			for _, endpoint := range syncEndpoints(repo) {
				srv, log := newFollowServer(t, repo, &tt.result)

				requireStatus(t, serveRecorder(srv, http.MethodPost, endpoint, ""), http.StatusOK)
				<-srv.work.Close()

				if got := strings.Contains(log.String(), logScanQueued); got != tt.wantScan {
					t.Errorf("%s: scan queued = %v, want %v; log: %s", endpoint, got, tt.wantScan, log)
				}
				// A bulk sync detects the ecosystems of every repository.
				one := strings.HasPrefix(endpoint, "/api/repos/")
				if got := strings.Contains(log.String(), logDetected); one && got != tt.wantDetect {
					t.Errorf("%s: detected = %v, want %v", endpoint, got, tt.wantDetect)
				}
			}
		})
	}
}

// TestScheduledSyncScansWhatItChanged runs what the server attaches to the
// scheduler.
func TestScheduledSyncScansWhatItChanged(t *testing.T) {
	bash := filepath.Join(t.TempDir(), "bash.log")
	installFakeBash(t, bash)
	changed, current := t.TempDir(), t.TempDir()
	for _, repo := range []string{changed, current} {
		markGolem(t, repo)
		writeSBOMs(t, repo)
	}
	if err := os.WriteFile(filepath.Join(changed, "go.mod"), []byte("module x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, log := newDrainServer(t, &mockGit{}, changed, current)
	bus := srv.startNotifications()
	srv.securityScanner.SetEventBus(bus)

	runAndWaitForScans(t, bus, 1, func() {
		srv.afterScheduledSync(t.Context(), scheduler.Synced{OK: []string{changed, current}, Changed: []string{changed}})
	})
	<-srv.work.Close()

	commands, err := os.ReadFile(bash)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(commands), logBuild) != 1 || strings.Count(string(commands), logScan) != 1 {
		t.Errorf("commands = %q, want one build and one scan", commands)
	}
	if got := log.String(); !strings.Contains(got, "queuing "+filepath.Base(changed)) || strings.Contains(got, "queuing "+filepath.Base(current)) {
		t.Errorf("log = %q, want only the changed repository scanned", got)
	}
	var tags []string
	srv.readConfig(func() { tags = srv.cfg.Repos[0].Ecosystems })
	if len(tags) != 1 || tags[0] != "go" {
		t.Errorf("ecosystems = %v, want go", tags)
	}
}

func TestScheduledSyncWithoutChangesDetectsNothing(t *testing.T) {
	repo := t.TempDir()
	srv, log := newDrainServer(t, &mockGit{}, repo)
	srv.afterScheduledSync(t.Context(), scheduler.Synced{OK: []string{repo}})
	<-srv.work.Close()
	if got := log.String(); strings.Contains(got, "Ecosystem detection") || strings.Contains(got, logScanQueued) {
		t.Errorf("log = %q, want nothing done", got)
	}
}

// TestDiscoveryScansWhatWasNotScanned covers what `arc scan` on the dashboard
// starts: a scan for repositories that have no result, with the SBOMs they have.
func TestDiscoveryScansWhatWasNotScanned(t *testing.T) {
	bash := filepath.Join(t.TempDir(), "bash.log")
	installFakeBash(t, bash)
	fresh, failed, done := t.TempDir(), t.TempDir(), t.TempDir()
	srv, log := newDrainServer(t, &mockGit{}, fresh, failed, done)
	for repo, status := range map[string]security.ScanStatus{failed: security.StatusFailed, done: security.StatusComplete} {
		if err := srv.securityStore.Save(&security.ScanResult{RepoID: git.PathToID(repo), RepoPath: repo, Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	for _, repo := range []string{fresh, failed, done} {
		markGolem(t, repo)
		writeSBOMs(t, repo)
	}
	bus := srv.startNotifications()
	srv.securityScanner.SetEventBus(bus)

	runAndWaitForScans(t, bus, 2, func() { srv.scanUnscanned(t.Context(), []string{fresh, failed, done}) })

	for repo, reason := range map[string]string{fresh: "first scan", failed: "retry after failure"} {
		if want := filepath.Base(repo) + " (branch: unknown, reason: " + reason; !strings.Contains(log.String(), want) {
			t.Errorf("log = %q, want %q", log, want)
		}
	}
	if strings.Contains(log.String(), filepath.Base(done)+" (") {
		t.Errorf("log = %q, want no scan of the scanned repository", log)
	}
	if commands, err := os.ReadFile(bash); err != nil || strings.Contains(string(commands), logBuild) {
		t.Errorf("commands = %q, %v, want no build", commands, err)
	}
}

// TestRefreshCountsWhatWasUnchanged checks the counts that the dashboard shows
// of the last refresh.
func TestRefreshCountsWhatWasUnchanged(t *testing.T) {
	statuses := map[string]string{
		"/repos/synced": git.SyncStatusSynced, "/repos/cleaned": git.SyncStatusCleaned,
		"/repos/one": git.SyncStatusUnchanged, "/repos/two": git.SyncStatusUnchanged, "/repos/failed": git.SyncStatusFailed,
	}
	cfg := &config.Config{}
	for path := range statuses {
		cfg.Repos = append(cfg.Repos, config.RepoEntry{Path: path})
	}
	srv := newSecurityTestServer(t, cfg, &mockGit{syncRepo: func(p string) (*git.SyncResult, error) {
		return &git.SyncResult{Status: statuses[p]}, nil
	}})
	t.Cleanup(srv.Close)
	srv.SetScheduler(scheduler.New(git.DefaultRunner(), nil))

	requireStatus(t, serveRecorder(srv, http.MethodPost, "/api/refresh", ""), http.StatusOK)

	got := srv.scheduler.LastResult()
	want := refresh.Summary{TotalRepos: 5, TotalUpdated: 2, TotalUpToDate: 2, TotalErrors: 1}
	if got == nil || got.TotalRepos != want.TotalRepos || got.TotalUpdated != want.TotalUpdated || got.TotalUpToDate != want.TotalUpToDate || got.TotalErrors != want.TotalErrors {
		t.Errorf("last result = %+v, want %+v", got, want)
	}
}

// TestBulkSyncOutlivesItsRequest has the client leave while one worktree is being
// synced and the other waits for its turn.
func TestBulkSyncOutlivesItsRequest(t *testing.T) {
	for _, endpoint := range []string{"/api/sync", "/api/refresh"} {
		t.Run(endpoint, func(t *testing.T) {
			g := newSlowSync()
			repo, worktree := repoWithWorktree(t)
			srv, _ := newDrainServer(t, g, repo, worktree)
			client, leave := context.WithCancel(t.Context())
			answer := inBackground(func() *httptest.ResponseRecorder {
				rr := httptest.NewRecorder()
				srv.Handler().ServeHTTP(rr, newLocalRequest(http.MethodPost, endpoint, nil).WithContext(client))
				return rr
			})
			first := awaitFrom(t, "first sync", g.started)

			leave()
			requireNone(t, "answered before the syncs were done", answer)
			close(g.finish)

			if second := awaitFrom(t, "second sync", g.started); second == first {
				t.Errorf("synced %s twice", first)
			}
			body := awaitFrom(t, "answer", answer).Body.String()
			if strings.Count(body, `"detail":"finished"`) != 2 || strings.Contains(body, `"error"`) {
				t.Errorf("body = %s, want both synced", body)
			}
		})
	}
}
