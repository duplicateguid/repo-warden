package server

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

func TestRepoHandlers_RepoInfoError(t *testing.T) {
	const (
		repoPath = "/home/user/repo-a"
		readErr  = "git exploded"
	)
	tests := []struct {
		name, method, action, wantInError string
	}{
		{"status", http.MethodGet, "status", readErr},
		{"fetch", http.MethodPost, "fetch", readErr},
		{"pull", http.MethodPost, "pull", readErr},
		{"amend says the commit was amended", http.MethodPost, "amend", "commit amended"},
		{"sync says the sync finished", http.MethodPost, "sync", "sync finished"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := &mockGit{
				fetch:       func(string) error { return nil },
				pull:        func(string) error { return nil },
				syncRepo:    func(string) (*git.SyncResult, error) { return &git.SyncResult{Status: git.SyncStatusSkipped}, nil },
				getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, errors.New(readErr) },
			}
			cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
			srv := NewWithDeps(cfg, g, &mockScanner{}, func(*config.Config) error { return nil },
				WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()))
			t.Cleanup(srv.Close)

			rr := serveRecorder(srv, tc.method, "/api/repos/"+git.PathToID(repoPath)+"/"+tc.action, "")

			requireStatus(t, rr, http.StatusInternalServerError)
			for _, want := range []string{tc.wantInError, readErr} {
				if !strings.Contains(rr.Body.String(), want) {
					t.Errorf("body = %s, want it to contain %q", rr.Body.String(), want)
				}
			}
		})
	}
}
