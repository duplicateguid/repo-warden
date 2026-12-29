package git

// The stash is shared by the worktrees of a repository and by the user. These
// tests have someone else change it at the worst moment, with real git.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	siblingEdit = "edited in the sibling\n"
	mineEdit    = "edited in mine\n"
)

// hookRunner calls before ahead of a git command in the repository dir, and
// returns its answer instead of running the command when it has one.
type hookRunner struct {
	Runner
	dir    string
	before func(args []string) (answered bool, out string, err error)
}

func (r *hookRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	if repoPath == r.dir {
		if answered, out, err := r.before(args); answered {
			return out, err
		}
	}
	return r.Runner.Run(ctx, repoPath, args...)
}

// addSibling links a worktree to mine that has an edit and an untracked file.
func (e *sharedBranchEnv) addSibling() string {
	e.t.Helper()
	sibling := filepath.Join(e.t.TempDir(), "sibling")
	gitRun(e.t, e.mine, "worktree", "add", "-b", "sibling", sibling)
	writeTestFile(e.t, sibling, fileShared, siblingEdit)
	writeTestFile(e.t, sibling, fileWIP, siblingEdit)
	return sibling
}

func writeTestFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, dir, name, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(got) != want {
		t.Errorf("%s in %s = %q, %v, want %q", name, filepath.Base(dir), got, err, want)
	}
}

// TestUsersStashIsLeftAlone has the user push onto the stash, from another
// worktree, at each step of a sync that puts changes aside and restores them.
func TestUsersStashIsLeftAlone(t *testing.T) {
	t.Parallel()
	const message = "the user's own"
	for _, step := range []string{"stash create", "update-ref refs/", "reset --hard", "stash apply", "update-ref -d"} {
		t.Run("before "+step, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.advanceMain()
			sibling := e.addSibling()
			e.write(fileShared, mineEdit)
			e.write(fileWIP, mineEdit)
			pushed := false
			routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
				if strings.HasPrefix(strings.Join(withoutConfig(args), " "), step) && !pushed {
					pushed = true
					gitRun(t, sibling, "stash", "push", "-u", "-m", message)
				}
				return false, "", nil
			}})

			if res, err := SyncRepo(t.Context(), e.mine); err != nil || res.Status != SyncStatusSynced {
				t.Fatalf("SyncRepo() = %+v, %v", res, err)
			}

			assertFile(t, e.mine, fileShared, mineEdit)
			assertFile(t, e.mine, fileWIP, mineEdit)
			if refs := gitRun(t, e.mine, "for-each-ref", autoStashRefs); refs != "" || !pushed {
				t.Errorf("auto-stash left behind: %q", refs)
			}
			if stash := gitRun(t, sibling, "stash", "list"); stash != "stash@{0}: On sibling: "+message {
				t.Fatalf("stash = %q, want only the user's entry", stash)
			}
			gitRun(t, sibling, "stash", "pop")
			assertFile(t, sibling, fileShared, siblingEdit)
			assertFile(t, sibling, fileWIP, siblingEdit)
		})
	}
}

// TestConcurrentSyncsOfWorktrees syncs worktrees of one repository at once and
// over again, and expects each to keep its own changes.
func TestConcurrentSyncsOfWorktrees(t *testing.T) {
	t.Parallel()
	const worktrees, rounds = 5, 4
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "config", "gc.auto", "0")
	e.advanceMain()
	dirs := make([]string, worktrees)
	for i := range dirs {
		dirs[i] = filepath.Join(t.TempDir(), "tree")
		branch := fmt.Sprintf("tree-%d", i)
		gitRun(t, e.mine, "worktree", "add", "-b", branch, dirs[i])
		gitRun(t, dirs[i], "push", "-u", "origin", branch)
		writeTestFile(t, dirs[i], fileShared, dirs[i])
		writeTestFile(t, dirs[i], fileWIP, dirs[i])
	}
	var wg sync.WaitGroup
	for _, dir := range dirs {
		wg.Go(func() {
			for round := range rounds {
				// Each time there is something to rebase again.
				if round > 0 {
					gitRun(t, dir, "reset", "--soft", "origin/main~1")
				}
				// Git may refuse a fetch while another one holds a lock. Only
				// what becomes of the changes matters.
				if res, err := SyncRepo(t.Context(), dir); err == nil && res.Status == SyncStatusUnrestored {
					t.Errorf("sync of %s: %+v", dir, res)
					return
				}
			}
		})
	}
	wg.Wait()
	for _, dir := range dirs {
		assertFile(t, dir, fileShared, dir)
		assertFile(t, dir, fileWIP, dir)
	}
	e.assertNoStash()
}

// TestStashLock checks that a recovery and a sync that uses a stash keep out of
// each other's way, across worktrees, and that syncs do not wait for each other.
func TestStashLock(t *testing.T) {
	setTimeout(t, &stashLockWait, 50*time.Millisecond)
	e := newSharedBranchEnv(t)
	sibling := e.addSibling()

	release, err := holdStashes(t.Context(), e.mine)
	if err != nil {
		t.Fatal(err)
	}
	second, err := holdStashes(t.Context(), sibling)
	if err != nil {
		t.Fatalf("a second sync: %v", err)
	}
	release()
	if _, claimed := claimStashes(t.Context(), e.mine); claimed {
		t.Error("claimed while a sync uses a stash")
	}
	second()

	release, claimed := claimStashes(t.Context(), sibling)
	if !claimed {
		t.Fatal("not claimed after the release")
	}
	defer release()
	if _, err := holdStashes(t.Context(), e.mine); !errors.Is(err, errStashBusy) {
		t.Errorf("holdStashes() = %v during a recovery", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	setTimeout(t, &stashLockWait, cancelBudget)
	time.AfterFunc(100*time.Millisecond, cancel)
	if _, err := holdStashes(ctx, e.mine); !errors.Is(err, context.Canceled) {
		t.Errorf("holdStashes() = %v, want the wait canceled", err)
	}
}
