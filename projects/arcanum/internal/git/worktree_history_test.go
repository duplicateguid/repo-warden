package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The git commands behave as assumed against a real repository.
func TestListWorktreesHistory(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	remote := filepath.Join(root, "remote.git")
	repo := filepath.Join(root, "repo")
	linked := filepath.Join(root, "linked")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) {
		t.Helper()
		full := append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	commit := func(dir string) { git(dir, "commit", "--allow-empty", "-m", "change") }

	git(root, "init", "--bare", remote)
	git(repo, "init", "-b", "main")
	commit(repo)
	git(repo, "remote", "add", "origin", remote)
	git(repo, "push", "-u", "origin", "main")
	git(repo, "worktree", "add", "-b", "feat", linked)

	listLinked := func() WorktreeInfo {
		t.Helper()
		got, err := ListWorktrees(t.Context(), repo)
		if err != nil || len(got) != 2 {
			t.Fatalf("ListWorktrees = %+v, %v", got, err)
		}
		return got[1]
	}

	commit(linked)
	if wt := listLinked(); !wt.Unpushed || wt.Ahead != 0 || wt.RemoteGone || wt.LastCommitAt.IsZero() {
		t.Errorf("without upstream: %+v", wt)
	}
	if wt := listLinked(); wt.LastCommit.Subject != "change" || !wt.LastCommit.At.Equal(wt.LastCommitAt) {
		t.Errorf("last commit: %+v", wt.LastCommit)
	}

	git(linked, "push", "-u", "origin", "feat")
	commit(linked)
	if wt := listLinked(); !wt.Unpushed || wt.Ahead != 1 || wt.Behind != 0 || wt.Status != StatusAhead {
		t.Errorf("ahead of upstream: %+v", wt)
	}

	git(linked, "push")
	git(repo, "push", "origin", "--delete", "feat")
	if wt := listLinked(); !wt.RemoteGone || wt.Ahead != 0 {
		t.Errorf("remote branch deleted: %+v", wt)
	}
}
