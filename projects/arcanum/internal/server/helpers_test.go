package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

// --------------- mocks ---------------

type mockGit struct {
	getRepoInfo      func(string) (*git.RepoInfo, error)
	fetch            func(string) error
	pull             func(string) error
	amendAndPush     func(string, string, bool) error
	getLastCommitMsg func(string) (string, error)
	syncRepo         func(string) (*git.SyncResult, error)
	listWorktrees    func(string) ([]git.WorktreeInfo, error)
	removeWorktree   func(string, string, bool) error
}

func (m *mockGit) GetRepoInfo(_ context.Context, p string) (*git.RepoInfo, error) {
	return m.getRepoInfo(p)
}

func (m *mockGit) Fetch(_ context.Context, p string) error { return m.fetch(p) }

func (m *mockGit) Pull(_ context.Context, p string) error { return m.pull(p) }

func (m *mockGit) AmendAndPush(_ context.Context, p string, msg string, push bool) error {
	if m.amendAndPush != nil {
		return m.amendAndPush(p, msg, push)
	}
	return nil
}

func (m *mockGit) GetLastCommitMessage(_ context.Context, p string) (string, error) {
	if m.getLastCommitMsg != nil {
		return m.getLastCommitMsg(p)
	}
	return "last commit", nil
}

func (m *mockGit) SyncRepo(_ context.Context, p string, _ ...git.SyncOption) (*git.SyncResult, error) {
	if m.syncRepo != nil {
		return m.syncRepo(p)
	}
	return &git.SyncResult{Status: "synced", Detail: "ok"}, nil
}

func (m *mockGit) ListWorktrees(_ context.Context, p string) ([]git.WorktreeInfo, error) {
	if m.listWorktrees != nil {
		return m.listWorktrees(p)
	}
	return nil, nil
}

// WorktreePaths are the paths of what listWorktrees returns.
func (m *mockGit) WorktreePaths(ctx context.Context, p string) ([]string, error) {
	worktrees, err := m.ListWorktrees(ctx, p)
	paths := make([]string, len(worktrees))
	for i, wt := range worktrees {
		paths[i] = wt.Path
	}
	return paths, err
}

func (m *mockGit) RemoveWorktree(_ context.Context, p, wt string, force bool) error {
	if m.removeWorktree != nil {
		return m.removeWorktree(p, wt, force)
	}
	return nil
}

type mockScanner struct {
	scan func(string) ([]string, error)
}

func (m *mockScanner) Scan(root string) ([]string, error) { return m.scan(root) }

// fakeGitHubRunner gives every path a GitHub origin remote.
type fakeGitHubRunner struct{}

func (f *fakeGitHubRunner) Run(_ context.Context, _ string, args ...string) (string, error) {
	// remote get-url origin → return a github URL
	if len(args) >= 3 && args[0] == "remote" && args[1] == "get-url" {
		return "https://github.com/test/repo.git", nil
	}
	return "", fmt.Errorf("not mocked: %v", args)
}

// --------------- helpers ---------------

func newTestServer(cfg *config.Config, g *mockGit, sc *mockScanner, saver ConfigSaver) *httptest.Server {
	if saver == nil {
		saver = func(*config.Config) error { return nil }
	}
	srv := NewWithDeps(cfg, g, sc, saver)
	return httptest.NewServer(srv.Handler())
}

func decodeJSON(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("failed to decode JSON: %v", err)
	}
}

// mockRunner implements git.Runner for testing endpoints that use git.DefaultRunner().
type mockRunner struct {
	run func(repoPath string, args ...string) (string, error)
}

func (m *mockRunner) Run(_ context.Context, repoPath string, args ...string) (string, error) {
	return m.run(repoPath, args...)
}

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

func writeFakeTool(t *testing.T, path, content string) {
	t.Helper()
	if testErr := os.WriteFile(path, []byte(content), 0o755); testErr != nil {
		t.Fatalf("write fake tool %s: %v", path, testErr)
	}
}

func chiRouteContext(req *http.Request, key, value string) context.Context {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
}

func writeExecutable(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
