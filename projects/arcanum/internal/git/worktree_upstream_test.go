package git

import (
	"os"
	"path/filepath"
	"testing"
)

// A pushed branch is told from one without an upstream and from one ahead of
// it, and untracked files still show with status.showUntrackedFiles=no.
func TestWorktreeUpstream(t *testing.T) {
	repo, tree := realRepoWithWorktree(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	realGit(t, repo, "init", "-q", "--bare", origin)
	realGit(t, repo, "remote", "add", "origin", origin)

	if wt := linkedWorktree(t, repo, tree); wt.HasUpstream {
		t.Errorf("a branch never pushed has an upstream: %+v", wt)
	}

	realGit(t, tree, "push", "-q", "-u", "origin", untrackedBranch)
	if wt := linkedWorktree(t, repo, tree); !wt.HasUpstream || wt.Ahead != 0 || wt.Unpushed || wt.UncommittedChanges != 0 {
		t.Errorf("a pushed branch: %+v", wt)
	}

	if err := os.WriteFile(filepath.Join(tree, untrackedFile), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if wt := linkedWorktree(t, repo, tree); wt.UncommittedChanges != 1 {
		t.Errorf("the untracked file is not counted: %+v", wt)
	}

	realGit(t, tree, "add", untrackedFile)
	realGit(t, tree, "commit", "-q", "-m", "more")
	if wt := linkedWorktree(t, repo, tree); wt.Ahead != 1 || !wt.Unpushed {
		t.Errorf("a branch ahead of its upstream: %+v", wt)
	}
}
