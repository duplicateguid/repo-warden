package git

import (
	"os"
	"path/filepath"
	"testing"
)

// realRepo creates a repository with one commit and returns its path.
func realRepo(t *testing.T) string {
	t.Helper()
	isolateGitEnv(t)
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", "file.txt")
	gitRun(t, repo, "commit", "-q", "-m", "initial")
	return repo
}

// These run real git: a mocked runner cannot show how git parses an argument.

func TestAmendKeepsOptionLikeMessageAsText(t *testing.T) {
	for _, message := range []string{"--no-edit", "--author=Evil <evil@example.com>", "-m", "--"} {
		t.Run(message, func(t *testing.T) {
			repo := realRepo(t)
			if err := Amend(t.Context(), repo, message); err != nil {
				t.Fatalf("Amend: %v", err)
			}
			if got := gitRun(t, repo, "log", "-1", "--format=%an|%s"); got != testUserName+"|"+message {
				t.Errorf("commit = %q, want the message stored verbatim", got)
			}
		})
	}
}

func TestRemoveWorktreeTreatsOptionLikePathAsPath(t *testing.T) {
	const name = "--force"
	repo := realRepo(t)
	gitRun(t, repo, "worktree", "add", "-q", "-b", "feature", "--", name)

	if err := RemoveWorktree(t.Context(), repo, name, false); err != nil {
		t.Fatalf("RemoveWorktree: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, name)); !os.IsNotExist(err) {
		t.Errorf("worktree still present: %v", err)
	}
}
