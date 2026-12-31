package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
)

const worktreeEditorRoute = "/worktrees/open-in-editor"

func TestHandleWorktreeOpenInEditor(t *testing.T) {
	repo := resolvedTempDir(t)
	// A worktree need not lie in the repository's directory.
	linked := resolvedTempDir(t)
	stranger := resolvedTempDir(t)
	gone := filepath.Join(resolvedTempDir(t), "gone")
	editor, record := fakeEditor(t, testEditor, "exit 0")
	body := func(path string) string {
		data, err := json.Marshal(openInEditorRequest{Path: path})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	tests := []struct {
		name, id, body    string
		listErr           error
		wantStatus        int
		wantPath, wantErr string
	}{
		{name: "a worktree outside the repository", body: body(linked), wantStatus: http.StatusOK, wantPath: linked},
		{name: "no path", wantStatus: http.StatusOK, wantPath: repo},
		{name: "an unknown repository", id: "nope", wantStatus: http.StatusNotFound, wantErr: errRepoNotFound},
		{name: "invalid JSON", body: "{", wantStatus: http.StatusBadRequest, wantErr: errInvalidJSON},
		{name: "a directory that is no worktree", body: body(stranger), wantStatus: http.StatusNotFound, wantErr: errWorktreeNotFound},
		{name: "a path below a worktree", body: body(filepath.Join(linked, "x")), wantStatus: http.StatusNotFound, wantErr: errWorktreeNotFound},
		{name: "a worktree that is gone", body: body(gone), wantStatus: http.StatusConflict, wantErr: errWorktreeDirGone},
		{name: "no list", body: body(linked), listErr: errors.New("boom"), wantStatus: http.StatusInternalServerError, wantErr: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_ = os.Remove(record)
			useEditorEnv(t, "", "", nil, nil)
			useCommands(t, map[string]string{testEditor: editor})
			s := editorServer(t, testEditor, repo)
			s.git = &mockGit{listWorktrees: func(string) ([]git.WorktreeInfo, error) {
				return []git.WorktreeInfo{{Path: repo, IsMain: true}, {Path: linked}, {Path: gone}}, tt.listErr
			}}
			id := tt.id
			if id == "" {
				id = git.PathToID(repo)
			}
			req := httptest.NewRequest(http.MethodPost, "http://localhost/api/repos/"+id+worktreeEditorRoute, strings.NewReader(tt.body))
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, req)

			if w.Code != tt.wantStatus || !strings.Contains(w.Body.String(), tt.wantErr) {
				t.Fatalf("got %d %s, want %d with %q", w.Code, w.Body, tt.wantStatus, tt.wantErr)
			}
			args := recorded(t, record)
			if tt.wantPath == "" {
				if args != nil {
					t.Errorf("the editor was started with %q", args)
				}
				return
			}
			if want := []string{tt.wantPath, tt.wantPath}; !slices.Equal(args, want) {
				t.Errorf("started with %q, want %q", args, want)
			}
		})
	}
}

func TestHandleWorktreeOpenInEditor_NeedsToken(t *testing.T) {
	repo := resolvedTempDir(t)
	s := editorServer(t, testEditor, repo)
	s.authToken = "secret"
	s.setupRoutes()
	req := httptest.NewRequest(http.MethodPost, "http://localhost/api/repos/"+git.PathToID(repo)+worktreeEditorRoute, nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("got %d, want 401", w.Code)
	}
}
