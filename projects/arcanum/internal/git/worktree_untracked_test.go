package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const (
	untrackedFile   = "notes.txt"
	untrackedBranch = "feature"
)

// realGit runs git in dir against a real repository, failing the test on an
// error.
func realGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	base := []string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}
	if out, err := exec.Command("git", append(base, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// realRepoWithWorktree makes a repository whose user hides untracked files,
// with one linked worktree. It
// returns the paths of both, with symlinks resolved as git prints them.
func realRepoWithWorktree(t *testing.T) (repo, tree string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	useRunner(t, execRunner{})
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo = filepath.Join(root, "app")
	tree = filepath.Join(root, "app-feature")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	realGit(t, repo, "init", "-q", "-b", "main")
	realGit(t, repo, "commit", "-q", "--allow-empty", "-m", "init")
	realGit(t, repo, "config", showUntrackedFiles, "no")
	realGit(t, repo, "worktree", "add", "-q", tree, "-b", untrackedBranch)
	return repo, tree
}

func useRunner(t *testing.T, r Runner) {
	t.Helper()
	old := DefaultRunner()
	SetRunner(r)
	t.Cleanup(func() { SetRunner(old) })
}

func linkedWorktree(t *testing.T, repo, tree string) WorktreeInfo {
	t.Helper()
	worktrees, err := ListWorktrees(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, wt := range worktrees {
		if wt.Path == tree {
			return wt
		}
	}
	t.Fatalf("%s is not among %+v", tree, worktrees)
	return WorktreeInfo{}
}

// With status.showUntrackedFiles=no, git reports a worktree that holds only
// untracked files as clean and removes it without --force. Both the listing
// and the removal must see the files anyway.
func TestUntrackedFilesCountDespiteUserConfig(t *testing.T) {
	repo, tree := realRepoWithWorktree(t)
	file := filepath.Join(tree, untrackedFile)
	if err := os.WriteFile(file, []byte("not committed anywhere"), 0o600); err != nil {
		t.Fatal(err)
	}

	wt := linkedWorktree(t, repo, tree)
	if wt.UncommittedChanges != 1 || wt.Status != StatusUncommitted {
		t.Errorf("untracked file not counted: changes %d, status %q", wt.UncommittedChanges, wt.Status)
	}

	if err := RemoveWorktree(t.Context(), repo, tree, false); err == nil {
		t.Error("a worktree with an untracked file was removed without force")
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("the untracked file is gone: %v", err)
	}

	if err := RemoveWorktree(t.Context(), repo, tree, true); err != nil {
		t.Fatalf("forced removal: %v", err)
	}
	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Errorf("the worktree is still there: %v", err)
	}
}

func TestRemoveCleanWorktreeInRealRepository(t *testing.T) {
	repo, tree := realRepoWithWorktree(t)
	if wt := linkedWorktree(t, repo, tree); wt.UncommittedChanges != 0 {
		t.Fatalf("a fresh worktree is dirty: %+v", wt)
	}
	if err := RemoveWorktree(t.Context(), repo, tree, false); err != nil {
		t.Fatalf("RemoveWorktree: %v", err)
	}
	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Errorf("the worktree is still there: %v", err)
	}
}

func TestRemoveLockedWorktreeInRealRepository(t *testing.T) {
	repo, tree := realRepoWithWorktree(t)
	realGit(t, repo, gitSubcmdWorktree, "lock", "--reason", "in use", tree)
	if err := os.WriteFile(filepath.Join(tree, "notes.txt"), []byte("draft"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RemoveWorktree(t.Context(), repo, tree, false); err == nil {
		t.Fatal("a locked worktree was removed without force")
	}
	if _, err := os.Stat(tree); err != nil {
		t.Fatalf("the refused removal touched the worktree: %v", err)
	}
	if err := RemoveWorktree(t.Context(), repo, tree, true); err != nil {
		t.Fatalf("RemoveWorktree with force: %v", err)
	}
	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Errorf("the worktree is still there: %v", err)
	}
}
