package security

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	testFixBranch    = fixBranchPrefix + "1700000000"
	testUserBranch   = "feature/mine"
	testKeepFile     = "keep.txt"
	testResumeRepoID = "resume-repo"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	base := []string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}
	if out, err := exec.Command("git", append(base, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// newRepo creates a repository with one commit in a directory with the given
// name and returns its path.
func newRepo(t *testing.T, name string) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "init", "-q")
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "init")
	return repo
}

func addWorktree(branch string) func(*testing.T, string, string) {
	return func(t *testing.T, repo, path string) {
		gitIn(t, repo, "worktree", "add", "-q", path, "-b", branch)
	}
}

func plainDir(t *testing.T, _, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func newTestFixer(t *testing.T) *Fixer {
	t.Helper()
	store := tempSecurityStore(t)
	return NewFixer(NewScanner(store, nil), store, nil)
}

// siblingCases are the things that can sit at the fix worktree's path, and
// whether Arcanum may delete them.
var siblingCases = []struct {
	name  string
	setup func(t *testing.T, repo, path string)
	owned bool
}{
	{"earlier fix worktree", addWorktree(testFixBranch), true},
	{"user's own worktree", addWorktree(testUserBranch), false},
	{"user's own worktree beside a fix worktree", func(t *testing.T, repo, path string) {
		addWorktree(testFixBranch)(t, repo, path+"-other")
		addWorktree(testUserBranch)(t, repo, path)
	}, false},
	{"symlink to another fix worktree of the repository", func(t *testing.T, repo, path string) {
		other := path + "-other"
		addWorktree(testFixBranch)(t, repo, other)
		if err := os.Symlink(other, path); err != nil {
			t.Fatal(err)
		}
	}, false},
	{"unrelated repository on a fix branch beside a fix worktree", func(t *testing.T, repo, path string) {
		addWorktree(testFixBranch)(t, repo, path+"-other")
		plainDir(t, repo, path)
		gitIn(t, path, "init", "-q", "-b", testFixBranch)
		gitIn(t, path, "commit", "-q", "--allow-empty", "-m", "init")
	}, false},
	{"plain directory", plainDir, false},
	{"unrelated repository", func(t *testing.T, repo, path string) {
		plainDir(t, repo, path)
		gitIn(t, path, "init", "-q")
	}, false},
	{"fix worktree of another repository", func(t *testing.T, _, path string) {
		addWorktree(testFixBranch)(t, newRepo(t, "other"), path)
	}, false},
	{"directory that replaced a fix worktree", func(t *testing.T, repo, path string) {
		addWorktree(testFixBranch)(t, repo, path)
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		plainDir(t, repo, path)
	}, false},
}

func writeKeepFile(t *testing.T, dir string) string {
	t.Helper()
	keep := filepath.Join(dir, testKeepFile)
	if err := os.WriteFile(keep, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	return keep
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestStepCreateWorktree_ExistingSibling(t *testing.T) {
	for _, tc := range siblingCases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newRepo(t, "repo")
			path := repo + "-security-fix"
			tc.setup(t, repo, path)
			keep := writeKeepFile(t, path)

			err := newTestFixer(t).stepCreateWorktree(context.Background(), repo, path, fixBranchPrefix+"1800000000")

			if (err == nil) != tc.owned {
				t.Fatalf("error = %v, want success = %v", err, tc.owned)
			}
			if exists(keep) == tc.owned {
				t.Errorf("old content kept = %v, want %v", exists(keep), !tc.owned)
			}
			if tc.owned && !exists(filepath.Join(path, ".git")) {
				t.Error("new worktree was not created")
			}
		})
	}
}

func TestCleanupWorktree_OnlyRemovesOwnWorktrees(t *testing.T) {
	for _, tc := range siblingCases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newRepo(t, "repo")
			path := repo + "-security-fix"
			tc.setup(t, repo, path)
			keep := writeKeepFile(t, path)

			newTestFixer(t).CleanupWorktree(repo, path)

			if exists(keep) == tc.owned {
				t.Errorf("content kept = %v, want %v", exists(keep), !tc.owned)
			}
		})
	}
}

// A refused path must not be recorded, or a later resume would run in it.
func TestBuildFixSteps_ForgetsForeignWorktree(t *testing.T) {
	repo := newRepo(t, "repo")
	path := repo + "-security-fix"
	plainDir(t, repo, path)
	job := &FixJob{worktree: path}
	steps := newTestFixer(t).buildFixSteps(context.Background(), job,
		fixStepInputs{repoPath: repo, worktreePath: path, branchName: testFixBranch}, func(string) {})

	if err := steps[0].fn(); !errors.Is(err, errForeignWorktree) {
		t.Fatalf("error = %v, want errForeignWorktree", err)
	}
	if got := job.GetWorktreePath(); got != "" {
		t.Errorf("worktree = %q, want it cleared", got)
	}
}

func TestStepCreateWorktree_HostileRepoNames(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("these names are not valid on Windows")
	}
	for _, name := range []string{"$(touch pwned)", "`touch pwned`", "it's", `say "hi"`, "with space", "a;touch pwned"} {
		t.Run(name, func(t *testing.T) {
			repo := newRepo(t, name)
			path := repo + "-security-fix"
			// The second run also takes the removal path.
			for _, branch := range []string{testFixBranch, fixBranchPrefix + "1800000000"} {
				if err := newTestFixer(t).stepCreateWorktree(context.Background(), repo, path, branch); err != nil {
					t.Fatal(err)
				}
			}
			if !exists(filepath.Join(path, ".git")) {
				t.Error("worktree was not created")
			}
			if exists(filepath.Join(repo, "pwned")) {
				t.Error("the repository name was executed")
			}
		})
	}
}

func TestIsFixWorktree_Errors(t *testing.T) {
	tests := []struct{ name, repo, path string }{
		{"missing path", t.TempDir(), filepath.Join(t.TempDir(), "missing")},
		{"not a repository", t.TempDir(), t.TempDir()},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if owned, err := isFixWorktree(context.Background(), tc.repo, tc.path); err == nil || owned {
				t.Errorf("isFixWorktree() = %v, %v; want an error", owned, err)
			}
		})
	}
}

func TestFixWorktreePaths(t *testing.T) {
	const listing = "worktree /r\nHEAD a\nbranch refs/heads/main\n\n" +
		"worktree /r fix\r\nHEAD b\r\nbranch refs/heads/" + testFixBranch + "\r\n\r\n" +
		"worktree /detached\nHEAD c\ndetached\n\n" +
		"worktree /mine\nHEAD d\nbranch refs/heads/" + testUserBranch + "\n"
	if got := fixWorktreePaths(listing); !slices.Equal(got, []string{"/r fix"}) {
		t.Errorf("fixWorktreePaths() = %q", got)
	}
}

// Resuming from a later step commits whatever is at the saved path, so it must
// be checked there too, not only by the step that creates the worktree.
func TestResumeFixAsync_ForeignWorktree(t *testing.T) {
	for _, tc := range siblingCases {
		if tc.owned {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			repo := newRepo(t, "repo")
			path := repo + "-security-fix"
			tc.setup(t, repo, path)
			keep := writeKeepFile(t, path)
			fixer := newTestFixer(t)
			if err := fixer.store.SaveFixState(&FixJobState{
				RepoID: testResumeRepoID, Status: FixFailed, Step: 4,
				WorktreePath: path, BranchName: testFixBranch,
			}); err != nil {
				t.Fatal(err)
			}

			fixer.ResumeFixAsync(testResumeRepoID, repo, "main", nil)

			state := awaitFixFailure(t, fixer)
			if state.Step != 1 || state.WorktreePath != "" {
				t.Errorf("step = %d, worktree = %q; want a refused fresh start", state.Step, state.WorktreePath)
			}
			if !strings.Contains(state.Error, errForeignWorktree.Error()) {
				t.Errorf("error = %q", state.Error)
			}
			if !exists(keep) {
				t.Error("content at the path was removed")
			}
		})
	}
}

func awaitFixFailure(t *testing.T, fixer *Fixer) *FixJobState {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		job := fixer.FixStatus(testResumeRepoID)
		if job != nil && job.IsDone() {
			state, err := fixer.store.GetFixState(testResumeRepoID)
			if err == nil && state != nil && state.Error != "" {
				return state
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("fix did not fail in time")
	return nil
}
