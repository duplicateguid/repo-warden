package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/shellenv"
)

func writeFakeExecutable(t *testing.T, name, script string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHandlePR(t *testing.T) {
	t.Run("list_prs", TestHandleListPRs)
	t.Run("bulk_pr_action", TestHandleBulkPRAction)
	t.Run("bulk_pr_action_success", TestHandleBulkPRAction_Success)
}

func TestHandleListPRs(t *testing.T) {
	t.Run("gh_not_found", func(t *testing.T) {
		lookPathFn = func(name, path string) (string, error) {
			return "", fmt.Errorf("not found")
		}
		defer func() { lookPathFn = shellenv.LookPath }()

		ts := newTestServer(&config.Config{}, &mockGit{}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Get(ts.URL + "/api/prs")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("want %d, got %d", http.StatusServiceUnavailable, resp.StatusCode)
		}

		var body map[string]string
		decodeJSON(t, resp, &body)
		if body[jsonKeyError] != errGHNotFound {
			t.Fatalf("error = %q, want %q", body[jsonKeyError], errGHNotFound)
		}
	})

	t.Run("empty_results", func(t *testing.T) {
		fakeGH := writeFakeExecutable(t, "gh", `#!/bin/sh
echo '{"data":{"search":{"nodes":[]}}}'
`)
		lookPathFn = func(name, path string) (string, error) {
			return fakeGH, nil
		}
		defer func() { lookPathFn = shellenv.LookPath }()

		ts := newTestServer(&config.Config{}, &mockGit{}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Get(ts.URL + "/api/prs")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("want %d, got %d", http.StatusOK, resp.StatusCode)
		}

		var body prListResponse
		decodeJSON(t, resp, &body)
		if len(body.PRs) != 0 {
			t.Fatalf("len(prs) = %d, want 0", len(body.PRs))
		}
		if len(body.TrackedRepos) != 0 {
			t.Fatalf("len(trackedRepos) = %d, want 0", len(body.TrackedRepos))
		}
	})

	t.Run("tracked_repo_result", func(t *testing.T) {
		fakeGH := writeFakeExecutable(t, "gh", `#!/bin/sh
# Respond to "gh api graphql" — check if query contains review-requested
QUERY="$4"
if echo "$QUERY" | grep -q "review-requested"; then
  cat <<'EOF'
{"data":{"search":{"nodes":[{"number":7,"title":"Tracked PR","url":"https://github.com/test/repo/pull/7","state":"OPEN","reviewDecision":"","headRefName":"feature/tracked","isDraft":false,"createdAt":"2026-02-01T00:00:00Z","additions":8,"deletions":2,"baseRefName":"main","repository":{"nameWithOwner":"test/repo"},"author":{"login":"alice"},"labels":{"nodes":[{"name":"tracked"}]},"commits":{"nodes":[{"commit":{"statusCheckRollup":{"contexts":{"nodes":[{"status":"COMPLETED","conclusion":"SUCCESS"}]}}}}]}}]}}}
EOF
else
  echo '{"data":{"search":{"nodes":[]}}}'
fi
`)
		lookPathFn = func(name, path string) (string, error) {
			return fakeGH, nil
		}
		defer func() { lookPathFn = shellenv.LookPath }()

		originalRunner := git.DefaultRunner()
		git.SetRunner(&fakeGitHubRunner{})
		defer git.SetRunner(originalRunner)

		cfg := &config.Config{Repos: []config.RepoEntry{{Path: "/repo"}}}
		ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
		defer ts.Close()

		resp, err := http.Get(ts.URL + "/api/prs")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("want %d, got %d", http.StatusOK, resp.StatusCode)
		}

		var body prListResponse
		decodeJSON(t, resp, &body)
		if len(body.PRs) != 1 {
			t.Fatalf("len(prs) = %d, want 1", len(body.PRs))
		}
		if !body.PRs[0].IsTracked {
			t.Fatal("want first PR to be tracked")
		}
		if len(body.TrackedRepos) != 1 || body.TrackedRepos[0] != "test/repo" {
			t.Fatalf("trackedRepos = %#v, want [\"test/repo\"]", body.TrackedRepos)
		}
	})
}

func TestHandleBulkPRAction(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		setupLook  func(*testing.T)
		wantStatus int
		wantError  string
	}{
		{
			name:       "invalid_json",
			body:       "{",
			wantStatus: http.StatusBadRequest,
			wantError:  errInvalidJSON,
		},
		{
			name:       "empty_prs",
			body:       `{"action":"auto-approve","prs":[]}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "no PRs specified",
		},
		{
			name:       "invalid_action",
			body:       `{"action":"wat","prs":[{"number":1,"repo":"test/repo"}]}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "invalid action: must be 'auto-approve' or 'auto-complete'",
		},
		{
			name: "gh_not_found",
			body: `{"action":"auto-approve","prs":[{"number":1,"repo":"test/repo"}]}`,
			setupLook: func(t *testing.T) {
				lookPathFn = func(name, path string) (string, error) {
					return "", fmt.Errorf("not found")
				}
				t.Cleanup(func() { lookPathFn = shellenv.LookPath })
			},
			wantStatus: http.StatusServiceUnavailable,
			wantError:  errGHNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setupLook != nil {
				tt.setupLook(t)
			}

			ts := newTestServer(&config.Config{}, &mockGit{}, &mockScanner{}, nil)
			defer ts.Close()

			resp, err := http.Post(ts.URL+"/api/prs/bulk-action", "application/json", strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("want %d, got %d", tt.wantStatus, resp.StatusCode)
			}

			var body map[string]string
			decodeJSON(t, resp, &body)
			if body[jsonKeyError] != tt.wantError {
				t.Fatalf("error = %q, want %q", body[jsonKeyError], tt.wantError)
			}
		})
	}
}

func TestHandleBulkPRAction_Success(t *testing.T) {
	tests := []struct {
		name         string
		action       string
		script       string
		wantErrSub   string
		wantOKAction string
	}{
		{
			name:   "auto_approve",
			action: actionAutoApprove,
			script: `#!/bin/sh
if [ "$1" = "pr" ] && [ "$2" = "review" ] && [ "$3" = "2" ]; then
  echo "approve failed" >&2
  exit 1
fi
exit 0
`,
			wantErrSub:   "approve failed",
			wantOKAction: actionAutoApprove,
		},
		{
			name:   "auto_complete",
			action: actionAutoComplete,
			script: `#!/bin/sh
if [ "$1" = "pr" ] && [ "$2" = "merge" ] && [ "$3" = "2" ]; then
  echo "merge failed" >&2
  exit 1
fi
exit 0
`,
			wantErrSub:   "merge failed",
			wantOKAction: actionAutoComplete,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeGH := writeFakeExecutable(t, "gh", tt.script)
			lookPathFn = func(name, path string) (string, error) {
				return fakeGH, nil
			}
			defer func() { lookPathFn = shellenv.LookPath }()

			ts := newTestServer(&config.Config{}, &mockGit{}, &mockScanner{}, nil)
			defer ts.Close()

			body := `{"action":"` + tt.action + `","prs":[{"number":1,"repo":"test/repo"},{"number":2,"repo":"test/repo"}]}`
			resp, err := http.Post(ts.URL+"/api/prs/bulk-action", "application/json", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("want %d, got %d", http.StatusOK, resp.StatusCode)
			}

			var got bulkPRActionResponse
			decodeJSON(t, resp, &got)
			if len(got.Results) != 2 {
				t.Fatalf("len(results) = %d, want 2", len(got.Results))
			}
			if !got.Results[0].OK || got.Results[0].Error != "" {
				t.Fatalf("first result = %#v, want success", got.Results[0])
			}
			if got.Results[1].OK {
				t.Fatalf("second result = %#v, want failure", got.Results[1])
			}
			if !strings.Contains(got.Results[1].Error, tt.wantErrSub) {
				t.Fatalf("error = %q, want substring %q", got.Results[1].Error, tt.wantErrSub)
			}
		})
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
