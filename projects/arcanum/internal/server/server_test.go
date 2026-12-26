package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"udit.ca/arcanum/internal/auth"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/refresh"
	"udit.ca/arcanum/internal/scheduler"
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
	pruneWorktrees   func(string) error
}

func (m *mockGit) GetRepoInfo(p string) (*git.RepoInfo, error) { return m.getRepoInfo(p) }
func (m *mockGit) Fetch(p string) error                        { return m.fetch(p) }
func (m *mockGit) Pull(p string) error                         { return m.pull(p) }
func (m *mockGit) AmendAndPush(p string, msg string, push bool) error {
	if m.amendAndPush != nil {
		return m.amendAndPush(p, msg, push)
	}
	return nil
}
func (m *mockGit) GetLastCommitMessage(p string) (string, error) {
	if m.getLastCommitMsg != nil {
		return m.getLastCommitMsg(p)
	}
	return "last commit", nil
}
func (m *mockGit) SyncRepo(p string) (*git.SyncResult, error) {
	if m.syncRepo != nil {
		return m.syncRepo(p)
	}
	return &git.SyncResult{Status: "synced", Detail: "ok"}, nil
}
func (m *mockGit) ListWorktrees(p string) ([]git.WorktreeInfo, error) {
	if m.listWorktrees != nil {
		return m.listWorktrees(p)
	}
	return nil, nil
}
func (m *mockGit) RemoveWorktree(p, wt string, force bool) error {
	if m.removeWorktree != nil {
		return m.removeWorktree(p, wt, force)
	}
	return nil
}
func (m *mockGit) PruneStaleWorktrees(p string) error {
	if m.pruneWorktrees != nil {
		return m.pruneWorktrees(p)
	}
	return nil
}

type mockScanner struct {
	scan func(string) ([]string, error)
}

func (m *mockScanner) Scan(root string) ([]string, error) { return m.scan(root) }

// fakeGitHubRunner makes IsGitHubRemote return true for any path.
type fakeGitHubRunner struct{}

func (f *fakeGitHubRunner) Run(_ string, args ...string) (string, error) {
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

// --------------- tests ---------------

func TestHandleListRepos_Success(t *testing.T) {
	cfg := &config.Config{
		Repos: []config.RepoEntry{{Path: "/home/user/repo-a"}, {Path: "/home/user/repo-b"}},
	}
	g := &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{
				ID:     git.PathToID(p),
				Name:   "repo",
				Path:   p,
				Branch: "main",
				Status: git.StatusClean,
			}, nil
		},
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/repos")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var repos []git.RepoInfo
	decodeJSON(t, resp, &repos)
	if len(repos) != 2 {
		t.Fatalf("want 2 repos, got %d", len(repos))
	}
}

func TestHandleListRepos_GitError_FallsBack(t *testing.T) {
	fakePath := "/nonexistent/path/to/repo"
	cfg := &config.Config{
		Repos: []config.RepoEntry{{Path: fakePath}},
	}
	g := &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) {
			return nil, errors.New("git error")
		},
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/repos")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var repos []git.RepoInfo
	decodeJSON(t, resp, &repos)
	if len(repos) != 1 {
		t.Fatalf("want 1 repo, got %d", len(repos))
	}
	if repos[0].Status != git.StatusMissing {
		t.Fatalf("want status 'missing', got %q", repos[0].Status)
	}
	if repos[0].Branch != "unknown" {
		t.Fatalf("want branch 'unknown', got %q", repos[0].Branch)
	}
}

func TestHandleRepoStatus_Success(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	g := &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{
				ID:     git.PathToID(p),
				Name:   "my-project",
				Path:   p,
				Branch: "main",
				Status: git.StatusClean,
				Ahead:  1,
				Behind: 2,
			}, nil
		},
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/repos/" + id + "/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var info git.RepoInfo
	decodeJSON(t, resp, &info)
	if info.Branch != "main" {
		t.Fatalf("want branch 'main', got %q", info.Branch)
	}
	if info.Ahead != 1 || info.Behind != 2 {
		t.Fatalf("want ahead=1 behind=2, got ahead=%d behind=%d", info.Ahead, info.Behind)
	}
}

func TestHandleRepoStatus_NotFound(t *testing.T) {
	cfg := &config.Config{Repos: []config.RepoEntry{}}
	g := &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) {
			return nil, errors.New("should not be called")
		},
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/repos/nonexistent/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("want 404, got %d", resp.StatusCode)
	}

	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != errRepoNotFound {
		t.Fatalf("want error %q, got %q", errRepoNotFound, body[jsonKeyError])
	}
}

func TestHandleRepoStatus_GitError(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	g := &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) {
			return nil, errors.New("git exploded")
		},
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/repos/" + id + "/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}

	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != "git exploded" {
		t.Fatalf("want error 'git exploded', got %q", body[jsonKeyError])
	}
}

func TestHandleRepoPull_Success(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	g := &mockGit{
		pull: func(string) error { return nil },
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{
				ID:     git.PathToID(p),
				Name:   "my-project",
				Path:   p,
				Branch: "main",
				Status: git.StatusClean,
			}, nil
		},
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/repos/"+id+"/pull", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var info git.RepoInfo
	decodeJSON(t, resp, &info)
	if info.Name != "my-project" {
		t.Fatalf("want name 'my-project', got %q", info.Name)
	}
}

func TestHandleRepoPull_NotFound(t *testing.T) {
	cfg := &config.Config{Repos: []config.RepoEntry{}}
	g := &mockGit{
		pull:        func(string) error { return nil },
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/repos/nonexistent/pull", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("want 404, got %d", resp.StatusCode)
	}
}

func TestHandleRepoPull_PullError(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	g := &mockGit{
		pull: func(string) error { return errors.New("pull failed") },
		getRepoInfo: func(string) (*git.RepoInfo, error) {
			return nil, errors.New("should not be called")
		},
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/repos/"+id+"/pull", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}

	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != "pull failed" {
		t.Fatalf("want error 'pull failed', got %q", body[jsonKeyError])
	}
}

func TestHandleRepoFetch_Success(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	g := &mockGit{
		fetch: func(string) error { return nil },
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{
				ID:     git.PathToID(p),
				Name:   "my-project",
				Path:   p,
				Branch: "main",
				Status: git.StatusBehind,
				Behind: 3,
			}, nil
		},
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/repos/"+id+"/fetch", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var info git.RepoInfo
	decodeJSON(t, resp, &info)
	if info.Name != "my-project" {
		t.Fatalf("want name 'my-project', got %q", info.Name)
	}
	if info.Behind != 3 {
		t.Fatalf("want behind=3, got %d", info.Behind)
	}
}

func TestHandleRepoFetch_NotFound(t *testing.T) {
	cfg := &config.Config{Repos: []config.RepoEntry{}}
	g := &mockGit{
		fetch:       func(string) error { return nil },
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/repos/nonexistent/fetch", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("want 404, got %d", resp.StatusCode)
	}
}

func TestHandleRepoFetch_FetchError(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	g := &mockGit{
		fetch: func(string) error { return errors.New("fetch failed") },
		getRepoInfo: func(string) (*git.RepoInfo, error) {
			return nil, errors.New("should not be called")
		},
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/repos/"+id+"/fetch", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}

	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != "fetch failed" {
		t.Fatalf("want error 'fetch failed', got %q", body[jsonKeyError])
	}
}

func TestHandleScan_WithPath(t *testing.T) {
	cfg := &config.Config{ScanRoots: []string{}}
	sc := &mockScanner{
		scan: func(root string) ([]string, error) {
			return []string{"/some/dir/repo1", "/some/dir/repo2"}, nil
		},
	}
	g := &mockGit{}
	ts := newTestServer(cfg, g, sc, nil)
	defer ts.Close()

	body := scanBody(t, t.TempDir())
	resp, err := http.Post(ts.URL+"/api/scan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var result map[string]any
	decodeJSON(t, resp, &result)
	if int(result["found"].(float64)) != 2 {
		t.Fatalf("want found=2, got %v", result["found"])
	}
	if int(result["added"].(float64)) != 2 {
		t.Fatalf("want added=2, got %v", result["added"])
	}
}

func TestHandleScan_AllRoots(t *testing.T) {
	cfg := &config.Config{ScanRoots: []string{"/root1"}}
	sc := &mockScanner{
		scan: func(root string) ([]string, error) {
			return []string{"/root1/repo-a"}, nil
		},
	}
	g := &mockGit{}
	ts := newTestServer(cfg, g, sc, nil)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/scan", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var result map[string]any
	decodeJSON(t, resp, &result)
	if int(result["found"].(float64)) != 1 {
		t.Fatalf("want found=1, got %v", result["found"])
	}
}

func TestHandleScan_NoRoots(t *testing.T) {
	cfg := &config.Config{ScanRoots: []string{}}
	sc := &mockScanner{}
	g := &mockGit{}
	ts := newTestServer(cfg, g, sc, nil)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/scan", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", resp.StatusCode)
	}

	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != errNoScanRoots {
		t.Fatalf("want error %q, got %q", errNoScanRoots, body[jsonKeyError])
	}
}

func TestHandleScan_ScanError(t *testing.T) {
	cfg := &config.Config{ScanRoots: []string{}}
	sc := &mockScanner{
		scan: func(string) ([]string, error) {
			return nil, errors.New("scan boom")
		},
	}
	g := &mockGit{}
	ts := newTestServer(cfg, g, sc, nil)
	defer ts.Close()

	body := scanBody(t, t.TempDir())
	resp, err := http.Post(ts.URL+"/api/scan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}

	var result map[string]string
	decodeJSON(t, resp, &result)
	if result[jsonKeyError] != "scan boom" {
		t.Fatalf("want error 'scan boom', got %q", result[jsonKeyError])
	}
}

func TestHandleScan_SaveError(t *testing.T) {
	cfg := &config.Config{ScanRoots: []string{}}
	sc := &mockScanner{
		scan: func(string) ([]string, error) {
			return []string{"/some/dir/repo1"}, nil
		},
	}
	saver := func(*config.Config) error { return errors.New("disk full") }
	g := &mockGit{}
	ts := newTestServer(cfg, g, sc, saver)
	defer ts.Close()

	body := scanBody(t, t.TempDir())
	resp, err := http.Post(ts.URL+"/api/scan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}

	var result map[string]string
	decodeJSON(t, resp, &result)
	if result[jsonKeyError] != errSaveFailed {
		t.Fatalf("want error %q, got %q", errSaveFailed, result[jsonKeyError])
	}
}

func TestHandleGetConfig(t *testing.T) {
	cfg := &config.Config{
		ServerPort:  8420,
		ScanRoots:   []string{"/root1"},
		Repos:       []config.RepoEntry{{Path: "/repo/a"}},
		PinnedRepos: []string{"/repo/a"},
	}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var result map[string]any
	decodeJSON(t, resp, &result)

	if int(result["server_port"].(float64)) != 8420 {
		t.Fatalf("want server_port 8420, got %v", result["server_port"])
	}
	roots := result["scan_roots"].([]any)
	if len(roots) != 1 || roots[0].(string) != "/root1" {
		t.Fatalf("unexpected scan_roots: %v", roots)
	}
	pinned := result["pinned_repos"].([]any)
	if len(pinned) != 1 || pinned[0].(string) != "/repo/a" {
		t.Fatalf("unexpected pinned_repos: %v", pinned)
	}
}

func TestHandleUpdateConfig_Success(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	var savedCfg *config.Config
	saver := func(c *config.Config) error {
		savedCfg = c
		return nil
	}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
	defer ts.Close()

	body := `{"server_port": 9999, "pinned_repos": ["a"]}`
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var result map[string]any
	decodeJSON(t, resp, &result)
	if int(result["server_port"].(float64)) != 9999 {
		t.Fatalf("want server_port 9999, got %v", result["server_port"])
	}
	if savedCfg == nil {
		t.Fatal("saver was not called")
	}
	if savedCfg.ServerPort != 9999 {
		t.Fatalf("saved config port = %d, want 9999", savedCfg.ServerPort)
	}
	if len(savedCfg.PinnedRepos) != 1 || savedCfg.PinnedRepos[0] != "a" {
		t.Fatalf("saved pinned_repos = %v, want [a]", savedCfg.PinnedRepos)
	}
}

func TestHandleUpdateConfig_InvalidJSON(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader("{invalid"))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", resp.StatusCode)
	}
}

func TestHandleUpdateConfig_SaveError(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return errors.New("disk full") }
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(`{"server_port":1234}`))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}

	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != errSaveFailed {
		t.Fatalf("want error %q, got %q", errSaveFailed, body[jsonKeyError])
	}
}

func TestCORSMiddleware(t *testing.T) {
	t.Setenv(auth.DevOriginEnv, testDevOrigin)
	cfg := &config.Config{}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
	defer ts.Close()

	viteOrigin := testDevOrigin

	// OPTIONS preflight with allowed origin
	req, _ := http.NewRequest(http.MethodOptions, ts.URL+"/api/repos", nil)
	req.Header.Set("Origin", viteOrigin)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("OPTIONS: want 204, got %d", resp.StatusCode)
	}
	if v := resp.Header.Get("Access-Control-Allow-Origin"); v != viteOrigin {
		t.Fatalf("want ACAO %q, got %q", viteOrigin, v)
	}
	if resp.Header.Get("Access-Control-Allow-Methods") == "" {
		t.Fatal("want ACAM header to be set")
	}

	// Regular GET with allowed origin also has CORS
	req2, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/config", nil)
	req2.Header.Set("Origin", viteOrigin)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()

	if v := resp2.Header.Get("Access-Control-Allow-Origin"); v != viteOrigin {
		t.Fatalf("GET: want ACAO %q, got %q", viteOrigin, v)
	}

	// Request without matching origin should not get CORS headers
	req3, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/config", nil)
	req3.Header.Set("Origin", "http://evil.example.com")
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatal(err)
	}
	resp3.Body.Close()

	if v := resp3.Header.Get("Access-Control-Allow-Origin"); v != "" {
		t.Fatalf("disallowed origin: want empty ACAO, got %q", v)
	}
}

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	writeJSON(w, http.StatusCreated, map[string]string{"key": "value"})

	if w.Code != http.StatusCreated {
		t.Fatalf("want 201, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("want Content-Type application/json, got %q", ct)
	}

	var result map[string]string
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result["key"] != "value" {
		t.Fatalf("want key=value, got %q", result["key"])
	}
}

func TestErrorBody(t *testing.T) {
	got := errorBody("test")
	if got[jsonKeyError] != "test" {
		t.Fatalf("want error=test, got %v", got)
	}
}

func TestFindRepoByID(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	g := &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{
				ID:     git.PathToID(p),
				Name:   "my-project",
				Path:   p,
				Branch: "main",
				Status: git.StatusClean,
			}, nil
		},
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	// ID matches
	resp, err := http.Get(ts.URL + "/api/repos/" + id + "/status")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("match: want 200, got %d", resp.StatusCode)
	}

	// No match
	resp2, err := http.Get(ts.URL + "/api/repos/does-not-exist/status")
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Fatalf("no match: want 404, got %d", resp2.StatusCode)
	}
}

func TestServeFrontend_NoFS(t *testing.T) {
	saved := frontendFS
	frontendFS = nil
	t.Cleanup(func() { frontendFS = saved })

	cfg := &config.Config{}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bodyBytes), "Arcanum Dashboard") {
		t.Fatal("expected fallback HTML containing 'Arcanum Dashboard'")
	}
}

func TestServeFrontend_WithFS(t *testing.T) {
	saved := frontendFS
	frontendFS = fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html><body>Embedded App</body></html>")},
	}
	t.Cleanup(func() { frontendFS = saved })

	cfg := &config.Config{}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bodyBytes), "Embedded App") {
		t.Fatalf("want embedded content, got %q", string(bodyBytes))
	}
}

// --------------- new tests ---------------

func TestHandleRepoAmend(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	baseInfo := &git.RepoInfo{
		ID: id, Name: "my-project", Path: repoPath,
		Branch: "main", Status: git.StatusClean,
	}

	tests := []struct {
		name       string
		id         string
		body       string
		repos      []config.RepoEntry
		amendErr   error
		wantStatus int
		checkBody  func(t *testing.T, body map[string]any)
	}{
		{
			name:       "success_with_push",
			id:         id,
			body:       `{"message":"new msg"}`,
			repos:      []config.RepoEntry{{Path: repoPath}},
			wantStatus: http.StatusOK,
			checkBody: func(t *testing.T, b map[string]any) {
				if b["pushed"] != true {
					t.Fatalf("want pushed=true, got %v", b["pushed"])
				}
				if b["lastCommitMessage"] != "some commit msg" {
					t.Fatalf("want lastCommitMessage='some commit msg', got %v", b["lastCommitMessage"])
				}
			},
		},
		{
			name:       "success_no_push",
			id:         id,
			body:       `{"push":false,"message":"m"}`,
			repos:      []config.RepoEntry{{Path: repoPath}},
			wantStatus: http.StatusOK,
			checkBody: func(t *testing.T, b map[string]any) {
				if b["pushed"] != false {
					t.Fatalf("want pushed=false, got %v", b["pushed"])
				}
			},
		},
		{
			name:       "not_found",
			id:         "nonexistent",
			body:       `{}`,
			repos:      []config.RepoEntry{},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "invalid_json",
			id:         id,
			body:       `{invalid`,
			repos:      []config.RepoEntry{{Path: repoPath}},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "amend_error",
			id:         id,
			body:       `{}`,
			repos:      []config.RepoEntry{{Path: repoPath}},
			amendErr:   errors.New("amend boom"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &mockGit{
				getRepoInfo: func(string) (*git.RepoInfo, error) {
					return baseInfo, nil
				},
				amendAndPush: func(string, string, bool) error {
					return tt.amendErr
				},
				getLastCommitMsg: func(string) (string, error) {
					return "some commit msg", nil
				},
			}
			cfg := &config.Config{Repos: tt.repos}
			ts := newTestServer(cfg, g, &mockScanner{}, nil)
			defer ts.Close()

			resp, err := http.Post(ts.URL+"/api/repos/"+tt.id+"/amend", "application/json", strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("want %d, got %d", tt.wantStatus, resp.StatusCode)
			}
			if tt.checkBody != nil {
				var b map[string]any
				decodeJSON(t, resp, &b)
				tt.checkBody(t, b)
			}
		})
	}
}

func TestHandleRepoLastCommit(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	tests := []struct {
		name       string
		id         string
		repos      []config.RepoEntry
		msg        string
		msgErr     error
		wantStatus int
		wantMsg    string
	}{
		{
			name:       "success",
			id:         id,
			repos:      []config.RepoEntry{{Path: repoPath}},
			msg:        "feat: something",
			wantStatus: http.StatusOK,
			wantMsg:    "feat: something",
		},
		{
			name:       "not_found",
			id:         "nonexistent",
			repos:      []config.RepoEntry{},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "error",
			id:         id,
			repos:      []config.RepoEntry{{Path: repoPath}},
			msgErr:     errors.New("git log boom"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &mockGit{
				getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
				getLastCommitMsg: func(string) (string, error) {
					return tt.msg, tt.msgErr
				},
			}
			cfg := &config.Config{Repos: tt.repos}
			ts := newTestServer(cfg, g, &mockScanner{}, nil)
			defer ts.Close()

			resp, err := http.Get(ts.URL + "/api/repos/" + tt.id + "/last-commit")
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("want %d, got %d", tt.wantStatus, resp.StatusCode)
			}
			if tt.wantMsg != "" {
				var b map[string]string
				decodeJSON(t, resp, &b)
				if b["message"] != tt.wantMsg {
					t.Fatalf("want message=%q, got %q", tt.wantMsg, b["message"])
				}
			}
		})
	}
}

func TestHandleRepoSync(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	baseInfo := &git.RepoInfo{
		ID: id, Name: "my-project", Path: repoPath,
		Branch: "main", Status: git.StatusClean,
	}

	tests := []struct {
		name       string
		id         string
		repos      []config.RepoEntry
		syncResult *git.SyncResult
		syncErr    error
		wantStatus int
		wantField  string
	}{
		{
			name:       "success_synced",
			id:         id,
			repos:      []config.RepoEntry{{Path: repoPath}},
			syncResult: &git.SyncResult{Status: "synced", Detail: "fast-forward"},
			wantStatus: http.StatusOK,
			wantField:  "synced",
		},
		{
			name:       "success_cleaned",
			id:         id,
			repos:      []config.RepoEntry{{Path: repoPath}},
			syncResult: &git.SyncResult{Status: "cleaned", Detail: "reset done"},
			wantStatus: http.StatusOK,
			wantField:  "cleaned",
		},
		{
			name:       "success_skipped",
			id:         id,
			repos:      []config.RepoEntry{{Path: repoPath}},
			syncResult: &git.SyncResult{Status: "skipped", Detail: "already up to date"},
			wantStatus: http.StatusOK,
			wantField:  "skipped",
		},
		{
			name:       "not_found",
			id:         "nonexistent",
			repos:      []config.RepoEntry{},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "sync_error",
			id:         id,
			repos:      []config.RepoEntry{{Path: repoPath}},
			syncErr:    errors.New("sync boom"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &mockGit{
				getRepoInfo: func(string) (*git.RepoInfo, error) {
					return baseInfo, nil
				},
				syncRepo: func(string) (*git.SyncResult, error) {
					return tt.syncResult, tt.syncErr
				},
			}
			cfg := &config.Config{Repos: tt.repos}
			ts := newTestServer(cfg, g, &mockScanner{}, nil)
			defer ts.Close()

			resp, err := http.Post(ts.URL+"/api/repos/"+tt.id+"/sync", "application/json", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("want %d, got %d", tt.wantStatus, resp.StatusCode)
			}
			if tt.wantField != "" {
				var b map[string]any
				decodeJSON(t, resp, &b)
				result := b["result"].(map[string]any)
				if result[jsonKeyStatus] != tt.wantField {
					t.Fatalf("want status=%q, got %q", tt.wantField, result[jsonKeyStatus])
				}
				if b["repo"] == nil {
					t.Fatal("want repo in response")
				}
			}
		})
	}
}

func TestHandleSyncAll(t *testing.T) {
	repoA := "/home/user/repo-a"
	repoB := "/home/user/repo-b"

	tests := []struct {
		name        string
		repos       []config.RepoEntry
		getRepoInfo func(string) (*git.RepoInfo, error)
		syncRepo    func(string) (*git.SyncResult, error)
		wantStatus  int
		wantLen     int
		checkResult func(t *testing.T, results []map[string]any)
	}{
		{
			name:  "all_succeed",
			repos: []config.RepoEntry{{Path: repoA}, {Path: repoB}},
			getRepoInfo: func(p string) (*git.RepoInfo, error) {
				return &git.RepoInfo{
					ID: git.PathToID(p), Name: "repo", Path: p,
					Branch: "main", Status: git.StatusClean,
				}, nil
			},
			syncRepo: func(string) (*git.SyncResult, error) {
				return &git.SyncResult{Status: "synced"}, nil
			},
			wantStatus: http.StatusOK,
			wantLen:    2,
			checkResult: func(t *testing.T, results []map[string]any) {
				for _, r := range results {
					res := r["result"].(map[string]any)
					if res[jsonKeyStatus] != "synced" {
						t.Fatalf("want synced, got %v", res[jsonKeyStatus])
					}
				}
			},
		},
		{
			name:  "mixed_results",
			repos: []config.RepoEntry{{Path: repoA}, {Path: repoB}},
			getRepoInfo: func(p string) (*git.RepoInfo, error) {
				return &git.RepoInfo{
					ID: git.PathToID(p), Name: "repo", Path: p,
					Branch: "main", Status: git.StatusClean,
				}, nil
			},
			syncRepo: func(p string) (*git.SyncResult, error) {
				if p == repoA {
					return &git.SyncResult{Status: "synced"}, nil
				}
				return nil, errors.New("sync failed for b")
			},
			wantStatus: http.StatusOK,
			wantLen:    2,
			checkResult: func(t *testing.T, results []map[string]any) {
				second := results[1]
				if second[jsonKeyError] != "sync failed for b" {
					t.Fatalf("want error on second, got %v", second[jsonKeyError])
				}
			},
		},
		{
			name:  "getRepoInfo_error",
			repos: []config.RepoEntry{{Path: repoA}},
			getRepoInfo: func(string) (*git.RepoInfo, error) {
				return nil, errors.New("info boom")
			},
			syncRepo: func(string) (*git.SyncResult, error) {
				return &git.SyncResult{Status: "synced"}, nil
			},
			wantStatus: http.StatusOK,
			wantLen:    1,
			checkResult: func(t *testing.T, results []map[string]any) {
				if results[0][jsonKeyError] != "info boom" {
					t.Fatalf("want 'info boom', got %v", results[0][jsonKeyError])
				}
			},
		},
		{
			name:       "empty_repos",
			repos:      []config.RepoEntry{},
			wantStatus: http.StatusOK,
			wantLen:    0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &mockGit{
				getRepoInfo: tt.getRepoInfo,
				syncRepo:    tt.syncRepo,
			}
			if g.getRepoInfo == nil {
				g.getRepoInfo = func(string) (*git.RepoInfo, error) { return nil, nil }
			}
			if g.syncRepo == nil {
				g.syncRepo = func(string) (*git.SyncResult, error) { return nil, nil }
			}
			cfg := &config.Config{Repos: tt.repos}
			ts := newTestServer(cfg, g, &mockScanner{}, nil)
			defer ts.Close()

			resp, err := http.Post(ts.URL+"/api/sync", "application/json", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("want %d, got %d", tt.wantStatus, resp.StatusCode)
			}

			var results []map[string]any
			decodeJSON(t, resp, &results)
			if len(results) != tt.wantLen {
				t.Fatalf("want %d results, got %d", tt.wantLen, len(results))
			}
			if tt.checkResult != nil {
				tt.checkResult(t, results)
			}
		})
	}
}

func TestHandleRefreshStatus(t *testing.T) {
	t.Run("no_scheduler", func(t *testing.T) {
		cfg := &config.Config{RefreshInterval: 30}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Get(ts.URL + "/api/refresh-status")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("want 200, got %d", resp.StatusCode)
		}

		var b map[string]any
		decodeJSON(t, resp, &b)
		if b["enabled"] != true {
			t.Fatalf("want enabled=true, got %v", b["enabled"])
		}
		if b["running"] != false {
			t.Fatalf("want running=false, got %v", b["running"])
		}
		if int(b["interval"].(float64)) != 30 {
			t.Fatalf("want interval=30, got %v", b["interval"])
		}
	})

	t.Run("with_scheduler", func(t *testing.T) {
		cfg := &config.Config{RefreshInterval: 60}
		g := &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}
		srv := NewWithDeps(cfg, g, &mockScanner{}, func(*config.Config) error { return nil })
		sched := scheduler.New(git.DefaultRunner(), io.Discard)
		srv.SetScheduler(sched)
		ts := httptest.NewServer(srv.Handler())
		defer ts.Close()

		resp, err := http.Get(ts.URL + "/api/refresh-status")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("want 200, got %d", resp.StatusCode)
		}

		var b map[string]any
		decodeJSON(t, resp, &b)
		if b["enabled"] != true {
			t.Fatalf("want enabled=true, got %v", b["enabled"])
		}
		// Scheduler is not started, so running should be false
		if b["running"] != false {
			t.Fatalf("want running=false, got %v", b["running"])
		}
	})
}

// mockRunner implements git.Runner for testing endpoints that use git.DefaultRunner().
type mockRunner struct {
	run func(repoPath string, args ...string) (string, error)
}

func (m *mockRunner) Run(repoPath string, args ...string) (string, error) {
	return m.run(repoPath, args...)
}

func TestHandleRefresh(t *testing.T) {
	t.Run("no_repos", func(t *testing.T) {
		cfg := &config.Config{Repos: []config.RepoEntry{}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/refresh", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("want 400, got %d", resp.StatusCode)
		}
		var b map[string]string
		decodeJSON(t, resp, &b)
		if b[jsonKeyError] != "no repos tracked" {
			t.Fatalf("want 'no repos tracked', got %q", b[jsonKeyError])
		}
	})

	t.Run("success", func(t *testing.T) {
		cfg := &config.Config{Repos: []config.RepoEntry{{Path: "/home/user/repo-a"}}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
			syncRepo: func(string) (*git.SyncResult, error) {
				return &git.SyncResult{Status: git.SyncStatusSynced, Detail: "fast-forwarded main"}, nil
			},
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/refresh", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("want 200, got %d", resp.StatusCode)
		}
		var results []map[string]any
		decodeJSON(t, resp, &results)
		if len(results) != 1 {
			t.Fatalf("want 1 result, got %d", len(results))
		}
		if results[0]["repoId"] == nil {
			t.Fatal("want repoId in response")
		}
	})
}

func TestHandleRepoRefreshBranches(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	t.Run("success", func(t *testing.T) {
		saved := git.DefaultRunner()
		mr := &mockRunner{
			run: func(repoPath string, args ...string) (string, error) {
				if len(args) > 0 && args[0] == "fetch" {
					return "", nil
				}
				if len(args) > 0 && args[0] == "rev-parse" {
					return "main", nil
				}
				if len(args) > 0 && args[0] == "for-each-ref" {
					return "", nil
				}
				return "", nil
			},
		}
		git.SetRunner(mr)
		t.Cleanup(func() { git.SetRunner(saved) })

		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/"+id+"/refresh-branches", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("want 200, got %d", resp.StatusCode)
		}
		var b map[string]any
		decodeJSON(t, resp, &b)
		if b["path"] != repoPath {
			t.Fatalf("want path=%q, got %v", repoPath, b["path"])
		}
	})

	t.Run("not_found", func(t *testing.T) {
		cfg := &config.Config{Repos: []config.RepoEntry{}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/nonexistent/refresh-branches", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("want 404, got %d", resp.StatusCode)
		}
	})
}

func TestNew(t *testing.T) {
	cfg := &config.Config{ServerPort: 9999}
	srv := New(cfg, nil, "test")
	if srv.Handler() == nil {
		t.Fatal("handler should not be nil")
	}
	// Also test with a custom log writer.
	srv2 := New(cfg, io.Discard, "test")
	if srv2.Handler() == nil {
		t.Fatal("handler should not be nil")
	}
}

func TestLookPathExpanded(t *testing.T) {
	// Create a temp-like dir in the project for a fake executable.
	dir := filepath.Join(os.TempDir(), "arcanum-test-lookpath")
	os.MkdirAll(dir, 0o755)
	fakeBin := filepath.Join(dir, "fakecmd")
	os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755)
	t.Cleanup(func() { os.RemoveAll(dir) })

	tests := []struct {
		name    string
		cmd     string
		pathEnv string
		wantErr bool
	}{
		{"found", "fakecmd", dir, false},
		{"not_found", "nonexistent-xyz", dir, true},
		{"empty_path", "fakecmd", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := lookPathExpandedImpl(tt.cmd, tt.pathEnv)
			if tt.wantErr {
				if err == nil {
					t.Fatal("want error, got nil")
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if p != fakeBin {
					t.Fatalf("want %q, got %q", fakeBin, p)
				}
			}
		})
	}
}

func TestBuildExpandedPath(t *testing.T) {
	p := buildExpandedPath()
	if p == "" {
		t.Fatal("buildExpandedPath returned empty string")
	}
	// Should contain the system PATH.
	sysPath := os.Getenv("PATH")
	if sysPath != "" && !strings.Contains(p, sysPath) {
		t.Fatal("expanded path should contain system PATH")
	}
}

// Entries must be joined with the platform delimiter. Using ":" on Windows
// would both mismatch the OS and collide with the drive letter in every
// absolute path, leaving natively installed tools undiscoverable.
func TestBuildExpandedPathUsesPlatformDelimiter(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	// A HOME-based extra directory is required for a delimiter to appear.
	extra := filepath.Join(home, "bin")
	if err := os.MkdirAll(extra, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join("/usr", "bin"))

	got := buildExpandedPath()
	sep := string(os.PathListSeparator)
	parts := strings.Split(got, sep)

	// The home-based directory leads and the inherited PATH trails, whatever
	// system directories happen to exist on the host in between.
	if len(parts) < 2 || parts[0] != extra {
		t.Fatalf("buildExpandedPath() = %q, want it to start with %q", got, extra)
	}
	if parts[len(parts)-1] != filepath.Join("/usr", "bin") {
		t.Fatalf("buildExpandedPath() = %q, want it to end with the inherited PATH", got)
	}
	for _, p := range parts {
		if p == "" {
			t.Fatalf("buildExpandedPath() = %q, want no empty entries", got)
		}
	}
}

// The home-relative directories must be discovered on Windows too, where HOME
// is normally unset and USERPROFILE carries the home directory. The lookup is
// injected so both the success and failure paths run on every host, including
// the Linux CI where os.UserHomeDir ignores USERPROFILE.
func TestBuildExpandedPathHomeLookup(t *testing.T) {
	home := t.TempDir()
	extra := filepath.Join(home, "bin")
	if err := os.MkdirAll(extra, 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		lookup  func() (string, error)
		homeEnv string
		want    bool
	}{
		{
			name:   "lookup succeeds",
			lookup: func() (string, error) { return home, nil },
			want:   true,
		},
		{
			name:    "lookup fails and HOME is set",
			lookup:  func() (string, error) { return "", errors.New("no home") },
			homeEnv: home,
			want:    true,
		},
		{
			name:   "lookup fails and HOME is empty",
			lookup: func() (string, error) { return "", errors.New("no home") },
			want:   false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", tc.homeEnv)
			original := userHomeDirFn
			userHomeDirFn = tc.lookup
			t.Cleanup(func() { userHomeDirFn = original })

			if got := strings.Contains(buildExpandedPath(), extra); got != tc.want {
				t.Fatalf("buildExpandedPath() contains %q = %v, want %v", extra, got, tc.want)
			}
		})
	}
}

// Windows exposes tools as gh.exe, kubectl.exe and so on. Probing only the
// extensionless name reports every native install as missing.
func TestLookPathExpandedAppliesPathExt(t *testing.T) {
	tests := []struct {
		name    string
		goos    string
		pathext string
		files   []string
		want    string
		wantErr bool
	}{
		{
			name:  "windows finds the exe",
			goos:  "windows",
			files: []string{filepath.Join("dir", "gh.exe")},
			want:  filepath.Join("dir", "gh.EXE"),
		},
		{
			name:    "windows honours a custom PATHEXT",
			goos:    "windows",
			pathext: ".PS1;.CMD",
			files:   []string{filepath.Join("dir", "gh.cmd")},
			want:    filepath.Join("dir", "gh.CMD"),
		},
		{
			name:    "windows tolerates extensions without a dot",
			goos:    "windows",
			pathext: "EXE",
			files:   []string{filepath.Join("dir", "gh.exe")},
			want:    filepath.Join("dir", "gh.EXE"),
		},
		{
			name:  "windows still matches an extensionless file",
			goos:  "windows",
			files: []string{filepath.Join("dir", "gh")},
			want:  filepath.Join("dir", "gh"),
		},
		{
			name:    "windows reports a genuinely missing tool",
			goos:    "windows",
			files:   nil,
			wantErr: true,
		},
		{
			name:    "posix ignores PATHEXT",
			goos:    "linux",
			pathext: ".EXE",
			files:   []string{filepath.Join("dir", "gh.exe")},
			wantErr: true,
		},
		{
			name:  "posix finds the bare name",
			goos:  "linux",
			files: []string{filepath.Join("dir", "gh")},
			want:  filepath.Join("dir", "gh"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			isFile := func(name string) bool {
				// Windows paths are case-insensitive, and PATHEXT is
				// conventionally uppercase while files on disk are not.
				return slices.ContainsFunc(tc.files, func(f string) bool {
					return strings.EqualFold(f, name)
				})
			}
			got, err := lookPathExpanded("gh", "dir", tc.goos, tc.pathext, isFile)
			if (err != nil) != tc.wantErr {
				t.Fatalf("lookPathExpanded() error = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("lookPathExpanded() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBuildCmdEnv(t *testing.T) {
	env := buildCmdEnv("/usr/bin:/usr/local/bin")
	found := false
	for _, e := range env {
		if strings.HasPrefix(e, "PATH=/usr/bin:/usr/local/bin") {
			found = true
		}
	}
	if !found {
		t.Fatal("buildCmdEnv should include the expanded PATH")
	}
}

func TestHandleRepoPR(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	tests := []struct {
		name       string
		id         string
		repos      []config.RepoEntry
		repoInfo   *git.RepoInfo
		infoErr    error
		wantStatus int
	}{
		{
			name:       "not_found",
			id:         "nonexistent",
			repos:      []config.RepoEntry{},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "info_error",
			id:         id,
			repos:      []config.RepoEntry{{Path: repoPath}},
			infoErr:    errors.New("git error"),
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:  "not_github",
			id:    id,
			repos: []config.RepoEntry{{Path: repoPath}},
			repoInfo: &git.RepoInfo{
				ID: id, Name: "my-project", Path: repoPath,
				Branch: "main", Status: git.StatusClean, IsGitHub: false,
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &mockGit{
				getRepoInfo: func(string) (*git.RepoInfo, error) {
					return tt.repoInfo, tt.infoErr
				},
			}
			cfg := &config.Config{Repos: tt.repos}
			ts := newTestServer(cfg, g, &mockScanner{}, nil)
			defer ts.Close()

			resp, err := http.Get(ts.URL + "/api/repos/" + tt.id + "/pr")
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("want %d, got %d", tt.wantStatus, resp.StatusCode)
			}
			if tt.name == "not_github" {
				var b map[string]any
				decodeJSON(t, resp, &b)
				if b["pr"] != nil {
					t.Fatalf("want pr=nil for non-github, got %v", b["pr"])
				}
			}
		})
	}
}

func TestHandleUpdateConfig_TerminalEmulator(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	var savedCfg *config.Config
	saver := func(c *config.Config) error {
		savedCfg = c
		return nil
	}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
	defer ts.Close()

	body := `{"terminal_emulator":"alacritty","refresh_interval":60,"repos":[{"path":"/a"}],"scan_roots":["/b"]}`
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	if savedCfg == nil {
		t.Fatal("saver was not called")
	}
	if savedCfg.TerminalEmulator != "alacritty" {
		t.Fatalf("want terminal_emulator=alacritty, got %q", savedCfg.TerminalEmulator)
	}
	if savedCfg.RefreshInterval != 60 {
		t.Fatalf("want refresh_interval=60, got %d", savedCfg.RefreshInterval)
	}
}

func TestHandleUpdateConfig_ThemePersistence(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420, Theme: config.DefaultTheme}
	var savedCfg *config.Config
	saver := func(c *config.Config) error {
		savedCfg = c
		return nil
	}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
	defer ts.Close()

	body := `{"theme":"synthwave"}`
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	if savedCfg == nil {
		t.Fatal("saver was not called")
	}
	if savedCfg.Theme != "synthwave" {
		t.Fatalf("want theme=synthwave, got %q", savedCfg.Theme)
	}

	// Verify GET returns the updated theme.
	getResp, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()

	var result map[string]any
	decodeJSON(t, getResp, &result)
	if result["theme"] != "synthwave" {
		t.Fatalf("GET config theme = %v, want synthwave", result["theme"])
	}
}

func TestHandleUpdateConfig_AppearancePersistence(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420, Appearance: config.DefaultAppearance()}
	var savedCfg *config.Config
	saver := func(c *config.Config) error {
		savedCfg = c
		return nil
	}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
	defer ts.Close()

	body := `{"appearance":{"ui_font":"inter","ui_font_size":18,"code_font":"fira-code","code_font_size":14,"terminal_font":"cascadia-code","terminal_font_size":15,"sidebar_icon_size":"large","workspace_width":"extra-wide"}}`
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	if savedCfg == nil {
		t.Fatal("saver was not called")
	}
	want := config.AppearanceConfig{
		UIFont:           "inter",
		UIFontSize:       18,
		CodeFont:         "fira-code",
		CodeFontSize:     14,
		TerminalFont:     "cascadia-code",
		TerminalFontSize: 15,
		SidebarIconSize:  "large",
		WorkspaceWidth:   "extra-wide",
		// The request names no skin, so the stored one is kept.
		Skin: config.SkinTarot,
	}
	if savedCfg.Appearance != want {
		t.Fatalf("want appearance=%+v, got %+v", want, savedCfg.Appearance)
	}
}

func TestHandleUpdateConfig_SkinPersistence(t *testing.T) {
	const unlistedSkin = "star-chart-2"
	tests := []struct {
		name string
		body string
		want string
	}{
		{"skin", `{"appearance":{"skin":"tarot"}}`, config.SkinTarot},
		{"skin outranks card style", `{"appearance":{"skin":"tarot","card_style":"ledger"}}`, config.SkinTarot},
		{"older client sends card style", `{"appearance":{"card_style":"tarot"}}`, config.SkinTarot},
		{"neither keeps the stored skin", `{"appearance":{"density":"compact"}}`, config.SkinLedger},
		{"unlisted kept", `{"appearance":{"skin":"` + unlistedSkin + `"}}`, unlistedSkin},
		{"malformed normalised", `{"appearance":{"skin":"Not A Skin"}}`, config.DefaultSkin},
		{"unrelated update", `{"theme":"synthwave"}`, config.SkinLedger},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A config written before skins, whose card_style must not outrank an update.
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte("appearance:\n  card_style: ledger\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.LoadFrom(path)
			if err != nil {
				t.Fatal(err)
			}
			saver := func(c *config.Config) error { return config.SaveTo(c, path) }
			ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
			defer ts.Close()

			req, err := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("want 200, got %d", resp.StatusCode)
			}
			saved, err := config.LoadFrom(path)
			if err != nil {
				t.Fatal(err)
			}
			if saved.Appearance.Skin != tt.want {
				t.Fatalf("want skin=%q, got %q", tt.want, saved.Appearance.Skin)
			}
		})
	}
}

func TestHandleUpdateConfig_PRLayoutPersistence(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"valid a", `{"pr_layout":"a"}`, "a"},
		{"valid b", `{"pr_layout":"b"}`, "b"},
		{"valid c", `{"pr_layout":"c"}`, "c"},
		{"valid current", `{"pr_layout":"current"}`, "current"},
		{"unknown normalised", `{"pr_layout":"bogus"}`, config.DefaultPRLayout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{ServerPort: 8420, PRLayout: config.DefaultPRLayout}
			var savedCfg *config.Config
			saver := func(c *config.Config) error {
				savedCfg = c
				return nil
			}
			ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
			defer ts.Close()

			req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/config", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("want 200, got %d", resp.StatusCode)
			}
			if savedCfg == nil {
				t.Fatal("saver was not called")
			}
			if savedCfg.PRLayout != tt.want {
				t.Fatalf("want pr_layout=%q, got %q", tt.want, savedCfg.PRLayout)
			}

			getResp, err := http.Get(ts.URL + "/api/config")
			if err != nil {
				t.Fatal(err)
			}
			defer getResp.Body.Close()

			var result map[string]any
			decodeJSON(t, getResp, &result)
			if result["pr_layout"] != tt.want {
				t.Fatalf("GET config pr_layout = %v, want %q", result["pr_layout"], tt.want)
			}
		})
	}
}

func TestHandleRefreshStatus_WithLastResult(t *testing.T) {
	cfg := &config.Config{RefreshInterval: 45}
	g := &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
	}
	srv := NewWithDeps(cfg, g, &mockScanner{}, func(*config.Config) error { return nil })
	sched := scheduler.New(git.DefaultRunner(), io.Discard)

	// Simulate a previous refresh result.
	summary := &refresh.Summary{
		TotalRepos: 1,
		FinishedAt: time.Now(),
	}
	sched.SetLastResult(summary)
	srv.SetScheduler(sched)

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/refresh-status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var b map[string]any
	decodeJSON(t, resp, &b)
	if b["lastRefreshed"] == nil {
		t.Fatal("want lastRefreshed to be set")
	}
	if b["lastResult"] == nil {
		t.Fatal("want lastResult to be set")
	}
}

func TestHandleRefresh_WithScheduler(t *testing.T) {
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: "/home/user/repo-a"}}}
	g := &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		syncRepo: func(string) (*git.SyncResult, error) {
			return &git.SyncResult{Status: git.SyncStatusSynced, Detail: "fast-forwarded main"}, nil
		},
	}
	srv := NewWithDeps(cfg, g, &mockScanner{}, func(*config.Config) error { return nil })
	sched := scheduler.New(git.DefaultRunner(), io.Discard)
	srv.SetScheduler(sched)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/refresh", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	// Verify scheduler state was updated.
	if sched.LastResult() == nil {
		t.Fatal("scheduler lastResult should be set after refresh")
	}
}

func TestHandleRepoAmend_EmptyBody(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	g := &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) {
			return &git.RepoInfo{
				ID: id, Name: "my-project", Path: repoPath,
				Branch: "main", Status: git.StatusClean,
			}, nil
		},
		amendAndPush: func(p, msg string, push bool) error {
			if !push {
				return errors.New("push should default to true")
			}
			return nil
		},
		getLastCommitMsg: func(string) (string, error) {
			return "amended", nil
		},
	}
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	// Empty body — push defaults to true.
	resp, err := http.Post(ts.URL+"/api/repos/"+id+"/amend", "application/json", strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var b map[string]any
	decodeJSON(t, resp, &b)
	if b["pushed"] != true {
		t.Fatalf("want pushed=true for empty body, got %v", b["pushed"])
	}
}

func TestHandleRepoTerminal(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	t.Run("not_found", func(t *testing.T) {
		cfg := &config.Config{Repos: []config.RepoEntry{}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/nonexistent/terminal", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("want 404, got %d", resp.StatusCode)
		}
	})

	t.Run("nothing_found", func(t *testing.T) {
		saved := lookPathFn
		lookPathFn = func(name, pathEnv string) (string, error) {
			return "", fmt.Errorf("%s not found", name)
		}
		t.Cleanup(func() { lookPathFn = saved })

		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/"+id+"/terminal", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		// Neither zellij nor terminal emulator found → 500 with terminal error
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("want 500, got %d", resp.StatusCode)
		}
		var b map[string]string
		decodeJSON(t, resp, &b)
		if !strings.Contains(b[jsonKeyError], "not found in PATH") {
			t.Fatalf("want 'not found in PATH' error, got %q", b[jsonKeyError])
		}
	})
}

func TestFindActiveZellijSession(t *testing.T) {
	// With a nonexistent binary, should return empty.
	result := findActiveZellijSession("/nonexistent/zellij", nil)
	if result != "" {
		t.Fatalf("want empty, got %q", result)
	}
}

func TestHandleRepoPR_GitHub(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	t.Run("gh_not_found", func(t *testing.T) {
		saved := lookPathFn
		lookPathFn = func(name, pathEnv string) (string, error) {
			return "", fmt.Errorf("%s not found", name)
		}
		t.Cleanup(func() { lookPathFn = saved })

		g := &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) {
				return &git.RepoInfo{
					ID: id, Name: "my-project", Path: repoPath,
					Branch: "main", Status: git.StatusClean, IsGitHub: true,
				}, nil
			},
		}
		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
		ts := newTestServer(cfg, g, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Get(ts.URL + "/api/repos/" + id + "/pr")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("want 503, got %d", resp.StatusCode)
		}
		var b map[string]string
		decodeJSON(t, resp, &b)
		if b[jsonKeyError] != errGHNotFound {
			t.Fatalf("want %q, got %q", errGHNotFound, b[jsonKeyError])
		}
	})

	t.Run("gh_found_but_fails", func(t *testing.T) {
		// lookPathFn returns a fake path — gh.GetPRForBranch will fail at exec
		// which maps to "no pull requests found" or a gh error.
		saved := lookPathFn
		lookPathFn = func(name, pathEnv string) (string, error) {
			return "/nonexistent/fake-gh", nil
		}
		t.Cleanup(func() { lookPathFn = saved })

		g := &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) {
				return &git.RepoInfo{
					ID: id, Name: "my-project", Path: repoPath,
					Branch: "main", Status: git.StatusClean, IsGitHub: true,
				}, nil
			},
		}
		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
		ts := newTestServer(cfg, g, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Get(ts.URL + "/api/repos/" + id + "/pr")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		// Fake binary fails → handler returns 500
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("want 500, got %d", resp.StatusCode)
		}
	})
}

func TestHandleRepoTerminal_Paths(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	t.Run("zellij_found_no_sessions_terminal_not_found", func(t *testing.T) {
		saved := lookPathFn
		lookPathFn = func(name, pathEnv string) (string, error) {
			if name == "zellij" {
				return "/nonexistent/fake-zellij", nil
			}
			return "", fmt.Errorf("%s not found", name)
		}
		t.Cleanup(func() { lookPathFn = saved })

		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/"+id+"/terminal", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		// fake zellij → no active sessions → fallback to ghostty → not found → 500
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("want 500, got %d", resp.StatusCode)
		}
		var b map[string]string
		decodeJSON(t, resp, &b)
		if !strings.Contains(b[jsonKeyError], "not found in PATH") {
			t.Fatalf("want 'not found in PATH' error, got %q", b[jsonKeyError])
		}
	})

	t.Run("terminal_found_but_fails", func(t *testing.T) {
		saved := lookPathFn
		lookPathFn = func(name, pathEnv string) (string, error) {
			// Return fake paths for both zellij and terminal emulator
			return "/nonexistent/fake-" + name, nil
		}
		t.Cleanup(func() { lookPathFn = saved })

		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/"+id+"/terminal", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		// fake zellij → no sessions → fake ghostty → exec.Start fails → 500
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("want 500, got %d", resp.StatusCode)
		}
	})

	t.Run("zellij_not_found_terminal_standalone", func(t *testing.T) {
		// Create a real executable so exec.Start succeeds.
		tmpDir := t.TempDir()
		fakeTerm := filepath.Join(tmpDir, "ghostty")
		if err := os.WriteFile(fakeTerm, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}

		saved := lookPathFn
		lookPathFn = func(name, pathEnv string) (string, error) {
			if name == "zellij" {
				return "", fmt.Errorf("zellij not found")
			}
			if name == "ghostty" {
				return fakeTerm, nil
			}
			return "", fmt.Errorf("%s not found", name)
		}
		t.Cleanup(func() { lookPathFn = saved })

		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/"+id+"/terminal", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("want 200, got %d", resp.StatusCode)
		}
		var b map[string]string
		decodeJSON(t, resp, &b)
		if b["method"] != "terminal-emulator" {
			t.Fatalf("want method=terminal-emulator, got %q", b["method"])
		}
		if b["terminal"] != "ghostty" {
			t.Fatalf("want terminal=ghostty, got %q", b["terminal"])
		}
	})

	t.Run("zellij_found_no_sessions_terminal_with_zellij", func(t *testing.T) {
		// Create real executables so exec.Start succeeds.
		tmpDir := t.TempDir()
		fakeTerm := filepath.Join(tmpDir, "ghostty")
		if err := os.WriteFile(fakeTerm, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}

		saved := lookPathFn
		lookPathFn = func(name, pathEnv string) (string, error) {
			if name == "zellij" {
				return "/nonexistent/fake-zellij", nil
			}
			if name == "ghostty" {
				return fakeTerm, nil
			}
			return "", fmt.Errorf("%s not found", name)
		}
		t.Cleanup(func() { lookPathFn = saved })

		cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
		ts := newTestServer(cfg, &mockGit{
			getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
		}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Post(ts.URL+"/api/repos/"+id+"/terminal", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("want 200, got %d", resp.StatusCode)
		}
		var b map[string]string
		decodeJSON(t, resp, &b)
		if b["method"] != "terminal-emulator-zellij" {
			t.Fatalf("want method=terminal-emulator-zellij, got %q", b["method"])
		}
		if b["terminal"] != "ghostty" {
			t.Fatalf("want terminal=ghostty, got %q", b["terminal"])
		}
	})
}

func TestBuildCmdEnv_EmptyHome(t *testing.T) {
	saved := os.Getenv("HOME")
	os.Setenv("HOME", "")
	t.Cleanup(func() { os.Setenv("HOME", saved) })

	env := buildCmdEnv("/usr/bin")
	if len(env) == 0 {
		t.Fatal("expected non-empty env")
	}
}

func TestHandleVersion(t *testing.T) {
	cfg := &config.Config{}
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithVersion("1.2.3"))
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/version")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body["version"] != "1.2.3" {
		t.Fatalf("expected version 1.2.3, got %s", body["version"])
	}
}

func TestHandleDeleteRepo(t *testing.T) {
	// Create a real temp directory to act as the repo on disk.
	repoDir := t.TempDir()
	// Place a sentinel file so the dir is non-empty.
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoDir}}}
	var savedCfg *config.Config
	saver := func(c *config.Config) error { savedCfg = c; return nil }

	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, saver)
	defer ts.Close()

	id := git.PathToID(repoDir)
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/repos/"+id, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var body map[string]string
	decodeJSON(t, resp, &body)
	if body["deleted"] != repoDir {
		t.Fatalf("expected deleted=%q, got %q", repoDir, body["deleted"])
	}

	// Directory should be removed from disk.
	if _, err := os.Stat(repoDir); !os.IsNotExist(err) {
		t.Fatalf("expected directory to be removed, but it still exists")
	}

	// Config should no longer contain the repo.
	if savedCfg == nil {
		t.Fatal("expected config to be saved")
	}
	for _, rp := range savedCfg.RepoPaths() {
		if rp == repoDir {
			t.Fatalf("repo %q should have been removed from config", repoDir)
		}
	}
}

func TestHandleDeleteRepo_NotFound(t *testing.T) {
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: "/some/other/repo"}}}
	ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/repos/nonexistent-id", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}

	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != "repository not found" {
		t.Fatalf("expected error=%q, got %q", "repository not found", body[jsonKeyError])
	}
}

func TestHandleListRepos_IncludesEcosystems(t *testing.T) {
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "eco-repo")

	ecoPaths := map[string][]string{
		"go":     {"go.mod", "go.sum"},
		"docker": {"Dockerfile"},
	}
	cfg := &config.Config{
		Repos: []config.RepoEntry{{
			Path:           repoPath,
			Ecosystems:     []string{"go", "docker"},
			EcosystemPaths: ecoPaths,
		}},
	}
	g := &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{
				ID:     git.PathToID(p),
				Name:   filepath.Base(p),
				Path:   p,
				Branch: "main",
				Status: git.StatusClean,
			}, nil
		},
	}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/repos")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var repos []git.RepoInfo
	decodeJSON(t, resp, &repos)
	if len(repos) != 1 {
		t.Fatalf("want 1 repo, got %d", len(repos))
	}

	repo := repos[0]
	if len(repo.Ecosystems) != 2 {
		t.Fatalf("want 2 ecosystems, got %v", repo.Ecosystems)
	}
	if repo.EcosystemPaths == nil {
		t.Fatal("expected ecosystemPaths to be non-nil")
	}
	if goPaths, ok := repo.EcosystemPaths["go"]; !ok || len(goPaths) != 2 {
		t.Fatalf("expected go ecosystem paths [go.mod go.sum], got %v", repo.EcosystemPaths["go"])
	}
	if dockerPaths, ok := repo.EcosystemPaths["docker"]; !ok || len(dockerPaths) != 1 {
		t.Fatalf("expected docker ecosystem paths [Dockerfile], got %v", repo.EcosystemPaths["docker"])
	}
}

// TestHandleListRepos_PreservesOrderUnderConcurrency asserts that the parallel
// fan-out in handleListRepos still returns repos in config order, even when the
// per-repo GetRepoInfo calls complete out of order.
func TestHandleListRepos_PreservesOrderUnderConcurrency(t *testing.T) {
	const n = 32
	repos := make([]config.RepoEntry, n)
	wantIDs := make([]string, n)
	for i := 0; i < n; i++ {
		p := fmt.Sprintf("/home/user/repo-%02d", i)
		repos[i] = config.RepoEntry{Path: p}
		wantIDs[i] = git.PathToID(p)
	}

	g := &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			// Sleep proportional to a hash of the path so completion order is
			// shuffled relative to input order.
			var seed int
			for _, c := range p {
				seed += int(c)
			}
			time.Sleep(time.Duration(seed%5) * time.Millisecond)
			return &git.RepoInfo{
				ID: git.PathToID(p), Name: filepath.Base(p), Path: p,
				Branch: "main", Status: git.StatusClean,
			}, nil
		},
	}
	cfg := &config.Config{Repos: repos}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/repos")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	var got []*git.RepoInfo
	decodeJSON(t, resp, &got)
	if len(got) != n {
		t.Fatalf("want %d repos, got %d", n, len(got))
	}
	for i := range wantIDs {
		if got[i].ID != wantIDs[i] {
			t.Fatalf("index %d out of order: want %s, got %s", i, wantIDs[i], got[i].ID)
		}
	}
}

// encodeURIComponent mirrors the JavaScript function the frontend uses to build
// repository URLs. It escapes a strictly larger set than url.PathEscape:
// "@", "&", "+", ";", "=", "$" and "," are legal in a path segment but escaped
// here, and it is precisely those that yield a non-canonical URL.RawPath.
func encodeURIComponent(s string) string {
	const unreserved = "-_.!~*'()"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if isAlnum || strings.IndexByte(unreserved, c) >= 0 {
			_ = b.WriteByte(c)
			continue
		}
		_, _ = fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

// An endpoint-level guard for the URL round-trip: a repository whose path holds
// a character encodeURIComponent escapes must still route. Without a
// URL-invariant ID the client sends "…foo%40bar…"; because "@" is legal in a
// path segment that escape is non-canonical, so Go keeps it in URL.RawPath,
// chi routes on the escaped form, and findRepoByID compares it against the
// unescaped stored ID and 404s.
func TestRepoEndpointRoutesPathsWithReservedCharacters(t *testing.T) {
	paths := []string{
		`C:\src\foo@bar`,
		`/home/user/a&b+c`,
		`/home/user/x=1;y=2$z,w`,
	}

	for _, repoPath := range paths {
		t.Run(repoPath, func(t *testing.T) {
			id := git.PathToID(repoPath)

			saved := git.DefaultRunner()
			git.SetRunner(&mockRunner{
				run: func(string, ...string) (string, error) { return "", nil },
			})
			t.Cleanup(func() { git.SetRunner(saved) })

			cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
			ts := newTestServer(cfg, &mockGit{
				getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
			}, &mockScanner{}, nil)
			defer ts.Close()

			// The frontend builds the URL with encodeURIComponent, so the test
			// must too: that is exactly the step a non-invariant ID breaks.
			resp, err := http.Post(ts.URL+"/api/repos/"+encodeURIComponent(id)+"/refresh-branches", mimeApplicationJSON, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("POST /api/repos/%s/refresh-branches = %d, want 200", id, resp.StatusCode)
			}
		})
	}
}
