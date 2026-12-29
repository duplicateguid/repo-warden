package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/refresh"
	"udit.ca/arcanum/internal/scheduler"
	"udit.ca/arcanum/internal/security"
)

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
			name:  "status_is_not_read",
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
				if r := results[0]; r[jsonKeyError] != nil || r["name"] != "repo-a" || r["repoId"] != git.PathToID(repoA) {
					t.Fatalf("got %v, want repo-a synced without its status", r)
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
