package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/security"
)

func waitForSecurityScanToSettle(t *testing.T, srv *Server, id string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		status := srv.securityScanner.Status(id)
		if status != security.StatusBuilding && status != security.StatusScanning {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("security scan did not settle; status=%s", srv.securityScanner.Status(id))
}

func TestSecurityHandlers_HTTPBranches(t *testing.T) {
	repo := t.TempDir()
	id := git.PathToID(repo)
	srv := testServerWithRepos(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	result := &security.ScanResult{
		RepoID: id, RepoPath: repo, Branch: "main", Status: security.StatusComplete,
		Vulnerabilities: []security.Vulnerability{{CVE: "CVE-1", Severity: security.SeverityHigh}},
		Summary:         security.ScanSummary{High: 1, Total: 1},
	}
	if testErr := srv.securityStore.Save(result); testErr != nil {
		t.Fatalf("save security result: %v", testErr)
	}

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "results not found repo", method: http.MethodGet, path: "/api/repos/missing/security", want: http.StatusNotFound},
		{name: "results cached", method: http.MethodGet, path: "/api/repos/" + id + "/security", want: http.StatusOK},
		{name: "status cached", method: http.MethodGet, path: "/api/repos/" + id + "/security/status", want: http.StatusOK},
		{name: "fix invalid json", method: http.MethodPost, path: "/api/repos/" + id + "/security/fix", body: "{", want: http.StatusBadRequest},
		{name: "fix status idle sse", method: http.MethodGet, path: "/api/repos/" + id + "/security/fix/status", want: http.StatusOK},
		{name: "clear fix state", method: http.MethodDelete, path: "/api/repos/" + id + "/security/fix-state", want: http.StatusOK},
		{name: "cancel no active fix", method: http.MethodPost, path: "/api/repos/" + id + "/security/fix/cancel", want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := serveRecorder(srv, tt.method, tt.path, tt.body)
			requireStatus(t, rr, tt.want)
		})
	}
}

func TestSecurityHandlers_NoCachedResultsAndSSEHelpers(t *testing.T) {
	repo := t.TempDir()
	id := git.PathToID(repo)
	srv := testServerWithRepos(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})

	tests := []struct {
		name string
		path string
		code int
		want string
	}{
		{name: "results no cached scan", path: "/api/repos/" + id + "/security", code: http.StatusNotFound, want: "no security scan results"},
		{name: "status idle no cached scan", path: "/api/repos/" + id + "/security/status", code: http.StatusOK, want: `"status":"idle"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := serveRecorder(srv, http.MethodGet, tt.path, "")
			requireStatus(t, rr, tt.code)
			if !strings.Contains(rr.Body.String(), tt.want) {
				t.Fatalf("body %q does not contain %q", rr.Body.String(), tt.want)
			}
		})
	}

	rr := httptest.NewRecorder()
	if !srv.sendSecurityFixTick(rr, rr, id, &fixStatusStreamState{}) {
		t.Fatal("expected nil fix job tick to finish")
	}
	if !strings.Contains(rr.Body.String(), `"status":"completed"`) {
		t.Fatalf("expected completed SSE, got %q", rr.Body.String())
	}

	state := &security.FixJobState{
		RepoID: id, Status: security.FixDone, Step: 7,
		Output: []string{"line one"}, PRURL: "https://example.test/pr/1", Error: "done error",
	}
	if testErr := srv.securityStore.SaveFixState(state); testErr != nil {
		t.Fatalf("save done fix state: %v", testErr)
	}
	rr = serveRecorder(srv, http.MethodGet, "/api/repos/"+id+"/security/fix/status", "")
	requireStatus(t, rr, http.StatusOK)
	body := rr.Body.String()
	for _, want := range []string{"event: output", "line one", "event: done", "prURL", "done error"} {
		if !strings.Contains(body, want) {
			t.Fatalf("SSE body %q missing %q", body, want)
		}
	}

	rr = httptest.NewRecorder()
	if !srv.sendSecurityFixTick(rr, rr, id, &fixStatusStreamState{lastStep: -1}) {
		t.Fatal("expected completed persisted fix tick to finish")
	}
	if !strings.Contains(rr.Body.String(), "event: done") {
		t.Fatalf("expected done tick SSE, got %q", rr.Body.String())
	}
}

// A connection that followed a fix to its end gets each line once: the end does
// not send again what the ticks before it have sent.
func TestSecurityFixStreamSendsEachLineOnce(t *testing.T) {
	repo := t.TempDir()
	id := git.PathToID(repo)
	srv := testServerWithRepos(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	save := func(status security.FixStatus, output ...string) {
		t.Helper()
		state := &security.FixJobState{RepoID: id, Status: status, Step: 3, Output: output, StartedAt: time.Now()}
		if err := srv.securityStore.SaveFixState(state); err != nil {
			t.Fatalf("save fix state: %v", err)
		}
	}

	rr := httptest.NewRecorder()
	streamState := &fixStatusStreamState{}
	save(security.FixFixing, "line one", "line two")
	if srv.sendSecurityFixTick(rr, rr, id, streamState) {
		t.Fatal("the stream ended while the fix was running")
	}
	save(security.FixFailed, "line one", "line two", "line three")
	if !srv.sendSecurityFixTick(rr, rr, id, streamState) {
		t.Fatal("the stream went on after the fix had ended")
	}

	body := rr.Body.String()
	for _, line := range []string{"line one", "line two", "line three"} {
		if got := strings.Count(body, line); got != 1 {
			t.Errorf("%q was sent %d times, want once:\n%s", line, got, body)
		}
	}
	if !strings.Contains(body[strings.LastIndex(body, "line three"):], "event: done") {
		t.Errorf("no done event after the last line:\n%s", body)
	}
}

func TestSecurityFixTickWithPersistedRunningState(t *testing.T) {
	repo := t.TempDir()
	id := git.PathToID(repo)
	srv := testServerWithRepos(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	state := &security.FixJobState{
		RepoID: id, Status: security.FixFixing, Step: 3,
		Output: []string{"first", "second"}, StartedAt: time.Now(),
	}
	if testErr := srv.securityStore.SaveFixState(state); testErr != nil {
		t.Fatalf("save running fix state: %v", testErr)
	}

	rr := httptest.NewRecorder()
	streamState := &fixStatusStreamState{lastStep: -1}
	if srv.sendSecurityFixTick(rr, rr, id, streamState) {
		t.Fatal("expected running fix tick to continue")
	}
	body := rr.Body.String()
	for _, want := range []string{"event: output", "first", "second", "event: step"} {
		if !strings.Contains(body, want) {
			t.Fatalf("SSE body %q missing %q", body, want)
		}
	}
	if streamState.lastOutputLen != 2 || streamState.lastStep != 3 {
		t.Fatalf("stream state = %+v, want output=2 step=3", streamState)
	}
}

func TestSecurityTriggerFixBranches(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		saveResult bool
		saveState  *security.FixJobState
		wantStatus string
	}{
		{name: "start fresh with cve filter", body: `{"cves":["CVE-2"]}`, saveResult: true, wantStatus: statusStarted},
		{name: "explicit resume", body: `{"resume":true}`, wantStatus: "resumed"},
		{name: "restart deletes state", body: `{"restart":true}`, saveState: &security.FixJobState{Status: security.FixFailed}, wantStatus: statusStarted},
		{name: "default resumes failed worktree", body: `{}`, saveState: &security.FixJobState{Status: security.FixFailed, WorktreePath: "kept-worktree"}, wantStatus: "resumed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := t.TempDir()
			id := git.PathToID(repo)
			srv := testServerWithRepos(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
			if tt.saveResult {
				result := &security.ScanResult{
					RepoID: id, RepoPath: repo, Branch: "main", Status: security.StatusComplete,
					Vulnerabilities: []security.Vulnerability{{CVE: "CVE-1"}, {CVE: "CVE-2"}},
				}
				if testErr := srv.securityStore.Save(result); testErr != nil {
					t.Fatalf("save result: %v", testErr)
				}
			}
			if tt.saveState != nil {
				state := *tt.saveState
				state.RepoID = id
				state.RepoPath = repo
				if testErr := srv.securityStore.SaveFixState(&state); testErr != nil {
					t.Fatalf("save fix state: %v", testErr)
				}
			}
			rr := serveRecorder(srv, http.MethodPost, "/api/repos/"+id+"/security/fix", tt.body)
			requireStatus(t, rr, http.StatusOK)
			var got map[string]string
			if testErr := json.NewDecoder(rr.Body).Decode(&got); testErr != nil {
				t.Fatalf("decode response: %v", testErr)
			}
			if got[jsonKeyStatus] != tt.wantStatus {
				t.Fatalf("status = %q, want %q", got[jsonKeyStatus], tt.wantStatus)
			}
			srv.securityFixer.Cancel(id)
			// The job writes to the test's directories until it has ended.
			within(t, func() { <-srv.securityFixer.Stop() })
		})
	}
}

func TestSecurityHandlers_ErrorBranchesAndHelpers(t *testing.T) {
	repo := t.TempDir()
	id := git.PathToID(repo)
	errPath := filepath.Join(t.TempDir(), "security-file")
	if testErr := os.WriteFile(errPath, []byte("not a dir"), 0o644); testErr != nil {
		t.Fatalf("write security sentinel: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repo}}}, &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, errors.New("git info failed") },
	}, &mockScanner{}, nil, WithSecurityDir(errPath), WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name   string
		method string
		path   string
		want   int
	}{
		{name: "results store error", method: http.MethodGet, path: "/api/repos/" + id + "/security", want: http.StatusInternalServerError},
		{name: "status store error", method: http.MethodGet, path: "/api/repos/" + id + "/security/status", want: http.StatusInternalServerError},
		{name: "trigger scan git error", method: http.MethodPost, path: "/api/repos/" + id + "/security/scan", want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := serveRecorder(srv, tt.method, tt.path, "")
			requireStatus(t, rr, tt.want)
		})
	}
}

func TestSecurityNotFoundBranches(t *testing.T) {
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "fix missing repo", method: http.MethodPost, path: "/api/repos/missing/security/fix"},
		{name: "fix status missing repo", method: http.MethodGet, path: "/api/repos/missing/security/fix/status"},
		{name: "clear missing repo", method: http.MethodDelete, path: "/api/repos/missing/security/fix-state"},
		{name: "cancel missing repo", method: http.MethodPost, path: "/api/repos/missing/security/fix/cancel"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, `{}`), http.StatusNotFound)
		})
	}
}

func TestSecurityHelpers(t *testing.T) {
	t.Parallel()
	vulns := []security.Vulnerability{{CVE: "CVE-1"}, {CVE: "CVE-2"}}
	tests := []struct {
		name string
		cves []string
		want int
	}{
		{name: "all when empty", cves: nil, want: 2},
		{name: "matching subset", cves: []string{"CVE-2"}, want: 1},
		{name: "no matches", cves: []string{"CVE-3"}, want: 0},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := filterVulnsByCVE(vulns, tt.cves); len(got) != tt.want {
				t.Fatalf("len = %d, want %d", len(got), tt.want)
			}
		})
	}
}

func TestSecurityFixStatusWithoutFlusher(t *testing.T) {
	repo := t.TempDir()
	id := git.PathToID(repo)
	srv := testServerWithRepos(t, &config.Config{Repos: []config.RepoEntry{{Path: repo}}})
	req := newLocalRequest(http.MethodGet, "/api/repos/"+id+"/security/fix/status", nil)
	rctx := chiRouteContext(req, "id", id)
	srv.handleSecurityFixStatus(nonFlushingResponseWriter{header: http.Header{}}, req.WithContext(rctx))
}

type nonFlushingResponseWriter struct {
	header http.Header
	code   int
}

func (n nonFlushingResponseWriter) Header() http.Header { return n.header }

func (n nonFlushingResponseWriter) Write(b []byte) (int, error) { return len(b), nil }

func (n nonFlushingResponseWriter) WriteHeader(statusCode int) { n.code = statusCode }

func TestHandleTriggerSecurityScanBranches(t *testing.T) {
	repoPath := t.TempDir()
	id := git.PathToID(repoPath)
	tests := []struct {
		name        string
		id          string
		infoErr     error
		ecosystems  []string
		wantStatus  int
		waitForScan bool
	}{
		{name: "missing repo", id: "missing", wantStatus: http.StatusNotFound},
		{name: "repo info error", id: id, infoErr: errors.New("info failed"), wantStatus: http.StatusInternalServerError},
		{name: "starts golem scan", id: id, ecosystems: []string{"golem"}, wantStatus: http.StatusOK, waitForScan: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath, Ecosystems: tc.ecosystems}}}
			srv := NewWithDeps(cfg, &mockGit{
				getRepoInfo: func(p string) (*git.RepoInfo, error) {
					if tc.infoErr != nil {
						return nil, tc.infoErr
					}
					return &git.RepoInfo{ID: git.PathToID(p), Name: filepath.Base(p), Path: p, Branch: "main"}, nil
				},
			}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
			done := make(chan struct{})
			var once sync.Once
			if tc.waitForScan {
				bus := notification.NewEventBus()
				srv.SetEventBus(bus)
				srv.securityScanner.SetEventBus(bus)
				fakeBashDir := t.TempDir()
				fakeBash := filepath.Join(fakeBashDir, "bash")
				if err := os.WriteFile(fakeBash, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", fakeBashDir)
				unsub := bus.Subscribe(notification.SubscribeFilter{EventTypes: []notification.EventType{
					notification.EventSecurityScanComplete,
					notification.EventSecurityScanFailed,
				}}, func(notification.Event) { once.Do(func() { close(done) }) })
				defer unsub()
			}
			req := newLocalRequest(http.MethodPost, "/api/repos/"+tc.id+"/security/scan", nil)
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, req)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.wantStatus, w.Body.String())
			}
			if tc.waitForScan {
				select {
				case <-done:
				case <-time.After(10 * time.Second):
					t.Fatal("timed out waiting for security scan to complete")
				}
			}
		})
	}
}

func TestSecurityStatusAndResultsBranches(t *testing.T) {
	repoPath := t.TempDir()
	id := git.PathToID(repoPath)
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	status := security.StatusFailed
	result := &security.ScanResult{RepoID: id, RepoPath: repoPath, Status: status, ScannedAt: time.Now()}
	if err := srv.securityStore.Save(result); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		path string
		want int
	}{
		{name: "results found", path: "/api/repos/" + id + "/security", want: http.StatusOK},
		{name: "status cached", path: "/api/repos/" + id + "/security/status", want: http.StatusOK},
		{name: "results missing repo", path: "/api/repos/missing/security", want: http.StatusNotFound},
		{name: "status missing repo", path: "/api/repos/missing/security/status", want: http.StatusNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := newLocalRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.want, w.Body.String())
			}
		})
	}
}
