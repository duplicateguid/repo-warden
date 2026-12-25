package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-chi/chi/v5"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/security"
)

func TestHandleSwitchToSSHErrorBranches(t *testing.T) {
	repoPath := t.TempDir()
	id := git.PathToID(repoPath)
	tests := []struct {
		name       string
		runnerErr  error
		infoErr    error
		wantStatus int
	}{
		{name: "switch failure", runnerErr: errors.New("remote failed"), wantStatus: http.StatusBadRequest},
		{name: "repo info failure", infoErr: errors.New("info failed"), wantStatus: http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			runner := &adapterRecordingRunner{errs: map[string]error{}}
			if tc.runnerErr != nil {
				runner.errs["remote get-url origin"] = tc.runnerErr
			}
			old := git.DefaultRunner()
			git.SetRunner(runner)
			defer git.SetRunner(old)

			srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}, &mockGit{
				getRepoInfo: func(p string) (*git.RepoInfo, error) {
					if tc.infoErr != nil {
						return nil, tc.infoErr
					}
					return &git.RepoInfo{ID: git.PathToID(p), Name: filepath.Base(p), Path: p}, nil
				},
			}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
			req := newLocalRequest(http.MethodPost, "/api/repos/"+id+"/switch-to-ssh", nil)
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, req)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.wantStatus, w.Body.String())
			}
		})
	}
}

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

func TestHandleRefreshCoversSummaryBranches(t *testing.T) {
	repos := []config.RepoEntry{{Path: t.TempDir()}, {Path: t.TempDir()}, {Path: t.TempDir()}}
	statuses := map[string]*git.SyncResult{
		repos[0].Path: {Status: git.SyncStatusSkipped, Detail: "skipped"},
		repos[1].Path: {Status: git.SyncStatusFailed, Detail: "failed"},
	}
	srv := NewWithDeps(&config.Config{Repos: repos}, &mockGit{
		syncRepo: func(p string) (*git.SyncResult, error) {
			if p == repos[2].Path {
				return nil, errors.New("sync failed")
			}
			return statuses[p], nil
		},
	}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	for _, repo := range repos {
		if err := srv.securityStore.Save(&security.ScanResult{RepoID: git.PathToID(repo.Path), RepoPath: repo.Path, Status: security.StatusComplete, ScannedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}

	// handleRefresh spawns detectEcosystemsAsync, which walks the repo dirs in a
	// background goroutine. Wait for its completion event before the test returns
	// so t.TempDir() cleanup doesn't race the concurrent directory walk.
	bus := notification.NewEventBus()
	srv.SetEventBus(bus)
	done := make(chan struct{})
	var once sync.Once
	unsub := bus.Subscribe(notification.SubscribeFilter{EventTypes: []notification.EventType{notification.EventEcosystemComplete}},
		func(notification.Event) { once.Do(func() { close(done) }) })
	defer unsub()

	req := newLocalRequest(http.MethodPost, "/api/refresh", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", w.Code, http.StatusOK, w.Body.String())
	}
	var body []map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != len(repos) {
		t.Fatalf("response entries = %d, want %d", len(body), len(repos))
	}

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for ecosystem detection to complete")
	}
}

func TestServeIndexWithTokenBranches(t *testing.T) {
	old := frontendFS
	defer func() { frontendFS = old }()
	tests := []struct {
		name  string
		fsys  fs.FS
		token string
		want  int
		text  string
	}{
		{name: "missing index", fsys: fstest.MapFS{}, want: http.StatusInternalServerError, text: "index.html not found"},
		{name: "injects token", fsys: fstest.MapFS{"index.html": {Data: []byte("<html><head></head><body></body></html>")}}, token: "tok", want: http.StatusOK, text: `arc-auth-token`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			frontendFS = tc.fsys
			srv := &Server{authToken: tc.token}
			w := httptest.NewRecorder()
			srv.serveIndexWithToken(w)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
			if !strings.Contains(w.Body.String(), tc.text) {
				t.Fatalf("body = %q, want %q", w.Body.String(), tc.text)
			}
			if got := w.Header().Get(headerCacheControl); tc.want == http.StatusOK && got != cacheControlNoStore {
				t.Fatalf("Cache-Control = %q, want %q", got, cacheControlNoStore)
			}
		})
	}
}

func TestFindActiveZellijSessionExtraBranches(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires sh, skipping on Windows")
	}

	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "command error returns empty", want: ""},
		{name: "skips exited sessions", content: "old EXITED\nlive\n", want: "live"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "zellij")
			if tc.content != "" {
				if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s' '"+tc.content+"'\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if got := findActiveZellijSession(path, os.Environ()); got != tc.want {
				t.Fatalf("findActiveZellijSession() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHandleGolemClustersReducedShape(t *testing.T) {
	cfg := "active-cluster: prod\nclusters:\n  prod:\n    kube-context: prod-ctx\n    master-ip: 10.0.0.1\n    type: vanilla\n    managed-cluster: true\n    registries: [reg.local]\n  alpha:\n    kube-context: alpha-ctx\n"
	writeGolemConfig(t, t.TempDir(), cfg)

	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	req := newLocalRequest(http.MethodGet, "/api/golem/clusters", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", w.Code, http.StatusOK, w.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	clusters := got["clusters"].([]any)
	if len(clusters) != 2 || clusters[0].(map[string]any)["name"] != "alpha" {
		t.Fatalf("clusters not sorted by name: %v", clusters)
	}
	prod := clusters[1].(map[string]any)
	wantKeys := map[string]bool{"name": true, "kubeContext": true, "registries": true}
	for k := range prod {
		if !wantKeys[k] {
			t.Fatalf("unexpected cluster key %q in %v", k, prod)
		}
	}
	if got["status"].(map[string]any)["state"] != golemStatusUnavailable {
		t.Fatalf("status = %v, want unavailable", got["status"])
	}
}

func TestHandleGolemClustersStatusAndEmptyRegistries(t *testing.T) {
	writeGolemConfig(t, t.TempDir(), "active-cluster: dev\nclusters:\n  dev:\n    kube-context: ctx-dev\n")
	golemStatusRunFn = func(context.Context) ([]byte, error) {
		return []byte(`{"state":"drifted","current_context":"other","expected_context":"ctx-dev","remedy":"gol cluster switch dev"}`), nil
	}

	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	rr := serveRecorder(srv, http.MethodGet, "/api/golem/clusters", "")
	requireStatus(t, rr, http.StatusOK)

	var got struct {
		Clusters []map[string]json.RawMessage `json:"clusters"`
		Status   map[string]string            `json:"status"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := map[string]string{
		"state":           "drifted",
		"currentContext":  "other",
		"expectedContext": "ctx-dev",
		"remedy":          "gol cluster switch dev",
	}
	if !maps.Equal(got.Status, want) {
		t.Fatalf("status = %v, want %v", got.Status, want)
	}
	if len(got.Clusters) != 1 || string(got.Clusters[0]["registries"]) != "[]" {
		t.Fatalf("clusters = %s, want registries []", rr.Body.String())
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

func TestTerminalPaneSuccessBranch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires sh, skipping on Windows")
	}

	binDir := t.TempDir()
	zellij := writeExecutable(t, binDir, "zellij", "#!/bin/sh\nif [ \"$1\" = list-sessions ]; then printf 'arc\\n'; exit 0; fi\nexit 0\n")
	gh := writeExecutable(t, binDir, "gh", "#!/bin/sh\nexit 0\n")
	oldLookPath := lookPathFn
	lookPathFn = func(name, _ string) (string, error) {
		switch name {
		case "zellij":
			return zellij, nil
		case "gh":
			return gh, nil
		default:
			return "", errors.New("not found")
		}
	}
	defer func() { lookPathFn = oldLookPath }()

	repoPath := t.TempDir()
	id := git.PathToID(repoPath)
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
	gitRunner := &adapterRecordingRunner{errs: map[string]error{}}
	oldRunner := git.DefaultRunner()
	git.SetRunner(gitRunner)
	defer git.SetRunner(oldRunner)

	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "terminal", method: http.MethodPost, path: "/api/repos/" + id + "/terminal"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := newLocalRequest(tc.method, tc.path, strings.NewReader(strings.ReplaceAll(tc.body, `\"`, `"`)))
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, http.StatusOK, w.Body.String())
			}
		})
	}
}

func TestServeFrontendBranches(t *testing.T) {
	old := frontendFS
	defer func() { frontendFS = old }()
	frontendFS = fstest.MapFS{
		"index.html": {Data: []byte("<html><head></head><body>index</body></html>")},
		"app.js":     {Data: []byte("console.log('ok')")},
	}
	srv := &Server{}
	r := chi.NewRouter()
	srv.serveFrontend(r)
	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "asset", path: "/app.js", want: "console.log"},
		{name: "fallback", path: "/missing/route", want: "index"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := newLocalRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
			}
			if !strings.Contains(w.Body.String(), tc.want) {
				t.Fatalf("body = %q, want %q", w.Body.String(), tc.want)
			}
		})
	}
}

func writeExecutable(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// Deep links use path segments that do not correspond to embedded files. The
// SPA fallback must also handle percent-encoded separators without allowing a
// path to escape the embedded filesystem.
func TestServeFrontendServesDeepLinks(t *testing.T) {
	old := frontendFS
	defer func() { frontendFS = old }()
	frontendFS = fstest.MapFS{
		"index.html":    {Data: []byte("<html><head></head><body>index</body></html>")},
		"assets/app.js": {Data: []byte("console.log('ok')")},
	}
	srv := &Server{}
	r := chi.NewRouter()
	srv.serveFrontend(r)

	tests := []struct {
		name string
		path string
	}{
		{name: "repository root", path: "/repos/example"},
		{name: "repository tab", path: "/repos/example/security"},
		{name: "settings", path: "/settings"},
		// The decoded path escapes the embedded
		// tree, so it must fall through to index.html rather than read a file.
		//
		// The target is the JS asset, deliberately, not index.html. Traversing to
		// index.html proves nothing — a successful escape and a correct SPA
		// fallback both return that same file, so the assertions below would pass
		// either way and the case could never fail. Escaping to app.js instead
		// returns JavaScript, which fails both the body and the content-type
		// assertion, so the case can only pass because the escape was refused.
		{name: "a traversal attempt", path: "/repos/example/..%2F..%2Fassets%2Fapp.js"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := newLocalRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
			}
			if !strings.Contains(w.Body.String(), "index") {
				t.Fatalf("body = %q, want the SPA index", w.Body.String())
			}
			if ct := w.Header().Get(headerContentType); !strings.HasPrefix(ct, "text/html") {
				t.Fatalf("content type = %q, want text/html", ct)
			}
		})
	}

	// Proves the traversal case above is not vacuous. The escape target has to
	// be a file that, if the lookup DID escape, would fail the assertions in the
	// loop — otherwise the case passes whether or not the escape was refused,
	// which is what it did when it traversed to index.html. Serving the asset
	// directly shows it exists and answers with JavaScript, not the SPA index.
	t.Run("the traversal target is a real, different file", func(t *testing.T) {
		req := newLocalRequest(http.MethodGet, "/assets/app.js", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		if body := w.Body.String(); !strings.Contains(body, "console.log") {
			t.Fatalf("body = %q, want the asset served directly", body)
		}
		if strings.Contains(w.Body.String(), "index") {
			t.Fatal("the escape target is indistinguishable from the SPA index")
		}
	})
}
