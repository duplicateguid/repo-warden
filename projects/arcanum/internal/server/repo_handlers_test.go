package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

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
	if repos[0].RemoteProtocol != git.ProtocolUnknown {
		t.Errorf("want remote protocol 'unknown', got %q", repos[0].RemoteProtocol)
	}
}

// TestHandleListReposUnreadable has a repository that is there but that git did
// not answer for. Showing it as clean would be a guess.
func TestHandleListReposUnreadable(t *testing.T) {
	const reason = "git status: stopped after 30s"
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: t.TempDir()}}}
	g := &mockGit{getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, errors.New(reason) }}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/repos")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var repos []git.RepoInfo
	decodeJSON(t, resp, &repos)
	if len(repos) != 1 || repos[0].Status != git.StatusUnreadable || repos[0].Error != reason {
		t.Fatalf("repos = %+v, want one that is unreadable, with the reason", repos)
	}
	if repos[0].RemoteProtocol != git.ProtocolUnknown {
		t.Errorf("want remote protocol 'unknown', got %q", repos[0].RemoteProtocol)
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
