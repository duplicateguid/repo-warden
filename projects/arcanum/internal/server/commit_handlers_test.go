package server

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

func TestHandleRepoAmend(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	baseInfo := &git.RepoInfo{
		ID: id, Name: "my-project", Path: repoPath,
		Branch: "main", Status: git.StatusClean,
	}

	tests := []struct {
		name       string
		id         string
		body       string
		repos      []config.RepoEntry
		amendErr   error
		wantStatus int
		checkBody  func(t *testing.T, body map[string]any)
	}{
		{
			name:       "success_with_push",
			id:         id,
			body:       `{"message":"new msg"}`,
			repos:      []config.RepoEntry{{Path: repoPath}},
			wantStatus: http.StatusOK,
			checkBody: func(t *testing.T, b map[string]any) {
				if b["pushed"] != true {
					t.Fatalf("want pushed=true, got %v", b["pushed"])
				}
				if b["lastCommitMessage"] != "some commit msg" {
					t.Fatalf("want lastCommitMessage='some commit msg', got %v", b["lastCommitMessage"])
				}
			},
		},
		{
			name:       "success_no_push",
			id:         id,
			body:       `{"push":false,"message":"m"}`,
			repos:      []config.RepoEntry{{Path: repoPath}},
			wantStatus: http.StatusOK,
			checkBody: func(t *testing.T, b map[string]any) {
				if b["pushed"] != false {
					t.Fatalf("want pushed=false, got %v", b["pushed"])
				}
			},
		},
		{
			name:       "not_found",
			id:         "nonexistent",
			body:       `{}`,
			repos:      []config.RepoEntry{},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "invalid_json",
			id:         id,
			body:       `{invalid`,
			repos:      []config.RepoEntry{{Path: repoPath}},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "amend_error",
			id:         id,
			body:       `{}`,
			repos:      []config.RepoEntry{{Path: repoPath}},
			amendErr:   errors.New("amend boom"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &mockGit{
				getRepoInfo: func(string) (*git.RepoInfo, error) {
					return baseInfo, nil
				},
				amendAndPush: func(string, string, bool) error {
					return tt.amendErr
				},
				getLastCommitMsg: func(string) (string, error) {
					return "some commit msg", nil
				},
			}
			cfg := &config.Config{Repos: tt.repos}
			ts := newTestServer(cfg, g, &mockScanner{}, nil)
			defer ts.Close()

			resp, err := http.Post(ts.URL+"/api/repos/"+tt.id+"/amend", "application/json", strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("want %d, got %d", tt.wantStatus, resp.StatusCode)
			}
			if tt.checkBody != nil {
				var b map[string]any
				decodeJSON(t, resp, &b)
				tt.checkBody(t, b)
			}
		})
	}
}

func TestHandleRepoLastCommit(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	tests := []struct {
		name       string
		id         string
		repos      []config.RepoEntry
		msg        string
		msgErr     error
		wantStatus int
		wantMsg    string
	}{
		{
			name:       "success",
			id:         id,
			repos:      []config.RepoEntry{{Path: repoPath}},
			msg:        "feat: something",
			wantStatus: http.StatusOK,
			wantMsg:    "feat: something",
		},
		{
			name:       "not_found",
			id:         "nonexistent",
			repos:      []config.RepoEntry{},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "error",
			id:         id,
			repos:      []config.RepoEntry{{Path: repoPath}},
			msgErr:     errors.New("git log boom"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &mockGit{
				getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
				getLastCommitMsg: func(string) (string, error) {
					return tt.msg, tt.msgErr
				},
			}
			cfg := &config.Config{Repos: tt.repos}
			ts := newTestServer(cfg, g, &mockScanner{}, nil)
			defer ts.Close()

			resp, err := http.Get(ts.URL + "/api/repos/" + tt.id + "/last-commit")
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("want %d, got %d", tt.wantStatus, resp.StatusCode)
			}
			if tt.wantMsg != "" {
				var b map[string]string
				decodeJSON(t, resp, &b)
				if b["message"] != tt.wantMsg {
					t.Fatalf("want message=%q, got %q", tt.wantMsg, b["message"])
				}
			}
		})
	}
}

func TestHandleRepoAmend_EmptyBody(t *testing.T) {
	repoPath := "/home/user/my-project"
	id := git.PathToID(repoPath)

	g := &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) {
			return &git.RepoInfo{
				ID: id, Name: "my-project", Path: repoPath,
				Branch: "main", Status: git.StatusClean,
			}, nil
		},
		amendAndPush: func(p, msg string, push bool) error {
			if !push {
				return errors.New("push should default to true")
			}
			return nil
		},
		getLastCommitMsg: func(string) (string, error) {
			return "amended", nil
		},
	}
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	defer ts.Close()

	// Empty body — push defaults to true.
	resp, err := http.Post(ts.URL+"/api/repos/"+id+"/amend", "application/json", strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var b map[string]any
	decodeJSON(t, resp, &b)
	if b["pushed"] != true {
		t.Fatalf("want pushed=true for empty body, got %v", b["pushed"])
	}
}
