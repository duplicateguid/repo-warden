package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/session"
)

func newSessionTestServer(t *testing.T, cfg *config.Config) (*session.Store, *httptest.Server) {
	t.Helper()
	sessionDir := t.TempDir()
	if cfg.MaxSessionSizeMB == 0 {
		cfg.MaxSessionSizeMB = 2.0
	}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver, WithSessionDir(sessionDir))
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	store := session.NewStoreWithDir(sessionDir, cfg.MaxSessionSizeMB)
	return store, ts
}

func TestHandleGetSession_Empty(t *testing.T) {
	repoPath := "/home/user/project"
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	_, ts := newSessionTestServer(t, cfg)

	id := git.PathToID(repoPath)
	resp, err := http.Get(ts.URL + "/api/repos/" + id + "/session")
	if err != nil {
		t.Fatalf("GET session: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var sess session.RepoSession
	decodeJSON(t, resp, &sess)
	if len(sess.Entries) != 0 {
		t.Fatalf("expected 0 entries, got %d", len(sess.Entries))
	}
}

func TestHandleGetSession_WithEntries(t *testing.T) {
	repoPath := "/home/user/project"
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	store, ts := newSessionTestServer(t, cfg)

	id := git.PathToID(repoPath)

	entry := session.SessionEntry{
		ID:        "test-entry-1",
		Timestamp: time.Now(),
		Tab:       "terminal",
		Command:   "git status",
		Output:    []session.OutputLine{{Text: "On branch main", Stream: "stdout"}},
		ExitCode:  0,
		Duration:  "0.1s",
		Source:    "manual",
	}
	if err := store.Append(id, repoPath, entry); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	resp, err := http.Get(ts.URL + "/api/repos/" + id + "/session")
	if err != nil {
		t.Fatalf("GET session: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var sess session.RepoSession
	decodeJSON(t, resp, &sess)
	if len(sess.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(sess.Entries))
	}
	if sess.Entries[0].Command != "git status" {
		t.Fatalf("expected command 'git status', got %q", sess.Entries[0].Command)
	}
}

func TestHandleGetRecentSession(t *testing.T) {
	repoPath := "/home/user/project"
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	store, ts := newSessionTestServer(t, cfg)

	id := git.PathToID(repoPath)
	for i := 0; i < 10; i++ {
		entry := session.SessionEntry{
			ID:        "e" + string(rune('0'+i)),
			Timestamp: time.Now(),
			Tab:       "terminal",
			Command:   "cmd" + string(rune('0'+i)),
			ExitCode:  0,
			Duration:  "0.1s",
			Source:    "manual",
		}
		if err := store.Append(id, repoPath, entry); err != nil {
			t.Fatalf("seed session: %v", err)
		}
	}

	resp, err := http.Get(ts.URL + "/api/repos/" + id + "/session/recent?n=3")
	if err != nil {
		t.Fatalf("GET recent: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var sess session.RepoSession
	decodeJSON(t, resp, &sess)
	if len(sess.Entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(sess.Entries))
	}
}

func TestHandleDeleteSession(t *testing.T) {
	repoPath := "/home/user/project"
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	store, ts := newSessionTestServer(t, cfg)

	id := git.PathToID(repoPath)
	entry := session.SessionEntry{
		ID: "e1", Timestamp: time.Now(), Tab: "terminal",
		Command: "git status", ExitCode: 0, Duration: "0.1s", Source: "manual",
	}
	if err := store.Append(id, repoPath, entry); err != nil {
		t.Fatalf("seed: %v", err)
	}

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/repos/"+id+"/session", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("DELETE session: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	// Verify empty
	resp2, err := http.Get(ts.URL + "/api/repos/" + id + "/session")
	if err != nil {
		t.Fatalf("get after delete: %v", err)
	}
	defer resp2.Body.Close()
	var sess session.RepoSession
	decodeJSON(t, resp2, &sess)
	if len(sess.Entries) != 0 {
		t.Fatalf("expected 0 entries after delete, got %d", len(sess.Entries))
	}
}

func TestHandleGetSession_NotFound(t *testing.T) {
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: "/home/user/project"}}}
	_, ts := newSessionTestServer(t, cfg)

	resp, err := http.Get(ts.URL + "/api/repos/nonexistent-repo/session")
	if err != nil {
		t.Fatalf("GET session: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}

	var body map[string]string
	json.NewDecoder(resp.Body).Decode(&body)
	if body[jsonKeyError] != errRepoNotFound {
		t.Fatalf("expected error %q, got %q", errRepoNotFound, body[jsonKeyError])
	}
}
