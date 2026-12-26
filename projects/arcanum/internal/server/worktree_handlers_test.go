package server

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

func worktreeServer(t *testing.T, repoPath string, g *mockGit) string {
	t.Helper()
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repoPath}}}
	ts := newTestServer(cfg, g, &mockScanner{}, nil)
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestHandleListWorktrees_Success(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	g := &mockGit{
		listWorktrees: func(string) ([]git.WorktreeInfo, error) {
			return []git.WorktreeInfo{
				{Path: repoPath, Branch: "main", IsMain: true, Status: git.StatusClean},
				{Path: "/home/user/proj-wt", Branch: "feat", Status: git.StatusUncommitted},
			}, nil
		},
	}
	url := worktreeServer(t, repoPath, g)

	resp, err := http.Get(url + "/api/repos/" + id + "/worktrees")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var body struct {
		Worktrees []git.WorktreeInfo `json:"worktrees"`
	}
	decodeJSON(t, resp, &body)
	if len(body.Worktrees) != 2 || !body.Worktrees[0].IsMain {
		t.Fatalf("unexpected worktrees: %+v", body.Worktrees)
	}
}

func TestHandleListWorktrees_NotFound(t *testing.T) {
	url := worktreeServer(t, "/home/user/proj", &mockGit{})
	resp, err := http.Get(url + "/api/repos/missing/worktrees")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("want 404, got %d", resp.StatusCode)
	}
}

func TestHandleListWorktrees_GitError(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	g := &mockGit{listWorktrees: func(string) ([]git.WorktreeInfo, error) {
		return nil, errors.New("boom")
	}}
	url := worktreeServer(t, repoPath, g)
	resp, err := http.Get(url + "/api/repos/" + id + "/worktrees")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}
}

func doDelete(t *testing.T, url, jsonBody string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, url, bytes.NewBufferString(jsonBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestHandleRemoveWorktree_Success(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	wtPath := "/home/user/proj-wt"
	var removed string
	var forced bool
	g := &mockGit{
		listWorktrees: func(string) ([]git.WorktreeInfo, error) {
			return []git.WorktreeInfo{
				{Path: repoPath, IsMain: true},
				{Path: wtPath, Branch: "feat"},
			}, nil
		},
		removeWorktree: func(_, wt string, force bool) error {
			removed, forced = wt, force
			return nil
		},
	}
	url := worktreeServer(t, repoPath, g)

	resp := doDelete(t, url+"/api/repos/"+id+"/worktrees", `{"path":"`+wtPath+`","force":true}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	if removed != wtPath || !forced {
		t.Fatalf("expected remove of %s with force, got %q force=%v", wtPath, removed, forced)
	}
}

func TestHandleRemoveWorktree_RejectsMain(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	g := &mockGit{
		listWorktrees: func(string) ([]git.WorktreeInfo, error) {
			return []git.WorktreeInfo{{Path: repoPath, IsMain: true}}, nil
		},
		removeWorktree: func(string, string, bool) error {
			t.Fatal("remove should not be called for main worktree")
			return nil
		},
	}
	url := worktreeServer(t, repoPath, g)

	resp := doDelete(t, url+"/api/repos/"+id+"/worktrees", `{"path":"`+repoPath+`"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", resp.StatusCode)
	}
	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != errWorktreeMain {
		t.Fatalf("want %q, got %q", errWorktreeMain, body[jsonKeyError])
	}
}

func TestHandleRemoveWorktree_UnknownPath(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	g := &mockGit{
		listWorktrees: func(string) ([]git.WorktreeInfo, error) {
			return []git.WorktreeInfo{{Path: repoPath, IsMain: true}}, nil
		},
	}
	url := worktreeServer(t, repoPath, g)

	resp := doDelete(t, url+"/api/repos/"+id+"/worktrees", `{"path":"/some/other"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("want 404, got %d", resp.StatusCode)
	}
}

// The path handed to git is always git's own spelling, and anything that is not
// one of the repository's linked worktrees is refused before removal.
func TestHandleRemoveWorktree_PathSpelling(t *testing.T) {
	root := t.TempDir()
	repoPath := filepath.Join(root, "proj")
	wtPath := filepath.Join(root, "proj-wt")
	link := filepath.Join(root, "link")
	mainLink := filepath.Join(root, "main-link")
	for _, dir := range []string{repoPath, wtPath} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, dest := range map[string]string{link: wtPath, mainLink: repoPath} {
		if err := os.Symlink(dest, name); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}

	tests := []struct {
		name, path string
		wantStatus int
	}{
		{"exact", wtPath, http.StatusOK},
		{"trailing slash", wtPath + "/", http.StatusOK},
		{"dot elements", repoPath + "/../proj-wt/.", http.StatusOK},
		{"main with trailing slash", repoPath + "/", http.StatusBadRequest},
		{"main through dot elements", wtPath + "/../proj", http.StatusBadRequest},
		{"relative", "proj-wt", http.StatusNotFound},
		{"symlink", link, http.StatusNotFound},
		{"symlink to main", mainLink, http.StatusNotFound},
		{"inside a worktree", wtPath + "/sub", http.StatusNotFound},
		{"option", "--force", http.StatusNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var removed []string
			g := &mockGit{
				listWorktrees: func(string) ([]git.WorktreeInfo, error) {
					return []git.WorktreeInfo{{Path: repoPath, IsMain: true}, {Path: wtPath}}, nil
				},
				removeWorktree: func(_, wt string, _ bool) error {
					removed = append(removed, wt)
					return nil
				},
			}
			url := worktreeServer(t, repoPath, g)

			resp := doDelete(t, url+"/api/repos/"+git.PathToID(repoPath)+"/worktrees", `{"path":"`+tc.path+`"}`)
			defer resp.Body.Close()

			if resp.StatusCode != tc.wantStatus {
				t.Errorf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
			var want []string
			if tc.wantStatus == http.StatusOK {
				want = []string{wtPath}
			}
			if !slices.Equal(removed, want) {
				t.Errorf("removed = %q, want %q", removed, want)
			}
		})
	}
}

func TestHandleRemoveWorktree_EmptyPath(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	url := worktreeServer(t, repoPath, &mockGit{})

	resp := doDelete(t, url+"/api/repos/"+id+"/worktrees", `{}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", resp.StatusCode)
	}
}

func TestHandleRemoveWorktree_EmptyBody(t *testing.T) {
	repoPath := t.TempDir()
	id := git.PathToID(repoPath)
	url := worktreeServer(t, repoPath, &mockGit{})

	resp := doDelete(t, url+"/api/repos/"+id+"/worktrees", "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", resp.StatusCode)
	}
	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != errWorktreePathEmpty {
		t.Fatalf("want %q, got %q", errWorktreePathEmpty, body[jsonKeyError])
	}
}

func TestHandleRemoveWorktree_GitError(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	wtPath := "/home/user/proj-wt"
	g := &mockGit{
		listWorktrees: func(string) ([]git.WorktreeInfo, error) {
			return []git.WorktreeInfo{{Path: repoPath, IsMain: true}, {Path: wtPath}}, nil
		},
		removeWorktree: func(string, string, bool) error { return errors.New("is dirty") },
	}
	url := worktreeServer(t, repoPath, g)

	resp := doDelete(t, url+"/api/repos/"+id+"/worktrees", `{"path":"`+wtPath+`"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}
}

func TestHandleRemoveWorktree_BadJSON(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	url := worktreeServer(t, repoPath, &mockGit{})

	resp := doDelete(t, url+"/api/repos/"+id+"/worktrees", `{not json`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", resp.StatusCode)
	}
	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != errInvalidJSON {
		t.Fatalf("want %q, got %q", errInvalidJSON, body[jsonKeyError])
	}
}

func TestHandleRemoveWorktree_ValidateError(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	g := &mockGit{listWorktrees: func(string) ([]git.WorktreeInfo, error) {
		return nil, errors.New("boom")
	}}
	url := worktreeServer(t, repoPath, g)

	resp := doDelete(t, url+"/api/repos/"+id+"/worktrees", `{"path":"/x"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}
}

func TestHandlePruneWorktrees_ListErrorAfterPrune(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	g := &mockGit{
		pruneWorktrees: func(string) error { return nil },
		listWorktrees:  func(string) ([]git.WorktreeInfo, error) { return nil, errors.New("boom") },
	}
	url := worktreeServer(t, repoPath, g)

	resp, err := http.Post(url+"/api/repos/"+id+"/worktrees/prune", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}
}

func TestHandlePruneWorktrees_Success(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	var pruned bool
	g := &mockGit{
		pruneWorktrees: func(string) error { pruned = true; return nil },
		listWorktrees: func(string) ([]git.WorktreeInfo, error) {
			return []git.WorktreeInfo{{Path: repoPath, IsMain: true}}, nil
		},
	}
	url := worktreeServer(t, repoPath, g)

	resp, err := http.Post(url+"/api/repos/"+id+"/worktrees/prune", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	if !pruned {
		t.Fatal("expected prune to be called")
	}
}

func TestHandlePruneWorktrees_NotFound(t *testing.T) {
	url := worktreeServer(t, "/home/user/proj", &mockGit{})
	resp, err := http.Post(url+"/api/repos/missing/worktrees/prune", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("want 404, got %d", resp.StatusCode)
	}
}

func TestHandlePruneWorktrees_GitError(t *testing.T) {
	repoPath := "/home/user/proj"
	id := git.PathToID(repoPath)
	g := &mockGit{pruneWorktrees: func(string) error { return errors.New("boom") }}
	url := worktreeServer(t, repoPath, g)

	resp, err := http.Post(url+"/api/repos/"+id+"/worktrees/prune", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}
}
