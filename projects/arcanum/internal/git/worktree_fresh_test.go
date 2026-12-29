package git

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const (
	freshUntracked = "notes.txt"
	freshOrigin    = "origin/main"
)

// freshRepo makes a repository with one commit on main, pushed to a bare
// origin, and returns it with the path a test adds its worktree at.
func freshRepo(t *testing.T) (repo, tree string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo, _ = realRepoWithWorktree(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	realGit(t, repo, "init", "-q", "--bare", "-b", "main", origin)
	realGit(t, repo, "remote", "add", "origin", origin)
	realGit(t, repo, "push", "-q", "-u", "origin", "main")
	return repo, filepath.Join(filepath.Dir(repo), "app-new")
}

func addBranch(t *testing.T, repo, tree string, from ...string) {
	t.Helper()
	realGit(t, repo, append([]string{"worktree", "add", "-q", "-b", "new", tree}, from...)...)
}

func commitIn(t *testing.T, dir string) {
	t.Helper()
	realGit(t, dir, "commit", "-q", "--allow-empty", "-m", "work")
}

func TestListWorktreesFresh(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(t *testing.T, repo, tree string)
		fresh  bool
		merged bool
	}{
		{"just made", func(t *testing.T, repo, tree string) { addBranch(t, repo, tree) }, true, true},
		{"the default branch moved on since", func(t *testing.T, repo, tree string) {
			addBranch(t, repo, tree)
			commitIn(t, repo)
		}, true, true},
		{"made from a remote branch, which is its upstream", func(t *testing.T, repo, tree string) {
			addBranch(t, repo, tree, "--track", freshOrigin)
		}, true, true},
		{"committed, then merged", func(t *testing.T, repo, tree string) {
			addBranch(t, repo, tree)
			commitIn(t, tree)
			realGit(t, repo, "merge", "-q", "--ff-only", "new")
		}, false, true},
		{"committed, not merged", func(t *testing.T, repo, tree string) {
			addBranch(t, repo, tree)
			commitIn(t, tree)
		}, false, false},
		{"pushed, so that it tracks its own copy", func(t *testing.T, repo, tree string) {
			addBranch(t, repo, tree)
			realGit(t, tree, "push", "-q", "-u", "origin", "new")
		}, false, true},
		{"reflog missing", func(t *testing.T, repo, tree string) {
			addBranch(t, repo, tree)
			if err := os.Remove(filepath.Join(repo, ".git", "logs", "refs", "heads", "new")); err != nil {
				t.Fatal(err)
			}
		}, false, true},
		{"the only reflog entry left is a commit", func(t *testing.T, repo, tree string) {
			addBranch(t, repo, tree)
			commitIn(t, tree)
			realGit(t, repo, "merge", "-q", "--ff-only", "new")
			realGit(t, repo, "reflog", "delete", "refs/heads/new@{1}")
		}, false, true},
		{"detached", func(t *testing.T, repo, tree string) {
			realGit(t, repo, "worktree", "add", "-q", "--detach", tree)
		}, false, true},
		{"an untracked file", func(t *testing.T, repo, tree string) {
			addBranch(t, repo, tree)
			if err := os.WriteFile(filepath.Join(tree, freshUntracked), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, tree := freshRepo(t)
			tt.setup(t, repo, tree)
			wt := linkedWorktree(t, repo, tree)
			if wt.Fresh != tt.fresh || wt.Merged != tt.merged {
				t.Errorf("fresh, merged = %t, %t, want %t, %t (%+v)", wt.Fresh, wt.Merged, tt.fresh, tt.merged, wt)
			}
		})
	}
}

func TestFreshBranchInDoubt(t *testing.T) {
	const (
		wt        = "/wt"
		reflogKey = wt + " reflog show --format=%gs refs/heads/x --"
		refKey    = wt + " for-each-ref --format=%(upstream:remoteref) refs/heads/x"
		created   = "branch: Created from HEAD"
	)
	failed := errors.New("boom")

	tests := []struct {
		name     string
		branch   string
		reflog   resp
		upstream resp
		want     bool
	}{
		{"created, another upstream", "x", resp{output: created}, resp{output: "refs/heads/main"}, true},
		{"detached", "", resp{output: created}, resp{}, false},
		{"reflog fails", "x", resp{output: created, err: failed}, resp{}, false},
		{"no reflog", "x", resp{}, resp{}, false},
		{"two entries", "x", resp{output: "commit: a\n" + created}, resp{}, false},
		{"upstream unreadable", "x", resp{output: created}, resp{err: failed}, false},
		{"own upstream", "x", resp{output: created}, resp{output: "refs/heads/x"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{reflogKey: tt.reflog, refKey: tt.upstream}))
			if got := freshBranch(t.Context(), wt, tt.branch, freshOrigin); got != tt.want {
				t.Errorf("freshBranch = %t, want %t", got, tt.want)
			}
		})
	}
}

// Without an upstream there is nothing to ask about it.
func TestFreshBranchWithoutUpstream(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		"/wt reflog show --format=%gs refs/heads/x --": {output: "branch: Created from HEAD"},
	}))
	if !freshBranch(t.Context(), "/wt", "x", "") {
		t.Error("a branch that was only created is not fresh")
	}
}
