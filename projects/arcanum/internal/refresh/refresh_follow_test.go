package refresh

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
)

// newFollowEnv makes a clone that is one commit behind its upstream, where a
// submodule moved.
func newFollowEnv(t *testing.T) (repo, sub string) {
	t.Helper()
	home := t.TempDir()
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": filepath.Join(home, "gitconfig"), "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		t.Setenv(name, value)
	}
	root := t.TempDir()
	runGit(t, root, "config", "--global", "protocol.file.allow", "always")
	lib, upstream := filepath.Join(root, "lib"), filepath.Join(root, "upstream")
	repo, sub = filepath.Join(root, "repo"), filepath.Join(root, "repo", "lib")
	for _, dir := range []string{lib, upstream} {
		runGit(t, root, "init", "-b", "main", dir)
	}
	commit := func(dir, content string) {
		writeFile(t, filepath.Join(dir, "file"), content, 0o600)
		runGit(t, dir, "add", "-A")
		runGit(t, dir, "commit", "-m", content)
	}
	commit(lib, "one")
	runGit(t, upstream, "submodule", "add", lib, "lib")
	runGit(t, upstream, "commit", "-m", "add lib")
	runGit(t, root, "clone", "--recurse-submodules", upstream, repo)
	commit(lib, "two")
	runGit(t, filepath.Join(upstream, "lib"), "pull", "origin", "main")
	runGit(t, upstream, "commit", "-am", "move lib")
	return repo, sub
}

// TestRefreshFollowsSubmodules checks what a refresh does as part of moving the
// checked-out branch when submodule.recurse is on, as a pull would.
func TestRefreshFollowsSubmodules(t *testing.T) {
	for name, edited := range map[string]bool{"clean": false, "with an edit in the way": true} {
		t.Run(name, func(t *testing.T) {
			repo, sub := newFollowEnv(t)
			runGit(t, repo, "config", "submodule.recurse", "true")
			want, wantStatus := "two", StatusUpdated
			if edited {
				want, wantStatus = "edited", StatusError
				writeFile(t, filepath.Join(sub, "file"), want, 0o600)
			}
			result := RefreshRepo(t.Context(), repo, git.DefaultRunner())
			if len(result.Branches) != 1 || result.Branches[0].Status != wantStatus {
				t.Errorf("result = %+v", result)
			}
			if edited && !strings.Contains(result.Branches[0].Detail, "submodules were not updated") {
				t.Errorf("detail = %q", result.Branches[0].Detail)
			}
			if got, err := os.ReadFile(filepath.Join(sub, "file")); err != nil || string(got) != want {
				t.Errorf("file in the submodule = %q, %v, want %q", got, err, want)
			}
		})
	}
}

// TestRefreshFetchesASkippedRemote has a remote that `git fetch --all` passes
// over, which would leave the branch "up to date".
func TestRefreshFetchesASkippedRemote(t *testing.T) {
	repo, _ := newFollowEnv(t)
	runGit(t, repo, "config", "remote.origin.skipFetchAll", "true")
	result := RefreshRepo(t.Context(), repo, git.DefaultRunner())
	if len(result.Branches) != 1 || result.Branches[0].Status != StatusUpdated {
		t.Errorf("result = %+v, want the branch updated", result)
	}
}
