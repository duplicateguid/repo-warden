package server

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

const (
	excludedRepoPath = "/home/user/frozen"
	includedRepoPath = "/home/user/active"
)

type syncRecorder struct {
	mu    sync.Mutex
	paths []string
}

func (r *syncRecorder) sync(p string) (*git.SyncResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.paths = append(r.paths, p)
	return &git.SyncResult{Status: git.SyncStatusSynced}, nil
}

func newExclusionServerCfg() *config.Config {
	return &config.Config{
		Repos:                 []config.RepoEntry{{Path: includedRepoPath}, {Path: excludedRepoPath}},
		AutoSyncExcludedRepos: []string{git.PathToID(excludedRepoPath)},
	}
}

func exclusionMockGit(rec *syncRecorder) *mockGit {
	return &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{ID: git.PathToID(p), Name: "r", Path: p}, nil
		},
		syncRepo: rec.sync,
	}
}

func TestBulkSyncSkipsExcluded(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{"sync all", "/api/sync"},
		{"refresh", "/api/refresh"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &syncRecorder{}
			ts := newTestServer(newExclusionServerCfg(), exclusionMockGit(rec), &mockScanner{}, nil)
			defer ts.Close()

			resp, err := http.Post(ts.URL+tt.path, "application/json", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d", resp.StatusCode)
			}
			if len(rec.paths) != 1 || rec.paths[0] != includedRepoPath {
				t.Fatalf("synced paths = %v, want only %s", rec.paths, includedRepoPath)
			}
			var results []map[string]any
			decodeJSON(t, resp, &results)
			found := false
			for _, r := range results {
				res, _ := r["result"].(map[string]any)
				if res != nil && res["detail"] == config.AutoSyncExcludedDetail && res[jsonKeyStatus] == git.SyncStatusSkipped {
					found = true
				}
			}
			if !found {
				t.Fatalf("no excluded/skipped entry in %v", results)
			}
		})
	}
}

func TestSingleRepoSyncIgnoresExclusion(t *testing.T) {
	rec := &syncRecorder{}
	ts := newTestServer(newExclusionServerCfg(), exclusionMockGit(rec), &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/repos/"+git.PathToID(excludedRepoPath)+"/sync", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if len(rec.paths) != 1 || rec.paths[0] != excludedRepoPath {
		t.Fatalf("synced paths = %v, want %s", rec.paths, excludedRepoPath)
	}
}

func TestUpdateConfigAutoSyncExcludedRepos(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []string
	}{
		{"set", `{"auto_sync_excluded_repos":["a","b"]}`, []string{"a", "b"}},
		{"clear", `{"auto_sync_excluded_repos":[]}`, []string{}},
		{"absent leaves unchanged", `{"theme":"dark"}`, []string{"keep"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{AutoSyncExcludedRepos: []string{"keep"}}
			ts := newTestServer(cfg, &mockGit{}, &mockScanner{}, nil)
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
				t.Fatalf("status = %d", resp.StatusCode)
			}
			if strings.Join(cfg.AutoSyncExcludedRepos, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("excluded = %v, want %v", cfg.AutoSyncExcludedRepos, tt.want)
			}
		})
	}
}
