package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

// newHandlerTestServer builds a Server with in-memory deps for handler tests.
func newHandlerTestServer(t *testing.T, repos []config.RepoEntry) *Server {
	t.Helper()
	return NewWithDeps(&config.Config{Repos: repos}, &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{ID: git.PathToID(p), Path: p, Branch: "main", Status: git.StatusClean}, nil
		},
	}, &mockScanner{}, func(*config.Config) error { return nil },
		WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
}

func TestHandleCodexEndpoints(t *testing.T) {
	srv := newHandlerTestServer(t, nil)
	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "list", method: http.MethodGet, path: "/api/codex"},
		{name: "search", method: http.MethodGet, path: "/api/codex/search?q=git"},
		{name: "search empty query", method: http.MethodGet, path: "/api/codex/search"},
		{name: "refresh", method: http.MethodPost, path: "/api/codex/refresh"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := newLocalRequest(tc.method, tc.path, nil)
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("%s %s status = %d, want 200; body=%s", tc.method, tc.path, w.Code, w.Body.String())
			}
			var body any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("response not valid JSON: %v", err)
			}
		})
	}
}

func TestHandleSessionNotFound(t *testing.T) {
	srv := newHandlerTestServer(t, nil)
	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "recent session missing repo", method: http.MethodGet, path: "/api/repos/nope/session/recent"},
		{name: "delete session missing repo", method: http.MethodDelete, path: "/api/repos/nope/session"},
		{name: "get session missing repo", method: http.MethodGet, path: "/api/repos/nope/session"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := newLocalRequest(tc.method, tc.path, nil)
			w := httptest.NewRecorder()
			srv.Handler().ServeHTTP(w, req)
			if w.Code != http.StatusNotFound {
				t.Fatalf("%s %s status = %d, want 404; body=%s", tc.method, tc.path, w.Code, w.Body.String())
			}
		})
	}
}

// TestHandleRecentSessionSuccess covers the success path of handleGetRecentSession
// including the custom `n` query parameter parsing.
func TestHandleRecentSessionSuccess(t *testing.T) {
	repoPath := t.TempDir()
	id := git.PathToID(repoPath)
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}, &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{ID: git.PathToID(p), Path: p, Branch: "main", Status: git.StatusClean}, nil
		},
	}, &mockScanner{}, func(*config.Config) error { return nil },
		WithSessionDir(t.TempDir()), WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))

	for _, q := range []string{"", "?n=3", "?n=notanumber"} {
		req := newLocalRequest(http.MethodGet, "/api/repos/"+id+"/session/recent"+q, nil)
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("recent session%s status = %d, want 200; body=%s", q, w.Code, w.Body.String())
		}
	}
}
