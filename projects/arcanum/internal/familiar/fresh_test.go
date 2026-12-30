package familiar

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
)

// newWorktreeRepo makes a repository in a temporary directory with a linked
// worktree on a branch just made, and returns both paths.
func newWorktreeRepo(t *testing.T) (repo, tree string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", root)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	repo, tree = filepath.Join(root, "app"), filepath.Join(root, "app-new")
	origin := filepath.Join(root, "origin.git")
	for _, args := range [][]string{
		{"init", "-q", "--bare", "-b", "main", origin},
		{"init", "-q", "-b", "main", repo},
		{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "init"},
		{"-C", repo, "remote", "add", "origin", origin},
		{"-C", repo, "push", "-q", "-u", "origin", "main"},
		{"-C", repo, "worktree", "add", "-q", "-b", "new", tree},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return repo, tree
}

func TestPruneAFreshWorktree(t *testing.T) {
	tests := []struct {
		name          string
		includeParked bool
		removed       bool
	}{
		{name: "an automatic clean-up keeps it"},
		{name: "a clean-up with parked ones takes it", includeParked: true, removed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, tree := newWorktreeRepo(t)
			pruner := Pruner{
				ListWorktrees: git.ListWorktrees,
				RemoveWorktree: func(ctx context.Context, repoPath, path string) error {
					return git.RemoveWorktree(ctx, repoPath, path, false)
				},
				Sessions:      func() (Snapshot, error) { return Snapshot{}, nil },
				Protected:     func(string) ([]string, error) { return nil, nil },
				StaleAfter:    time.Nanosecond,
				IncludeParked: tt.includeParked,
			}

			removed, skipped, err := pruner.Prune(t.Context(), repo)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(removed) == 1; got != tt.removed {
				t.Errorf("removed %v, skipped %v", removed, skipped)
			}
			if _, err := os.Stat(tree); os.IsNotExist(err) != tt.removed {
				t.Errorf("directory gone = %t, want %t", os.IsNotExist(err), tt.removed)
			}
		})
	}
}

// The wait to hold a worktree can be long. A commit made in a detached one
// meanwhile is on no branch, so removing the worktree would lose it.
func TestPruneLooksAgainOnceItHoldsTheWorktree(t *testing.T) {
	commit := []string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "work"}
	tests := []struct {
		name string
		// during is the git command run in the worktree while the hold is waited for.
		during  []string
		removed bool
	}{
		{name: "nothing happens", removed: true},
		{name: "a commit is made", during: commit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, tree := newWorktreeRepo(t)
			run := func(args ...string) {
				if out, err := exec.Command("git", append([]string{"-C", tree}, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v: %s", args, err, out)
				}
			}
			run("checkout", "-q", "--detach")
			pruner := Pruner{
				ListWorktrees: git.ListWorktrees,
				RemoveWorktree: func(ctx context.Context, repoPath, path string) error {
					return git.RemoveWorktree(ctx, repoPath, path, false)
				},
				Hold: func(string, string) (func(), error) {
					if tt.during != nil {
						run(tt.during...)
					}
					return func() {}, nil
				},
				Sessions:   func() (Snapshot, error) { return Snapshot{}, nil },
				Protected:  func(string) ([]string, error) { return nil, nil },
				StaleAfter: time.Hour,
			}

			removed, skipped, err := pruner.Prune(t.Context(), repo)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(removed) == 1; got != tt.removed {
				t.Errorf("removed %v, skipped %v", removed, skipped)
			}
			if _, err := os.Stat(tree); os.IsNotExist(err) != tt.removed {
				t.Errorf("directory gone = %t, want %t", os.IsNotExist(err), tt.removed)
			}
		})
	}
}
