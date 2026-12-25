package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/session"
)

// TestConfigWritersAreSerialised drives every handler that mutates and saves
// the shared config concurrently. Before these writers were routed through
// cfgMu they raced with each other and with readers, which -race detects here.
func TestConfigWritersAreSerialised(t *testing.T) {
	srv := testServerWithRepos(t, &config.Config{})
	var saves int
	var saveMu sync.Mutex
	srv.save = func(c *config.Config) error {
		saveMu.Lock()
		saves++
		saveMu.Unlock()
		_, err := json.Marshal(c)
		return err
	}

	const workers = 8
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			name := fmt.Sprintf("cantrip-%d", n)
			body := fmt.Sprintf(`{"name":%q,"run":"echo hi"}`, name)
			if rr := serveRecorder(srv, http.MethodPost, "/api/cantrips/add", body); rr.Code != http.StatusCreated {
				t.Errorf("add %s: status = %d", name, rr.Code)
			}
			if rr := serveRecorder(srv, http.MethodDelete, "/api/cantrips/"+name, ""); rr.Code != http.StatusOK {
				t.Errorf("delete %s: status = %d", name, rr.Code)
			}
		}(i)

		wg.Add(1)
		go func() {
			defer wg.Done()
			prefs := `{"enabled":true,"sound":false}`
			if rr := serveRecorder(srv, http.MethodPut, "/api/notifications/preferences", prefs); rr.Code != http.StatusOK {
				t.Errorf("preferences: status = %d", rr.Code)
			}
			_ = serveRecorder(srv, http.MethodGet, "/api/notifications/preferences", "")
			_ = serveRecorder(srv, http.MethodGet, "/api/config", "")
		}()
	}
	wg.Wait()

	if len(srv.cfg.Cantrips) != 0 {
		t.Errorf("cantrips left behind: %v", srv.cfg.Cantrips)
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	if saves == 0 {
		t.Error("no config saves recorded")
	}
}

// TestUpdateConfigIfSkipsSaveWhenUnchanged guards the no-op path so a read-only
// request never rewrites the config file.
func TestUpdateConfigIfSkipsSaveWhenUnchanged(t *testing.T) {
	tests := []struct {
		name     string
		changed  bool
		wantSave bool
	}{
		{name: "mutation saves", changed: true, wantSave: true},
		{name: "no-op skips save", changed: false, wantSave: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := testServerWithRepos(t, &config.Config{})
			saved := false
			srv.save = func(*config.Config) error {
				saved = true
				return nil
			}
			srv.updateConfigIf(func() bool { return tc.changed })
			if saved != tc.wantSave {
				t.Errorf("saved = %v, want %v", saved, tc.wantSave)
			}
		})
	}
}

// TestUpdateConfigRollsBackOnSaveFailure guards that a failed save never leaves
// the live exclusion list diverged from what was persisted: an unfreeze that
// returns 500 must keep the repo excluded, and a freeze likewise must not stick.
func TestUpdateConfigRollsBackOnSaveFailure(t *testing.T) {
	const repoID = "repo-1"
	tests := []struct {
		name       string
		initial    []string
		body       string
		saveErr    error
		wantStatus int
		wantExcl   bool
	}{
		{"unfreeze save fails", []string{repoID}, `{"auto_sync_excluded_repos":[]}`, errors.New("disk full"), http.StatusInternalServerError, true},
		{"freeze save fails", nil, `{"auto_sync_excluded_repos":["repo-1"]}`, errors.New("disk full"), http.StatusInternalServerError, false},
		{"unfreeze save succeeds", []string{repoID}, `{"auto_sync_excluded_repos":[]}`, nil, http.StatusOK, false},
		{"freeze save succeeds", nil, `{"auto_sync_excluded_repos":["repo-1"]}`, nil, http.StatusOK, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := testServerWithRepos(t, &config.Config{AutoSyncExcludedRepos: slices.Clone(tc.initial)})
			saved := false
			srv.save = func(*config.Config) error {
				if tc.saveErr == nil {
					saved = true
				}
				return tc.saveErr
			}
			rr := serveRecorder(srv, http.MethodPut, "/api/config", tc.body)
			if rr.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rr.Code, tc.wantStatus)
			}
			if got := srv.IsAutoSyncExcluded(repoID); got != tc.wantExcl {
				t.Fatalf("IsAutoSyncExcluded = %v, want %v", got, tc.wantExcl)
			}
			if saved != (tc.saveErr == nil) {
				t.Fatalf("saved = %v, want %v", saved, tc.saveErr == nil)
			}
		})
	}
}

const (
	testCantripsPath = "/api/cantrips/"
	testCantripName  = "mine"
	testNewCantrip   = `{"name":"fresh","run":"echo hi"}`
)

// cantripWrites are the two handlers that go through mutateConfig.
var cantripWrites = []struct {
	name, method, target, body string
	wantStatus                 int
	want                       []string
}{
	{"add", http.MethodPost, testCantripsPath + "add", testNewCantrip, http.StatusCreated, []string{"fresh", testCantripName}},
	{"remove", http.MethodDelete, testCantripsPath + testCantripName, "", http.StatusOK, nil},
}

func cantripNames(c *config.Config) []string {
	var names []string
	for name := range c.Cantrips {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func TestCantripWrites_RollBackOnSaveFailure(t *testing.T) {
	for _, tc := range cantripWrites {
		t.Run(tc.name, func(t *testing.T) {
			srv := testServerWithRepos(t, &config.Config{Cantrips: map[string]config.Cantrip{testCantripName: {Run: "true"}}})
			srv.save = func(*config.Config) error { return errors.New("disk full") }

			requireStatus(t, serveRecorder(srv, tc.method, tc.target, tc.body), http.StatusInternalServerError)

			if got := cantripNames(srv.cfg); !slices.Equal(got, []string{testCantripName}) {
				t.Errorf("cantrips after failed save = %v", got)
			}
		})
	}
}

func TestCantripWrites_KeepExternalEdits(t *testing.T) {
	const externalTheme = "edited-by-hand"
	for _, tc := range cantripWrites {
		t.Run(tc.name, func(t *testing.T) {
			// The live config is empty; the file on disk has since changed.
			srv := testServerWithRepos(t, &config.Config{})
			stamp := time.Unix(1, 0)
			srv.cfgSource = newConfigSource(func() (*config.Config, error) {
				return &config.Config{Theme: externalTheme, Cantrips: map[string]config.Cantrip{testCantripName: {Run: "true"}}}, nil
			}, func() time.Time { return stamp })
			stamp = time.Unix(2, 0)

			var savedTheme string
			var savedCantrips []string
			srv.save = func(c *config.Config) error {
				savedTheme, savedCantrips = c.Theme, cantripNames(c)
				return nil
			}
			requireStatus(t, serveRecorder(srv, tc.method, tc.target, tc.body), tc.wantStatus)

			if savedTheme != externalTheme || !slices.Equal(savedCantrips, tc.want) {
				t.Errorf("saved theme %q, cantrips %v; want %q, %v", savedTheme, savedCantrips, externalTheme, tc.want)
			}
		})
	}
}

// RemoveRepo shifts the slice in place, which a shallow copy would not undo.
func TestUpdateConfig_RestoresRepos(t *testing.T) {
	srv := testServerWithRepos(t, &config.Config{Repos: []config.RepoEntry{{Path: "/a"}, {Path: "/b"}}})
	srv.save = func(*config.Config) error { return errors.New("disk full") }

	if srv.updateConfig(func() { srv.cfg.RemoveRepo("/a") }) == nil {
		t.Fatal("expected the save error")
	}
	if got := srv.cfg.RepoPaths(); !slices.Equal(got, []string{"/a", "/b"}) {
		t.Errorf("repos after failed save = %v", got)
	}
}

func TestUpdateConfig_MaxSessionSize(t *testing.T) {
	tests := []struct {
		name, body string
		want       float64
	}{
		{"value", `{"max_session_size_mb":7.5}`, 7.5},
		{"zero disables persistence", `{"max_session_size_mb":0}`, 0},
		{"negative is stored as zero", `{"max_session_size_mb":-3}`, 0},
		{"absent keeps the current value", `{"theme":"x"}`, 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := testServerWithRepos(t, &config.Config{MaxSessionSizeMB: 2})
			saved := -1.0
			srv.save = func(c *config.Config) error {
				saved = c.MaxSessionSizeMB
				return nil
			}
			requireStatus(t, serveRecorder(srv, http.MethodPut, "/api/config", tc.body), http.StatusOK)
			if saved != tc.want {
				t.Errorf("saved size = %v, want %v", saved, tc.want)
			}
		})
	}
}

// The session store is built with the startup limit, so a later change has to
// be handed to it.
func TestConfigChange_UpdatesSessionSizeLimit(t *testing.T) {
	putSize := func(body string, wantStatus int) func(*testing.T, *Server) {
		return func(t *testing.T, srv *Server) {
			requireStatus(t, serveRecorder(srv, http.MethodPut, "/api/config", body), wantStatus)
		}
	}
	tests := []struct {
		name        string
		start       float64
		change      func(*testing.T, *Server)
		wantPersist bool
	}{
		{"API disables persistence", 2, putSize(`{"max_session_size_mb":0}`, http.StatusOK), false},
		{"API enables persistence", 0, putSize(`{"max_session_size_mb":2}`, http.StatusOK), true},
		{"failed save keeps the old limit", 0, func(t *testing.T, srv *Server) {
			srv.save = func(*config.Config) error { return errors.New("disk full") }
			putSize(`{"max_session_size_mb":2}`, http.StatusInternalServerError)(t, srv)
		}, false},
		{"external edit of the file", 0, func(_ *testing.T, srv *Server) {
			stamp := time.Unix(1, 0)
			srv.cfgSource = newConfigSource(func() (*config.Config, error) {
				return &config.Config{MaxSessionSizeMB: 2}, nil
			}, func() time.Time { return stamp })
			stamp = time.Unix(2, 0)
			srv.reloadConfigIfChanged()
		}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := testServerWithRepos(t, &config.Config{MaxSessionSizeMB: tc.start})
			srv.sessions = session.NewStoreWithDir(t.TempDir(), tc.start)
			tc.change(t, srv)

			const repoID = "repo"
			if err := srv.sessions.Append(repoID, "/repo", session.SessionEntry{ID: "1"}); err != nil {
				t.Fatalf("Append: %v", err)
			}
			sess, err := srv.sessions.Load(repoID)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if persisted := len(sess.Entries) == 1; persisted != tc.wantPersist {
				t.Errorf("persisted = %v, want %v", persisted, tc.wantPersist)
			}
		})
	}
}

// Run with -race: the add and remove handlers edit the cantrip map in place
// while the read handlers merge it.
func TestCantripReadsDuringWrites(t *testing.T) {
	srv := testServerWithRepos(t, &config.Config{})
	const rounds = 20
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range rounds {
			serveRecorder(srv, http.MethodPost, "/api/cantrips/add", `{"name":"raced","run":"true"}`)
			serveRecorder(srv, http.MethodDelete, "/api/cantrips/raced", "")
		}
	}()
	go func() {
		defer wg.Done()
		for range rounds {
			if rr := serveRecorder(srv, http.MethodGet, "/api/cantrips", ""); rr.Code != http.StatusOK {
				t.Errorf("list: status = %d", rr.Code)
			}
		}
	}()
	wg.Wait()
}
