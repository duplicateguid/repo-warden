package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/syncstate"
)

// blockedEnv is a server with one repository and a store of its own.
type blockedEnv struct {
	t        *testing.T
	repo, id string
	dir      string
	cfg      *config.Config
	git      *mockGit
}

func newBlockedEnv(t *testing.T) *blockedEnv {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "app")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	id := git.PathToID(repo)
	return &blockedEnv{
		t: t, repo: repo, id: id, dir: t.TempDir(),
		cfg: &config.Config{Repos: []config.RepoEntry{{Path: repo}}},
		git: &mockGit{
			getRepoInfo: func(p string) (*git.RepoInfo, error) { return &git.RepoInfo{ID: id, Path: p}, nil },
			syncRepo:    func(string) (*git.SyncResult, error) { return blockedSync(), nil },
		},
	}
}

func blockedSync() *git.SyncResult {
	return &git.SyncResult{
		Status: git.SyncStatusBlocked, Detail: "uncommitted changes",
		Blocked: git.NewSyncBlock(git.SyncBlockUncommitted, "work", "uncommitted changes", []string{"a.go"}),
	}
}

// serve starts a new server on the store's directory, as a restart does.
func (e *blockedEnv) serve() *httptest.Server {
	srv := NewWithDeps(e.cfg, e.git, &mockScanner{}, func(*config.Config) error { return nil }, WithSyncStateDir(e.dir))
	ts := httptest.NewServer(srv.Handler())
	e.t.Cleanup(func() {
		ts.Close()
		srv.Close()
	})
	return ts
}

// record blocks the repository as another process does.
func (e *blockedEnv) record() {
	syncstate.NewStoreWithDir(e.dir).Record(e.id, blockedSync())
}

func (e *blockedEnv) recorded() bool {
	return syncstate.NewStoreWithDir(e.dir).Get(e.id) != nil
}

// call sends one request and decodes the answer into v.
func (e *blockedEnv) call(ts *httptest.Server, method, path, body string, v any) {
	e.t.Helper()
	req, err := http.NewRequestWithContext(e.t.Context(), method, ts.URL+path, strings.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("%s %s: status = %d", method, path, resp.StatusCode)
	}
	if v != nil {
		decodeJSON(e.t, resp, v)
	}
}

func (e *blockedEnv) status(ts *httptest.Server) *git.SyncBlock {
	e.t.Helper()
	var info git.RepoInfo
	e.call(ts, http.MethodGet, "/api/repos/"+e.id+"/status", "", &info)
	return info.SyncBlocked
}

func TestBlockedStateIsServedAfterARestart(t *testing.T) {
	e := newBlockedEnv(t)
	e.record()
	ts := e.serve()

	var list []git.RepoInfo
	e.call(ts, http.MethodGet, "/api/repos", "", &list)
	if len(list) != 1 || list[0].SyncBlocked == nil || list[0].SyncBlocked.Reason != git.SyncBlockUncommitted {
		t.Errorf("list = %+v", list)
	}
	if e.status(ts) == nil {
		t.Error("the repository response has no record")
	}
}

func TestRecordsOfAnotherProcessAreSeen(t *testing.T) {
	e := newBlockedEnv(t)
	ts := e.serve()
	if got := e.status(ts); got != nil {
		t.Errorf("record = %+v, want none", got)
	}
	e.record()
	if e.status(ts) == nil {
		t.Error("a record written since the start is not sent")
	}
	syncstate.NewStoreWithDir(e.dir).Delete(e.id)
	if got := e.status(ts); got != nil {
		t.Errorf("record = %+v, want it gone", got)
	}
}

func TestResponsesAfterAChangeCarryTheBlockedState(t *testing.T) {
	e := newBlockedEnv(t)
	ts := e.serve()

	var synced syncResponse
	e.call(ts, http.MethodPost, "/api/repos/"+e.id+"/sync", "", &synced)
	if synced.Repo == nil || synced.Repo.SyncBlocked == nil || synced.Result.Blocked == nil || synced.Result.Blocked.Since.IsZero() {
		t.Errorf("sync = %+v", synced)
	}

	var bulk []repoSyncResult
	e.call(ts, http.MethodPost, "/api/sync", "", &bulk)
	if len(bulk) != 1 || bulk[0].Result.Blocked == nil {
		t.Errorf("bulk sync = %+v", bulk)
	}

	e.git.pull = func(string) error { return nil }
	for _, path := range []string{"/pull", "/amend"} {
		var info git.RepoInfo
		e.call(ts, http.MethodPost, "/api/repos/"+e.id+path, "", &info)
		if info.SyncBlocked == nil {
			t.Errorf("%s: no record in %+v", path, info)
		}
	}
}

func TestRemovingARepositoryDeletesItsRecord(t *testing.T) {
	tests := []struct {
		name   string
		remove func(e *blockedEnv, ts *httptest.Server)
	}{
		{name: "deleted", remove: func(e *blockedEnv, ts *httptest.Server) {
			e.call(ts, http.MethodDelete, "/api/repos/"+e.id, "", nil)
		}},
		{name: "taken out of the config", remove: func(e *blockedEnv, ts *httptest.Server) {
			e.call(ts, http.MethodPut, "/api/config", `{"repos":[]}`, nil)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newBlockedEnv(t)
			e.record()
			tt.remove(e, e.serve())
			if e.recorded() {
				t.Error("the record is still there")
			}
		})
	}
}

func TestRepositoriesPrunedByAScanLoseTheirRecord(t *testing.T) {
	e := newBlockedEnv(t)
	e.record()
	srv := NewWithDeps(e.cfg, e.git, &mockScanner{}, func(*config.Config) error { return nil }, WithSyncStateDir(e.dir))
	defer srv.Close()

	added, removed, err := srv.registerScanResults(scanOutcome{scanned: []string{filepath.Dir(e.repo)}}, "")
	if err != nil || added != 0 || removed != 1 {
		t.Fatalf("registerScanResults() = %d, %d, %v", added, removed, err)
	}
	if e.recorded() {
		t.Error("the record is still there")
	}
}
