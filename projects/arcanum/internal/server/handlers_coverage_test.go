package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"udit.ca/arcanum/internal/cantrip"
	"udit.ca/arcanum/internal/cluster"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/plugin"
	"udit.ca/arcanum/internal/security"
)

func testServerWithRepos(t *testing.T, cfg *config.Config) *Server {
	t.Helper()
	srv := NewWithDeps(cfg, &mockGit{getRepoInfo: func(p string) (*git.RepoInfo, error) {
		return &git.RepoInfo{ID: git.PathToID(p), Name: filepath.Base(p), Path: p, Branch: "main"}, nil
	}}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	return srv
}

func serveRecorder(srv *Server, method, target string, body string) *httptest.ResponseRecorder {
	req := newLocalRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set(headerContentType, mimeApplicationJSON)
	}
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	return rr
}

func requireStatus(t *testing.T, rr *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rr.Code != want {
		t.Fatalf("status = %d, want %d; body=%s", rr.Code, want, rr.Body.String())
	}
}

func requireStatusOneOf(t *testing.T, rr *httptest.ResponseRecorder, wants ...int) {
	t.Helper()
	for _, want := range wants {
		if rr.Code == want {
			return
		}
	}
	t.Fatalf("status = %d, want one of %v; body=%s", rr.Code, wants, rr.Body.String())
}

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
			time.Sleep(250 * time.Millisecond)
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

func TestAspectRuneEntryHelpers(t *testing.T) {
	t.Parallel()
	disabled := false
	aspect := &plugin.DiscoveredAspect{Manifest: &plugin.AspectManifest{
		Name: "custom-aspect", Version: "1.2.3", ShortDescription: "short", LongDescription: "long", Author: "me",
		Homepage: "https://example.test", Enabled: &disabled, Type: plugin.AspectTypeDetailPane, Entrypoint: "dist/index.js",
		Condition: "test -f go.mod", Tabs: []plugin.AspectTab{{ID: "tab", Label: "Tab"}}, Examples: []string{"ex"},
		Source: &plugin.SourceInfo{Type: "git", URL: "https://example.test/a.git"},
	}, Dir: "/repo/aspect", EntryFile: "/repo/aspect/dist/index.js"}
	aspectEntry := toAspectDetailEntry(aspect)
	if aspectEntry.Enabled || aspectEntry.Source == nil || aspectEntry.Source.URL == "" || len(aspectEntry.Tabs) != 1 {
		t.Fatalf("unexpected aspect entry: %+v", aspectEntry)
	}

	runePlugin := &plugin.DiscoveredPlugin{Manifest: &plugin.PluginManifest{
		Name: "rune", Version: "2.0.0", ShortDescription: "short", LongDescription: "long", Command: "echo hi",
		Author: "me", Homepage: "https://example.test", Parent: "repo", Examples: []string{"rune ex"},
		Platforms: []plugin.Platform{{OS: "linux", Arch: "amd64"}}, Subcommands: []plugin.Subcommand{{Name: "sub"}},
		Source: &plugin.SourceInfo{Type: "release", URL: "https://example.test/r"},
	}, Dir: "/repo/rune", BinaryPath: "/repo/rune/bin"}
	runeEntry := toRuneDetailEntry(runePlugin)
	if !runeEntry.Enabled || runeEntry.Source == nil || len(runeEntry.Subcommands) != 1 || len(runeEntry.Platforms) != 1 {
		t.Fatalf("unexpected rune entry: %+v", runeEntry)
	}
}

func TestAspectAndRuneHandlerValidation(t *testing.T) {
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "aspect install invalid json", method: http.MethodPost, path: "/api/aspects/install", body: "{", want: http.StatusBadRequest},
		{name: "aspect install missing source", method: http.MethodPost, path: "/api/aspects/install", body: `{}`, want: http.StatusBadRequest},
		{name: "aspect install source error", method: http.MethodPost, path: "/api/aspects/install", body: `{"source":"` + filepath.Join(t.TempDir(), "missing-aspect") + `","force":true,"from_source":"local","branch":"main"}`, want: http.StatusInternalServerError},
		{name: "aspect enable missing", method: http.MethodPost, path: "/api/aspects/missing/enable", want: http.StatusInternalServerError},
		{name: "aspect disable missing", method: http.MethodPost, path: "/api/aspects/missing/disable", want: http.StatusInternalServerError},
		{name: "aspect remove missing", method: http.MethodDelete, path: "/api/aspects/missing", want: http.StatusInternalServerError},
		{name: "aspect update missing", method: http.MethodPost, path: "/api/aspects/missing/update", want: http.StatusInternalServerError},
		{name: "rune install invalid json", method: http.MethodPost, path: "/api/runes/install", body: "{", want: http.StatusBadRequest},
		{name: "rune install missing source", method: http.MethodPost, path: "/api/runes/install", body: `{}`, want: http.StatusBadRequest},
		{name: "rune install source error", method: http.MethodPost, path: "/api/runes/install", body: `{"source":"` + filepath.Join(t.TempDir(), "missing-rune") + `","force":true,"from_source":"local","branch":"main"}`, want: http.StatusInternalServerError},
		{name: "rune enable missing", method: http.MethodPost, path: "/api/runes/missing/enable", want: http.StatusInternalServerError},
		{name: "rune disable locked", method: http.MethodPost, path: "/api/runes/golem/disable", want: http.StatusForbidden},
		{name: "rune disable missing", method: http.MethodPost, path: "/api/runes/missing/disable", want: http.StatusInternalServerError},
		{name: "rune remove missing", method: http.MethodDelete, path: "/api/runes/missing", want: http.StatusInternalServerError},
		{name: "rune update missing", method: http.MethodPost, path: "/api/runes/missing/update", want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
}

func TestAspectBundleAndAssetHandlers(t *testing.T) {
	aspectRoot := t.TempDir()
	aspectDir := filepath.Join(aspectRoot, "custom")
	if testErr := os.MkdirAll(filepath.Join(aspectDir, "dist"), 0o755); testErr != nil {
		t.Fatalf("mkdir aspect: %v", testErr)
	}
	manifest := strings.Join([]string{
		"apiVersion: arcanum.dev/v1",
		"name: custom",
		"version: 1.0.0",
		"shortDescription: Custom",
		"type: detail-pane",
		"entrypoint: dist/bundle.js",
		"",
	}, "\n")
	if testErr := os.WriteFile(filepath.Join(aspectDir, "aspect.yaml"), []byte(manifest), 0o644); testErr != nil {
		t.Fatalf("write manifest: %v", testErr)
	}
	if testErr := os.WriteFile(filepath.Join(aspectDir, "dist", "bundle.js"), []byte("console.log('ok')"), 0o644); testErr != nil {
		t.Fatalf("write bundle: %v", testErr)
	}
	if testErr := os.WriteFile(filepath.Join(aspectDir, "dist", "asset.txt"), []byte("asset"), 0o644); testErr != nil {
		t.Fatalf("write asset: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), aspectRoot))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name string
		path string
		want int
	}{
		{name: "bundle", path: "/api/aspects/custom/bundle", want: http.StatusOK},
		{name: "asset", path: "/api/aspects/custom/assets/dist/asset.txt", want: http.StatusOK},
		{name: "missing aspect bundle", path: "/api/aspects/missing/bundle", want: http.StatusNotFound},
		{name: "missing aspect asset", path: "/api/aspects/missing/assets/dist/asset.txt", want: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, http.MethodGet, tt.path, ""), tt.want)
		})
	}

	inlineDir := filepath.Join(aspectRoot, "inline")
	if testErr := os.MkdirAll(inlineDir, 0o755); testErr != nil {
		t.Fatalf("mkdir inline aspect: %v", testErr)
	}
	inlineManifest := strings.ReplaceAll(manifest, "name: custom", "name: inline")
	inlineManifest = strings.ReplaceAll(inlineManifest, "entrypoint: dist/bundle.js", "entrypoint: inline")
	if testErr := os.WriteFile(filepath.Join(inlineDir, "aspect.yaml"), []byte(inlineManifest), 0o644); testErr != nil {
		t.Fatalf("write inline manifest: %v", testErr)
	}
	srv.aspectManager.Refresh()
	requireStatus(t, serveRecorder(srv, http.MethodGet, "/api/aspects/inline/bundle", ""), http.StatusNotFound)

	req := newLocalRequest(http.MethodGet, "/api/aspects/custom/assets/../aspect.yaml", nil)
	req = req.WithContext(chiRouteContext(req, "name", "custom"))
	chi.RouteContext(req.Context()).URLParams.Add("*", "../aspect.yaml")
	rr := httptest.NewRecorder()
	srv.handleAspectAsset(rr, req)
	requireStatus(t, rr, http.StatusNotFound)
}

func TestAspectHandlersSuccessBranches(t *testing.T) {
	aspectRoot := t.TempDir()
	aspectDir := filepath.Join(aspectRoot, "toggle")
	if testErr := os.MkdirAll(aspectDir, 0o755); testErr != nil {
		t.Fatalf("mkdir aspect: %v", testErr)
	}
	manifest := strings.Join([]string{
		"apiVersion: arcanum.dev/v1",
		"name: toggle",
		"version: 1.0.0",
		"shortDescription: Toggle",
		"type: detail-pane",
		"entrypoint: inline",
		"",
	}, "\n")
	if testErr := os.WriteFile(filepath.Join(aspectDir, "aspect.yaml"), []byte(manifest), 0o644); testErr != nil {
		t.Fatalf("write aspect manifest: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), aspectRoot))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name   string
		method string
		path   string
		want   int
	}{
		{name: "get aspect", method: http.MethodGet, path: "/api/aspects/toggle", want: http.StatusOK},
		{name: "disable aspect", method: http.MethodPost, path: "/api/aspects/toggle/disable", want: http.StatusOK},
		{name: "enable aspect", method: http.MethodPost, path: "/api/aspects/toggle/enable", want: http.StatusOK},
		{name: "remove aspect", method: http.MethodDelete, path: "/api/aspects/toggle", want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, ""), tt.want)
		})
	}
}

func TestAspectRemoveBundledDiscoveredForbidden(t *testing.T) {
	aspectRoot := t.TempDir()
	aspectDir := filepath.Join(aspectRoot, "clusters")
	testErr := os.MkdirAll(aspectDir, 0o755)
	if testErr != nil {
		t.Fatalf("mkdir core aspect: %v", testErr)
	}
	manifest := strings.Join([]string{
		"apiVersion: arcanum.dev/v1",
		"name: clusters",
		"version: 1.0.0",
		"shortDescription: Core",
		"type: detail-pane",
		"entrypoint: inline",
		"",
	}, "\n")
	testErr = os.WriteFile(filepath.Join(aspectDir, "aspect.yaml"), []byte(manifest), 0o644)
	if testErr != nil {
		t.Fatalf("write core aspect manifest: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), aspectRoot))
	t.Cleanup(func() { srv.Close() })
	requireStatus(t, serveRecorder(srv, http.MethodDelete, "/api/aspects/clusters", ""), http.StatusForbidden)
}

func TestRuneHandlersSuccessBranches(t *testing.T) {
	runeRoot := t.TempDir()
	runeDir := filepath.Join(runeRoot, "toggle-rune")
	if testErr := os.MkdirAll(runeDir, 0o755); testErr != nil {
		t.Fatalf("mkdir rune: %v", testErr)
	}
	binPath := filepath.Join(runeDir, "toggle.sh")
	if testErr := os.WriteFile(binPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); testErr != nil {
		t.Fatalf("write rune command: %v", testErr)
	}
	manifest := strings.Join([]string{
		"apiVersion: arcanum.dev/v1",
		"name: toggle-rune",
		"version: 1.0.0",
		"shortDescription: Toggle",
		"command: toggle.sh",
		"",
	}, "\n")
	if testErr := os.WriteFile(filepath.Join(runeDir, "rune.yaml"), []byte(manifest), 0o644); testErr != nil {
		t.Fatalf("write rune manifest: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(runeRoot, t.TempDir()))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name   string
		method string
		path   string
		want   int
	}{
		{name: "disable rune", method: http.MethodPost, path: "/api/runes/toggle-rune/disable", want: http.StatusOK},
		{name: "enable rune", method: http.MethodPost, path: "/api/runes/toggle-rune/enable", want: http.StatusOK},
		{name: "remove rune", method: http.MethodDelete, path: "/api/runes/toggle-rune", want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, ""), tt.want)
		})
	}
}

func TestCantripHandlersAdditionalBranches(t *testing.T) {
	repo := t.TempDir()
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repo}}, Cantrips: map[string]config.Cantrip{
		"hello": {Run: "printf hello", Scope: "single", Repos: "*"},
		"all":   {Run: "printf all", Scope: "all", Repos: "*"},
	}}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "check missing cantrip", method: http.MethodPost, path: "/api/cantrips/missing/check", body: `{}`, want: http.StatusNotFound},
		{name: "check repo required", method: http.MethodPost, path: "/api/cantrips/hello/check", body: `{}`, want: http.StatusBadRequest},
		{name: "check available", method: http.MethodPost, path: "/api/cantrips/hello/check", body: `{"repo":"` + repo + `"}`, want: http.StatusOK},
		{name: "run missing", method: http.MethodPost, path: "/api/cantrips/missing/run", body: `{}`, want: http.StatusNotFound},
		{name: "run invalid json", method: http.MethodPost, path: "/api/cantrips/hello/run", body: `{`, want: http.StatusBadRequest},
		{name: "run single repo required", method: http.MethodPost, path: "/api/cantrips/hello/run", body: `{}`, want: http.StatusBadRequest},
		{name: "run all", method: http.MethodPost, path: "/api/cantrips/all/run", body: `{}`, want: http.StatusOK},
		{name: "availability repo required", method: http.MethodPost, path: "/api/cantrips/availability", body: `{}`, want: http.StatusBadRequest},
		{name: "availability ok", method: http.MethodPost, path: "/api/cantrips/availability", body: `{"repo":"` + repo + `"}`, want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
	if len(srv.cantripAvailabilityForRepo(repo)) == 0 {
		t.Fatal("expected cantrip availability")
	}
}

func TestCantripAddRemoveSaveFailures(t *testing.T) {
	saveErr := errors.New("save failed")
	srv := NewWithDeps(&config.Config{Cantrips: map[string]config.Cantrip{"user": {Run: "printf user"}}}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return saveErr }, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	coreName := ""
	for name := range cantrip.CoreCantrips() {
		coreName = name
		break
	}
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "add invalid json", method: http.MethodPost, path: "/api/cantrips/add", body: `{`, want: http.StatusBadRequest},
		{name: "add missing fields", method: http.MethodPost, path: "/api/cantrips/add", body: `{"name":"x"}`, want: http.StatusBadRequest},
		{name: "add name spaces", method: http.MethodPost, path: "/api/cantrips/add", body: `{"name":"bad name","run":"printf x"}`, want: http.StatusBadRequest},
		{name: "add conflict", method: http.MethodPost, path: "/api/cantrips/add", body: `{"name":"user","run":"printf x"}`, want: http.StatusConflict},
		{name: "add save failure", method: http.MethodPost, path: "/api/cantrips/add", body: `{"name":"new","run":"printf x"}`, want: http.StatusInternalServerError},
		{name: "remove core forbidden", method: http.MethodDelete, path: "/api/cantrips/" + coreName, want: http.StatusForbidden},
		{name: "remove save failure", method: http.MethodDelete, path: "/api/cantrips/user", want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
}

func TestClusterParserRemainingBranches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		fn   func() bool
	}{
		{name: "empty container reason", fn: func() bool { return extractContainerReason(k8sContainerStatus{}) == "" }},
		{name: "pending fallback", fn: func() bool { return extractPendingReason(k8sPod{}) == k8sPhasePending }},
		{name: "version empty", fn: func() bool { return !isVersionToken("") }},
		{name: "version rc", fn: func() bool { return isVersionToken("rc1") }},
		{name: "version false", fn: func() bool { return !isVersionToken("stable") }},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if !tt.fn() {
				t.Fatal("predicate returned false")
			}
		})
	}
}

func TestClusterHandlersActiveContextErrors(t *testing.T) {
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(name, _ string) (string, error) { return "/bin/" + name, nil }
	t.Setenv("HOME", t.TempDir())
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name  string
		path  string
		wants []int
	}{
		{name: "health reports unavailable", path: "/api/cluster/health", wants: []int{http.StatusOK}},
		{name: "pods active context error", path: "/api/cluster/pods/problems", wants: []int{http.StatusInternalServerError}},
		{name: "nodes active context or top error", path: "/api/cluster/nodes/resources", wants: []int{http.StatusOK, http.StatusInternalServerError}},
		{name: "events active context error", path: "/api/cluster/events", wants: []int{http.StatusInternalServerError}},
		{name: "helm active context error", path: "/api/cluster/helm/releases", wants: []int{http.StatusInternalServerError}},
		{name: "drift active context error", path: "/api/cluster/deploys/drift", wants: []int{http.StatusInternalServerError}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatusOneOf(t, serveRecorder(srv, http.MethodGet, tt.path, ""), tt.wants...)
		})
	}
}

func TestClusterHandlersWithFakeTools(t *testing.T) {
	binDir := t.TempDir()
	writeFakeTool(t, filepath.Join(binDir, "kubectl"), `#!/bin/sh
case "$*" in
  *"get nodes -o json"*) echo '{"items":[{"metadata":{"name":"n1"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}' ;;
  *"get pods -A -o json"*) echo '{"items":[{"metadata":{"name":"p1","namespace":"ns","creationTimestamp":"2026-01-01T00:00:00Z"},"status":{"phase":"Running","containerStatuses":[{"ready":true,"restartCount":0,"image":"img"}]},"spec":{"nodeName":"n1","containers":[{"image":"img"}]}}]}' ;;
  *"top nodes"*) echo 'n1 10m 10% 100Mi 20%' ;;
  *"get events"*) echo '{"items":[]}' ;;
  *) echo '{}' ;;
esac
`)
	writeFakeTool(t, filepath.Join(binDir, "helm"), `#!/bin/sh
echo '[{"name":"rel","namespace":"ns","revision":"1","updated":"now","status":"deployed","chart":"app-1.0.0","app_version":"1"}]'
`)
	home := t.TempDir()
	writeGolemConfig(t, home, "active-cluster: dev\nclusters:\n  dev:\n    kube-context: ctx-dev\n")
	t.Setenv("HOME", home)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(name, expandedPath string) (string, error) {
		return exec.LookPath(name)
	}

	repo := t.TempDir()
	chartDir := filepath.Join(repo, "helm-charts", "app")
	if testErr := os.MkdirAll(chartDir, 0o755); testErr != nil {
		t.Fatalf("mkdir chart: %v", testErr)
	}
	if testErr := os.WriteFile(filepath.Join(chartDir, "Chart.yaml"), []byte("name: app\nversion: 2.0.0\n"), 0o644); testErr != nil {
		t.Fatalf("write chart: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repo}}}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name string
		path string
	}{
		{name: "health success", path: "/api/cluster/health"},
		{name: "pod problems success", path: "/api/cluster/pods/problems"},
		{name: "node resources success", path: "/api/cluster/nodes/resources"},
		{name: "events success", path: "/api/cluster/events"},
		{name: "helm releases success", path: "/api/cluster/helm/releases"},
		{name: "deploy drift success", path: "/api/cluster/deploys/drift"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, http.MethodGet, tt.path, ""), http.StatusOK)
		})
	}
}

func writeFakeTool(t *testing.T, path, content string) {
	t.Helper()
	if testErr := os.WriteFile(path, []byte(content), 0o755); testErr != nil {
		t.Fatalf("write fake tool %s: %v", path, testErr)
	}
}

// writeGolemConfig writes a golem config fixture under home and redirects
// the config lookup at it. Overriding the lookup is what makes these tests
// hermetic: golemConfigPaths consults GOLEM_CONFIG_DIR and XDG_CONFIG_HOME,
// so on a host that has either, setting HOME alone is not enough — the real
// file wins and the fixture is silently ignored. The status command is stubbed
// to fail so no test shells out to a real gol.
func writeGolemConfig(t *testing.T, home, content string) {
	t.Helper()
	cfgDir := filepath.Join(home, ".golem")
	if testErr := os.MkdirAll(cfgDir, 0o755); testErr != nil {
		t.Fatalf("mkdir golem config: %v", testErr)
	}
	cfgPath := filepath.Join(cfgDir, "config.yaml")
	if testErr := os.WriteFile(cfgPath, []byte(content), 0o644); testErr != nil {
		t.Fatalf("write golem config: %v", testErr)
	}
	original := golemConfigPathsFn
	t.Cleanup(func() { golemConfigPathsFn = original })
	golemConfigPathsFn = func() []string { return []string{cfgPath} }
	originalStatus := golemStatusRunFn
	t.Cleanup(func() { golemStatusRunFn = originalStatus })
	golemStatusRunFn = func(context.Context) ([]byte, error) { return nil, errors.New("gol not available") }
}

func TestClusterHelmInvalidJSONBranches(t *testing.T) {
	binDir := t.TempDir()
	writeFakeTool(t, filepath.Join(binDir, "helm"), `#!/bin/sh
echo 'not-json'
`)
	home := t.TempDir()
	writeGolemConfig(t, home, "active-cluster: dev\nclusters:\n  dev:\n    kube-context: ctx-dev\n")
	t.Setenv("HOME", home)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(name, expandedPath string) (string, error) {
		return exec.LookPath(name)
	}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name string
		path string
	}{
		{name: "helm releases invalid json", path: "/api/cluster/helm/releases"},
		{name: "deploy drift invalid json", path: "/api/cluster/deploys/drift"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, http.MethodGet, tt.path, ""), http.StatusInternalServerError)
		})
	}
}

func TestCodexHandlers(t *testing.T) {
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "list", method: http.MethodGet, path: "/api/codex"},
		{name: "search", method: http.MethodGet, path: "/api/codex/search?q=pull-requests"},
		{name: "refresh", method: http.MethodPost, path: "/api/codex/refresh"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, ""), http.StatusOK)
		})
	}
}

func TestNotificationAdditionalBranches(t *testing.T) {
	srv := NewWithDeps(&config.Config{NotificationPrefs: notification.DefaultPreferences()}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return errors.New("save prefs") }, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "delete invalid json", method: http.MethodDelete, path: "/api/notifications", body: `{`, want: http.StatusBadRequest},
		{name: "delete empty ids", method: http.MethodDelete, path: "/api/notifications", body: `{"ids":[]}`, want: http.StatusBadRequest},
		{name: "prefs invalid json", method: http.MethodPut, path: "/api/notifications/preferences", body: `{`, want: http.StatusBadRequest},
		{name: "prefs save error", method: http.MethodPut, path: "/api/notifications/preferences", body: `{"enabled":true}`, want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
}

func TestNotificationNilStoreBranches(t *testing.T) {
	srv := NewWithDeps(&config.Config{NotificationPrefs: notification.DefaultPreferences()}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	srv.notifStore = nil
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "list nil store", method: http.MethodGet, path: "/api/notifications", want: http.StatusOK},
		{name: "mark read nil store", method: http.MethodPost, path: "/api/notifications/read", body: `{"ids":["x"]}`, want: http.StatusNoContent},
		{name: "mark all nil store", method: http.MethodPost, path: "/api/notifications/read-all", want: http.StatusNoContent},
		{name: "delete nil store", method: http.MethodDelete, path: "/api/notifications", body: `{"ids":["x"]}`, want: http.StatusNoContent},
		{name: "unread nil store", method: http.MethodGet, path: "/api/notifications/unread-count", want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
}

func TestNotificationStoreErrorBranches(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), "not-a-dir")
	testErr := os.WriteFile(configFile, []byte("x"), 0o644)
	if testErr != nil {
		t.Fatalf("write notification config sentinel: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{NotificationPrefs: notification.DefaultPreferences()}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	srv.notifStore = notification.NewStore(configFile)

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "list store error", method: http.MethodGet, path: "/api/notifications", want: http.StatusInternalServerError},
		{name: "mark read store error", method: http.MethodPost, path: "/api/notifications/read", body: `{"ids":["x"]}`, want: http.StatusInternalServerError},
		{name: "mark all store error", method: http.MethodPost, path: "/api/notifications/read-all", want: http.StatusInternalServerError},
		{name: "delete store error", method: http.MethodDelete, path: "/api/notifications", body: `{"ids":["x"]}`, want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
}

func TestGolemConfigPathsOrder(t *testing.T) {
	home := t.TempDir()
	xdg := t.TempDir()
	override := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{
			name: "defaults",
			env:  map[string]string{golemConfigDirEnv: "", xdgConfigHomeEnv: ""},
			want: []string{
				filepath.Join(home, ".config", "golem", "config.yaml"),
				filepath.Join(home, ".golem", "config.yaml"),
			},
		},
		{
			name: "xdg and explicit directory come first",
			env:  map[string]string{golemConfigDirEnv: override, xdgConfigHomeEnv: xdg},
			want: []string{
				filepath.Join(override, "config.yaml"),
				filepath.Join(xdg, "golem", "config.yaml"),
				filepath.Join(home, ".config", "golem", "config.yaml"),
				filepath.Join(home, ".golem", "config.yaml"),
			},
		},
		{
			name: "relative xdg is ignored",
			env:  map[string]string{golemConfigDirEnv: "", xdgConfigHomeEnv: "relative/dir"},
			want: []string{
				filepath.Join(home, ".config", "golem", "config.yaml"),
				filepath.Join(home, ".golem", "config.yaml"),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			got := golemConfigPaths()
			for _, p := range got {
				if strings.HasPrefix(p, "/etc") {
					t.Fatalf("golemConfigPaths() contains system path %q", p)
				}
			}
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Fatalf("golemConfigPaths() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPRAndGolemSmallHelpers(t *testing.T) {
	t.Parallel()
	if got := len(golemConfigPaths()); got < 1 {
		t.Fatalf("golemConfigPaths len = %d, want at least 1", got)
	}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	srv.prRefreshing = true
	srv.triggerPRRefresh()
	if !srv.prRefreshing {
		t.Fatal("expected refresh already in progress to remain true")
	}
}

func TestTriggerPRRefreshErrorPath(t *testing.T) {
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(string, string) (string, error) { return "", errors.New("missing gh") }
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	srv.triggerPRRefresh()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		srv.prCacheMu.RLock()
		refreshing := srv.prRefreshing
		srv.prCacheMu.RUnlock()
		if !refreshing {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("PR refresh did not finish")
}

func TestHandleGolemClustersSuccess(t *testing.T) {
	home := t.TempDir()
	writeGolemConfig(t, home, strings.Join([]string{
		"active-cluster: dev",
		"clusters:",
		"  dev:",
		"    kube-context: ctx-dev",
		"    registries: [reg1]",
		"",
	}, "\n"))
	t.Setenv("HOME", home)
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	rr := serveRecorder(srv, http.MethodGet, "/api/golem/clusters", "")
	requireStatus(t, rr, http.StatusOK)
}

type fakeResizeSession struct {
	cols uint16
	rows uint16
}

func (f *fakeResizeSession) Resize(cols, rows uint16) error {
	f.cols = cols
	f.rows = rows
	return nil
}

func TestHandleWSControl(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		message  wsMessage
		wantCols uint16
		wantRows uint16
	}{
		{name: "valid resize", message: wsMessage{Type: "resize", Data: json.RawMessage(`{"cols":120,"rows":40}`)}, wantCols: 120, wantRows: 40},
		{name: "zero resize ignored", message: wsMessage{Type: "resize", Data: json.RawMessage(`{"cols":0,"rows":40}`)}},
		{name: "invalid json ignored", message: wsMessage{Type: "resize", Data: json.RawMessage(`{`)}},
		{name: "unknown ignored", message: wsMessage{Type: "noop", Data: json.RawMessage(`{}`)}},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sess := &fakeResizeSession{}
			handleWSControl(sess, &tt.message)
			if sess.cols != tt.wantCols || sess.rows != tt.wantRows {
				t.Fatalf("resize = %dx%d, want %dx%d", sess.cols, sess.rows, tt.wantCols, tt.wantRows)
			}
		})
	}
}

type fakeTerminalSession struct {
	writes [][]byte
	fakeResizeSession
}

func (f *fakeTerminalSession) Write(p []byte) (int, error) {
	f.writes = append(f.writes, append([]byte(nil), p...))
	return len(p), nil
}

func TestWSToptyBinaryAndText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer func() { _ = conn.Close() }()
		sess := &fakeTerminalSession{}
		(&Server{}).wsTopty(sess, conn)
		if len(sess.writes) != 1 || !bytes.Equal(sess.writes[0], []byte("input")) {
			t.Errorf("writes = %q, want input", sess.writes)
		}
		if sess.cols != 90 || sess.rows != 30 {
			t.Errorf("resize = %dx%d, want 90x30", sess.cols, sess.rows)
		}
	}))
	defer server.Close()

	url := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if testErr := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"resize","data":{"cols":90,"rows":30}}`)); testErr != nil {
		t.Fatalf("write text: %v", testErr)
	}
	if testErr := conn.WriteMessage(websocket.BinaryMessage, []byte("input")); testErr != nil {
		t.Fatalf("write binary: %v", testErr)
	}
	_ = conn.Close()
}

func TestComputeDeployDriftIgnoresMissingAndPlaceholder(t *testing.T) {
	t.Parallel()
	drifts := computeDeployDrift([]helmRelease{{Chart: "missing-1.0.0"}, {Chart: "app-latest"}, {Chart: "app-1.0.0"}}, map[string]cluster.ChartMapping{
		"app": {ChartName: "app", RepoName: "repo", ChartVersion: "0.0.0"},
	})
	if len(drifts) != 0 {
		t.Fatalf("drifts = %d, want 0", len(drifts))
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

func (n nonFlushingResponseWriter) Header() http.Header         { return n.header }
func (n nonFlushingResponseWriter) Write(b []byte) (int, error) { return len(b), nil }
func (n nonFlushingResponseWriter) WriteHeader(statusCode int)  { n.code = statusCode }

func chiRouteContext(req *http.Request, key, value string) context.Context {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
}

func TestRuneHandlersCoverageSI7(t *testing.T) {
	srv := &Server{runeManager: plugin.NewManager(t.TempDir())}

	t.Run("list returns empty set", func(t *testing.T) {
		req := newLocalRequest(http.MethodGet, "/api/runes", nil)
		rr := httptest.NewRecorder()
		srv.handleListRunes(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("list status = %d, want 200", rr.Code)
		}
		var body map[string]any
		if json.Unmarshal(rr.Body.Bytes(), &body) != nil {
			t.Fatalf("list body not JSON: %s", rr.Body.String())
		}
		if _, ok := body["runes"]; !ok {
			t.Errorf("list body missing 'runes' key: %s", rr.Body.String())
		}
	})

	t.Run("get unknown rune is 404", func(t *testing.T) {
		req := newLocalRequest(http.MethodGet, "/api/runes/ghost", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleGetRune(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("get status = %d, want 404", rr.Code)
		}
	})

	t.Run("enable unknown rune errors", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/runes/ghost/enable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleEnableRune(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("enable status = %d, want 500", rr.Code)
		}
	})

	t.Run("disable locked rune is forbidden", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/runes/golem/disable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "golem"))
		rr := httptest.NewRecorder()
		srv.handleDisableRune(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("disable-locked status = %d, want 403", rr.Code)
		}
	})

	t.Run("disable unknown rune errors", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/runes/ghost/disable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleDisableRune(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("disable-unknown status = %d, want 500", rr.Code)
		}
	})
}

func TestAspectHandlersCoverageSI7(t *testing.T) {
	srv := &Server{aspectManager: plugin.NewAspectManager(t.TempDir())}

	t.Run("list returns empty set", func(t *testing.T) {
		req := newLocalRequest(http.MethodGet, "/api/aspects", nil)
		rr := httptest.NewRecorder()
		srv.handleListAspects(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("list status = %d, want 200", rr.Code)
		}
		if !strings.Contains(rr.Body.String(), "aspects") {
			t.Errorf("list body missing 'aspects' key: %s", rr.Body.String())
		}
	})

	t.Run("get unknown aspect is 404", func(t *testing.T) {
		req := newLocalRequest(http.MethodGet, "/api/aspects/ghost", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleGetAspect(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("get status = %d, want 404", rr.Code)
		}
	})

	t.Run("enable unknown aspect errors", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/aspects/ghost/enable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleEnableAspect(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("enable status = %d, want 500", rr.Code)
		}
	})

	t.Run("disable locked aspect is forbidden", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/aspects/pull-requests/disable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "pull-requests"))
		rr := httptest.NewRecorder()
		srv.handleDisableAspect(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("disable-locked status = %d, want 403", rr.Code)
		}
	})

	t.Run("disable unknown aspect errors", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/aspects/ghost/disable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleDisableAspect(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("disable-unknown status = %d, want 500", rr.Code)
		}
	})
}

func TestRemoveCantripHandlerCoverageSI7(t *testing.T) {
	t.Run("not found when name absent from non-nil map", func(t *testing.T) {
		srv := &Server{cfg: &config.Config{Cantrips: map[string]config.Cantrip{}}}
		req := newLocalRequest(http.MethodDelete, "/api/cantrips/ghost-absent-xyz", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost-absent-xyz"))
		rr := httptest.NewRecorder()
		srv.handleRemoveCantrip(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("remove-absent status = %d, want 404", rr.Code)
		}
		if !strings.Contains(rr.Body.String(), "not") && rr.Body.Len() == 0 {
			t.Errorf("expected error body, got empty")
		}
	})

	t.Run("forbidden when removing a core cantrip", func(t *testing.T) {
		var coreName string
		for name, c := range cantrip.CoreCantrips() {
			if c.Core {
				coreName = name
				break
			}
		}
		if coreName == "" {
			t.Skip("no core cantrips embedded; nothing to assert")
		}
		srv := &Server{cfg: &config.Config{Cantrips: map[string]config.Cantrip{}}}
		req := newLocalRequest(http.MethodDelete, "/api/cantrips/"+coreName, nil)
		req = req.WithContext(chiRouteContext(req, "name", coreName))
		rr := httptest.NewRecorder()
		srv.handleRemoveCantrip(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("remove-core status = %d, want 403", rr.Code)
		}
	})
}

func TestRuneGetSuccessCoverageSI7(t *testing.T) {
	dir := t.TempDir()
	runeDir := filepath.Join(dir, "demo-rune")
	if os.MkdirAll(runeDir, 0o755) != nil {
		t.Fatal("mkdir rune dir")
	}
	manifest := &plugin.PluginManifest{
		APIVersion:       plugin.SupportedAPIVersion,
		Name:             "demo-rune",
		Version:          "1.0.0",
		ShortDescription: "demo rune",
		LongDescription:  "a seeded demo rune",
		Command:          "demo-rune",
		Author:           "Test",
		Examples:         []string{"arc demo-rune"},
	}
	if plugin.WriteManifest(filepath.Join(runeDir, plugin.ManifestFileName), manifest) != nil {
		t.Fatal("write manifest")
	}
	if os.WriteFile(filepath.Join(runeDir, "demo-rune"), []byte("#!/bin/sh\nexit 0\n"), 0o755) != nil {
		t.Fatal("write script")
	}

	srv := &Server{runeManager: plugin.NewManager(dir)}
	req := newLocalRequest(http.MethodGet, "/api/runes/demo-rune", nil)
	req = req.WithContext(chiRouteContext(req, "name", "demo-rune"))
	rr := httptest.NewRecorder()
	srv.handleGetRune(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("get-existing status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "demo-rune") {
		t.Errorf("expected rune name in body: %s", rr.Body.String())
	}
}

func TestGolemStatus(t *testing.T) {
	tests := []struct {
		name string
		out  string
		err  error
		want golemClusterStatus
	}{
		{name: "aligned", out: `{"cluster":"dev","state":"aligned","current_context":"c","expected_context":"c","remedy":""}`,
			want: golemClusterStatus{State: "aligned", CurrentContext: "c", ExpectedContext: "c"}},
		{name: "drifted", out: `{"state":"drifted","current_context":"a","expected_context":"b","remedy":"gol cluster switch dev"}`,
			want: golemClusterStatus{State: "drifted", CurrentContext: "a", ExpectedContext: "b", Remedy: "gol cluster switch dev"}},
		{name: "unknown", out: `{"state":"unknown","expected_context":"b"}`, want: golemClusterStatus{State: "unknown", ExpectedContext: "b"}},
		{name: "not applicable", out: `{"state":"not-applicable"}`, want: golemClusterStatus{State: "not-applicable"}},
		{name: "no active cluster", out: `{"state":"no-active-cluster"}`, want: golemClusterStatus{State: "no-active-cluster"}},
		{name: "run failure", err: errors.New("exec: gol: not found"), want: golemClusterStatus{State: golemStatusUnavailable}},
		{name: "not json", out: "Error: unknown command \"cluster\"", want: golemClusterStatus{State: golemStatusUnavailable}},
		{name: "json without state", out: `{}`, want: golemClusterStatus{State: golemStatusUnavailable}},
	}
	original := golemStatusRunFn
	t.Cleanup(func() { golemStatusRunFn = original })
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			golemStatusRunFn = func(context.Context) ([]byte, error) { return []byte(tt.out), tt.err }
			if got := golemStatus(context.Background()); got != tt.want {
				t.Fatalf("golemStatus() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// stubGolLookPath points the executable lookup at golPath, or reports gol as
// missing when golPath is empty. PATH alone cannot do this: the expanded path
// puts system directories first, so a host-installed gol would run.
func stubGolLookPath(t *testing.T, golPath string) {
	t.Helper()
	original := lookPathFn
	t.Cleanup(func() { lookPathFn = original })
	lookPathFn = func(name, _ string) (string, error) {
		if name != cmdGol || golPath == "" {
			return "", exec.ErrNotFound
		}
		return golPath, nil
	}
}

func TestRunGolemClusterStatus(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires sh, skipping on Windows")
	}
	const driftedJSON = "{\"state\":\"drifted\"}\n"
	const printDrifted = "#!/bin/sh\necho '{\"state\":\"drifted\"}'\n"
	tests := []struct {
		name    string
		script  string
		timeout time.Duration
		want    string
		wantErr error
		failed  bool
	}{
		{name: "json with exit 1 is kept", script: printDrifted + "exit 1\n", want: driftedJSON},
		{name: "exit 0", script: printDrifted, want: driftedJSON},
		{name: "gol missing", wantErr: exec.ErrNotFound, failed: true},
		{name: "no output and failure", script: "#!/bin/sh\necho 'unknown command' >&2\nexit 1\n", failed: true},
		{name: "child holding stdout open", script: printDrifted + "/bin/sleep 3 &\n", want: driftedJSON},
		{name: "timeout discards partial output", script: printDrifted + "/bin/sleep 3\n",
			timeout: 200 * time.Millisecond, wantErr: context.DeadlineExceeded, failed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			golPath := ""
			if tt.script != "" {
				golPath = filepath.Join(t.TempDir(), cmdGol)
				writeFakeTool(t, golPath, tt.script)
			}
			stubGolLookPath(t, golPath)
			ctx := context.Background()
			if tt.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.timeout)
				defer cancel()
			}
			start := time.Now()
			out, err := runGolemClusterStatus(ctx)
			if elapsed := time.Since(start); elapsed >= 3*time.Second {
				t.Fatalf("run took %v, want it cut short", elapsed)
			}
			if (err != nil) != tt.failed {
				t.Fatalf("err = %v, want failure %v", err, tt.failed)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if string(out) != tt.want {
				t.Fatalf("out = %q, want %q", out, tt.want)
			}
		})
	}
}
