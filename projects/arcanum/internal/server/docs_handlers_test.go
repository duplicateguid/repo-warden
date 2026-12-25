package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/docserver"
	"udit.ca/arcanum/internal/git"
)

const docsStatusPath = "/api/docs"

// docsTestServer returns a server tracking one repository, with hugo replaced
// by a script. withSite decides whether the repository has a docs site.
func docsTestServer(t *testing.T, withSite bool) (*Server, string) {
	t.Helper()
	repo := t.TempDir()
	if withSite {
		if err := os.MkdirAll(filepath.Join(repo, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, "docs", "hugo.toml"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hugo := filepath.Join(t.TempDir(), "hugo")
	script := "#!/bin/sh\necho 'Web Server is available at http://localhost:1313/'\nexec sleep 60\n"
	if err := os.WriteFile(hugo, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{ServerPort: 8420, Repos: []config.RepoEntry{{Path: repo}}}
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil })
	srv.docs.SetBinary(hugo)
	t.Cleanup(srv.Close)
	return srv, git.PathToID(repo)
}

func docsRequest(t *testing.T, srv *Server, method, path string) (int, docserver.State) {
	t.Helper()
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, newLocalRequest(method, path, nil))
	var state docserver.State
	_ = json.Unmarshal(rr.Body.Bytes(), &state)
	return rr.Code, state
}

func TestDocsHandlers_StartStatusStop(t *testing.T) {
	srv, repoID := docsTestServer(t, true)

	if code, state := docsRequest(t, srv, http.MethodGet, docsStatusPath); code != http.StatusOK || state.Status != docserver.StatusStopped {
		t.Fatalf("initial status = %d %+v, want 200 stopped", code, state)
	}

	code, state := docsRequest(t, srv, http.MethodPost, "/api/repos/"+repoID+"/docs")
	if code != http.StatusOK || state.RepoID != repoID {
		t.Fatalf("start = %d %+v, want 200 for %s", code, state, repoID)
	}

	deadline := time.Now().Add(5 * time.Second)
	for state.Status != docserver.StatusRunning && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		_, state = docsRequest(t, srv, http.MethodGet, docsStatusPath)
	}
	if state.Status != docserver.StatusRunning || state.URL == "" {
		t.Fatalf("state = %+v, want running with a URL", state)
	}

	if code, state := docsRequest(t, srv, http.MethodDelete, docsStatusPath); code != http.StatusOK || state.Status != docserver.StatusStopped {
		t.Errorf("stop = %d %+v, want 200 stopped", code, state)
	}
}

func TestDocsHandlers_StartErrors(t *testing.T) {
	tests := []struct {
		name     string
		withSite bool
		repoID   string
		want     int
	}{
		{name: "unknown repository", withSite: true, repoID: "nonexistent", want: http.StatusNotFound},
		{name: "repository without a docs site", withSite: false, want: http.StatusBadRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv, repoID := docsTestServer(t, tc.withSite)
			if tc.repoID != "" {
				repoID = tc.repoID
			}
			if code, _ := docsRequest(t, srv, http.MethodPost, "/api/repos/"+repoID+"/docs"); code != tc.want {
				t.Errorf("status = %d, want %d", code, tc.want)
			}
		})
	}
}
