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

func isStash(args []string, action string) bool {
	return len(args) > 1 && args[0] == gitSubcmdStash && args[1] == action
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

// TestStashFailsWhileASiblingStores has the push fail, storing nothing, as it
// does on a leftover index.lock, while a sync of another worktree stores its
// own entry.
func TestStashFailsWhileASiblingStores(t *testing.T) {
	e := newSharedBranchEnv(t)
	sibling := e.addSibling()
	e.write(fileShared, mineEdit)
	e.write(fileWIP, mineEdit)
	useRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		if !isStash(args, "push") {
			return false, "", nil
		}
		if _, err := stashChanges(t.Context(), sibling); err != nil {
			t.Errorf("stashing in the sibling: %v", err)
		}
		return true, "Unable to create index.lock", errTest
	}})

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusSkipped {
		t.Errorf("SyncRepo() = %+v, %v, want it skipped", res, err)
	}
	assertFile(t, e.mine, fileShared, mineEdit)
	assertFile(t, e.mine, fileWIP, mineEdit)
	if stash := gitRun(t, e.mine, "stash", "list"); strings.Count(stash, stashMessage) != 1 {
		t.Errorf("stash = %q, want the entry of the sibling", stash)
	}
}

// TestRestoreTakesItsOwnEntry has the user push onto the stash, from another
// worktree, at each step of a sync that restores its changes.
func TestRestoreTakesItsOwnEntry(t *testing.T) {
	const message = "the user's own"
	for _, step := range []string{stashList, "apply", "drop"} {
		t.Run("before "+step, func(t *testing.T) {
			e := newSharedBranchEnv(t)
			sibling := e.addSibling()
			e.write(fileShared, mineEdit)
			e.write(fileWIP, mineEdit)
			pushed := false
			useRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
				if isStash(args, step) && !pushed {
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
	const worktrees, rounds = 5, 4
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "config", "gc.auto", "0")
	dirs := make([]string, worktrees)
	for i := range dirs {
		dirs[i] = filepath.Join(t.TempDir(), "tree")
		gitRun(t, e.mine, "worktree", "add", "-b", fmt.Sprintf("tree-%d", i), dirs[i])
		writeTestFile(t, dirs[i], fileShared, dirs[i])
		writeTestFile(t, dirs[i], fileWIP, dirs[i])
	}
	var wg sync.WaitGroup
	for _, dir := range dirs {
		wg.Go(func() {
			for range rounds {
				// Git may refuse a fetch or a stash while another one holds a
				// lock. Only what becomes of the changes matters.
				_, err := SyncRepo(t.Context(), dir)
				if stranded := (*strandedError)(nil); errors.As(err, &stranded) {
					t.Errorf("sync of %s: %v", dir, err)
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
	if stash := gitRun(t, e.mine, "stash", "list"); stash != "" {
		t.Errorf("stash left behind: %s", stash)
	}
}

// TestUndoKeepsLaterEdits has the entry stored and the working tree not
// cleared, and the user edit a file before the sync puts things right. The
// stash does not have that edit, so it must not be reset away.
func TestUndoKeepsLaterEdits(t *testing.T) {
	const later = "edited later\n"
	e := newSharedBranchEnv(t)
	e.write(fileShared, mineEdit)
	useRunner(t, &halfStashRunner{Runner: execRunner{}, after: func() { e.write(fileShared, later) }})

	_, err := SyncRepo(t.Context(), e.mine)

	assertFile(t, e.mine, fileShared, later)
	sha := gitRun(t, e.mine, "rev-parse", "refs/stash")
	if err == nil || !strings.Contains(err.Error(), sha) {
		t.Errorf("SyncRepo() = %v, want an error that names stash %s", err, sha)
	}
	if got := gitRun(t, e.mine, "show", sha+":"+fileShared); got != strings.TrimSpace(mineEdit) {
		t.Errorf("stashed file = %q", got)
	}
}

// TestStashLock checks which of two uses of the stash wait for each other.
func TestStashLock(t *testing.T) {
	setTimeout(t, &stashLockWait, 50*time.Millisecond)
	tests := []struct {
		name         string
		first, then  bool
		wantBusy     bool
		canceledWait bool
	}{
		{name: "two pushes"},
		{name: "a push after a drop", first: true, wantBusy: true},
		{name: "a drop after a push", then: true, wantBusy: true},
		{name: "a canceled wait", first: true, canceledWait: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newSharedBranchEnv(t)
			sibling := e.addSibling()
			release, err := lockStash(t.Context(), e.mine, tt.first)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.canceledWait {
				time.AfterFunc(5*time.Millisecond, cancel)
				setTimeout(t, &stashLockWait, cancelBudget)
			}
			second, err := lockStash(ctx, sibling, tt.then)
			if errors.Is(err, errStashBusy) != tt.wantBusy || errors.Is(err, context.Canceled) != tt.canceledWait {
				t.Errorf("lockStash() = %v, want busy %v", err, tt.wantBusy)
			}
			if err == nil {
				second()
			}
			release()
			if again, err := lockStash(t.Context(), sibling, true); err != nil {
				t.Errorf("lockStash() = %v after the release", err)
			} else {
				again()
			}
		})
	}
}

// TestSyncWithTheStashInUse checks that a sync that cannot stash changes
// nothing, and that one that cannot drop its entry only leaves it.
func TestSyncWithTheStashInUse(t *testing.T) {
	setTimeout(t, &stashLockWait, 50*time.Millisecond)
	e := newSharedBranchEnv(t)
	e.write(fileShared, mineEdit)
	release, err := lockStash(t.Context(), e.mine, true)
	if err != nil {
		t.Fatal(err)
	}
	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil || res.Status != SyncStatusSkipped || !strings.Contains(res.Detail, errStashBusy.Error()) {
		t.Errorf("SyncRepo() = %+v, %v, want it skipped", res, err)
	}
	release()
	assertFile(t, e.mine, fileShared, mineEdit)

	release, err = lockStash(t.Context(), e.mine, false)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if res, err := SyncRepo(t.Context(), e.mine); err != nil || res.Status != SyncStatusSynced {
		t.Errorf("SyncRepo() = %+v, %v", res, err)
	}
	assertFile(t, e.mine, fileShared, mineEdit)
	if entries, err := listStash(t.Context(), e.mine); err != nil || len(entries) != 1 {
		t.Errorf("stash = %+v, %v, want the entry left", entries, err)
	}
}
