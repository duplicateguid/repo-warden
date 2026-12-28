package git

// What a repository is left with when git is stopped in the middle of a
// command. sync_cancel_test.go covers stopping between two commands.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	fileSlow       = "a.slow"
	contentSlow    = "committed\n"
	contentSlowNew = "from upstream\n"
	contentSlowWIP = "edited\n"

	// smudgeHangsOnce holds the first git that writes a slow file, and
	// smudgeHangs every one.
	smudgeHangsOnce = "[ -e STARTED ] && exec cat\n: > STARTED\nsleep 60\n"
	smudgeHangs     = ": > STARTED\nsleep 60\n"
	// smudgeWaits holds git until the test lets it go on.
	smudgeWaits = ": > STARTED\nwhile [ ! -e FINISH ]; do sleep 0.02; done\nexec cat\n"
)

func setTimeout(t *testing.T, timeout *time.Duration, value time.Duration) {
	t.Helper()
	old := *timeout
	*timeout = value
	t.Cleanup(func() { *timeout = old })
}

func (e *sharedBranchEnv) read(name string) string {
	e.t.Helper()
	content, err := os.ReadFile(filepath.Join(e.mine, name))
	if err != nil {
		e.t.Errorf("reading %s: %v", name, err)
	}
	return string(content)
}

func (e *sharedBranchEnv) write(name, content string) {
	e.t.Helper()
	if err := os.WriteFile(filepath.Join(e.mine, name), []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

// commitSlowFile commits and pushes a file that goes through a filter.
func (e *sharedBranchEnv) commitSlowFile(dir, content string) {
	e.t.Helper()
	writeAndCommit(e.t, dir, ".gitattributes", "*.slow filter=slow\n", "attributes")
	writeAndCommit(e.t, dir, fileSlow, content, "slow file")
	gitRun(e.t, dir, "push", "origin", "HEAD")
}

// useSmudge has git pass a slow file it writes in mine through script. started
// appears once that happens, and creating finish ends smudgeWaits.
func (e *sharedBranchEnv) useSmudge(script string) (started, finish string) {
	e.t.Helper()
	dir := e.t.TempDir()
	started, finish = filepath.Join(dir, "started"), filepath.Join(dir, "finish")
	path := filepath.Join(dir, "smudge")
	script = strings.NewReplacer("STARTED", "'"+started+"'", "FINISH", "'"+finish+"'").Replace(script)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil { //nolint:gosec // it has to be executable
		e.t.Fatal(err)
	}
	gitRun(e.t, e.mine, "config", "filter.slow.smudge", path)
	gitRun(e.t, e.mine, "config", "filter.slow.clean", "cat")
	return started, finish
}

// TestSyncRepo_StashStoppedAfterItWasStored stops `git stash push` while it
// resets the working tree. The entry exists by then, and the changes are gone
// from the working tree.
func TestSyncRepo_StashStoppedAfterItWasStored(t *testing.T) {
	for name, terminal := range map[string]bool{"service": false, "terminal": true} {
		t.Run(name, func(t *testing.T) {
			setHasTerminal(t, terminal)
			setTimeout(t, &writeTimeout, 3*time.Second)
			e := newSharedBranchEnv(t)
			e.commitSlowFile(e.mine, contentSlow)
			e.write(fileSlow, contentSlowWIP)
			e.addWIP()
			e.useSmudge(smudgeHangsOnce)

			res, err := SyncRepo(t.Context(), e.mine)
			if err != nil || res.Status == SyncStatusSynced {
				t.Errorf("SyncRepo() = %+v, %v, want a sync that says it did not happen", res, err)
			}
			if got := e.read(fileSlow); got != contentSlowWIP {
				t.Errorf("edited file = %q, want the edit back", got)
			}
			if got := e.read(fileWIP); got != contentWIP {
				t.Errorf("untracked file = %q", got)
			}
			if stash := gitRun(t, e.mine, "stash", "list"); stash != "" {
				t.Errorf("stash left behind: %s", stash)
			}
		})
	}
}

// TestSyncRepo_StashThatCannotBeRestored has git hang each time it writes the
// file. The changes can only stay in the stash, and the user must hear it.
func TestSyncRepo_StashThatCannotBeRestored(t *testing.T) {
	setTimeout(t, &writeTimeout, 2*time.Second)
	e := newSharedBranchEnv(t)
	e.commitSlowFile(e.mine, contentSlow)
	e.write(fileSlow, contentSlowWIP)
	e.useSmudge(smudgeHangs)

	res, err := SyncRepo(t.Context(), e.mine)
	sha := gitRun(t, e.mine, "rev-parse", "refs/stash")
	if err == nil || !strings.Contains(err.Error(), sha) {
		t.Fatalf("SyncRepo() = %+v, %v, want an error that names stash %s", res, err, sha)
	}
}

// TestCancelDuringAFastForward ends the context while git writes the files of a
// fast-forward. Stopping git there would leave some of them, which look like
// the user's own changes.
func TestCancelDuringAFastForward(t *testing.T) {
	syncRepo := func(ctx context.Context, repo string) error { _, err := SyncRepo(ctx, repo); return err }
	tests := []struct {
		name   string
		update func(ctx context.Context, repo string) error
		config string
		// diverged has a local commit that a pull has to rebase or merge.
		diverged bool
	}{
		{name: "sync", update: syncRepo},
		{name: "pull", update: Pull},
		{name: "pull with a rebase", update: Pull, config: "pull.rebase=true", diverged: true},
		{name: "pull with a merge", update: Pull, config: "pull.rebase=false", diverged: true},
	}
	for _, tt := range tests {
		for name, terminal := range map[string]bool{"service": false, "terminal": true} {
			t.Run(tt.name+" in a "+name, func(t *testing.T) {
				setHasTerminal(t, terminal)
				e := newSharedBranchEnv(t)
				gitRun(t, e.mine, "checkout", "main")
				gitRun(t, e.theirs, "checkout", "main")
				e.commitSlowFile(e.theirs, contentSlowNew)
				if tt.diverged {
					writeAndCommit(t, e.mine, fileMine, "mine\n", "own change")
				}
				if key, value, ok := strings.Cut(tt.config, "="); ok {
					gitRun(t, e.mine, "config", key, value)
				}
				e.cancelDuring(tt.update)
				e.assertUpdated()
			})
		}
	}
}

// cancelDuring runs update, ends its context while git writes the slow file,
// and only then lets git go on.
func (e *sharedBranchEnv) cancelDuring(update func(ctx context.Context, repo string) error) {
	e.t.Helper()
	started, finish := e.useSmudge(smudgeWaits)
	ctx, cancel := context.WithCancel(e.t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = update(ctx, e.mine)
	}()
	waitFor(e.t, started)
	cancel()
	time.Sleep(100 * time.Millisecond)
	if err := os.WriteFile(finish, nil, 0o600); err != nil {
		e.t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(cancelBudget):
		e.t.Fatal("did not return")
	}
}

func (e *sharedBranchEnv) assertUpdated() {
	e.t.Helper()
	if status := gitRun(e.t, e.mine, "status", "--porcelain"); status != "" {
		e.t.Errorf("status = %q, want a clean working tree", status)
	}
	if got := e.read(fileSlow); got != contentSlowNew {
		e.t.Errorf("file = %q, want the update finished", got)
	}
	if IsRebaseInProgress(e.t.Context(), e.mine) {
		e.t.Error("a rebase is left in progress")
	}
}

// TestPullStoppedInARebase checks that a pull that is stopped at its deadline
// undoes the rebase it began.
func TestPullStoppedInARebase(t *testing.T) {
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "checkout", "main")
	gitRun(t, e.theirs, "checkout", "main")
	e.commitSlowFile(e.theirs, contentSlowNew)
	writeAndCommit(t, e.mine, fileMine, "mine\n", "own change")
	gitRun(t, e.mine, "config", "pull.rebase", "true")
	before := e.head()
	e.useSmudge(smudgeHangsOnce)
	setTimeout(t, &writeTimeout, 3*time.Second)
	setTimeout(t, &networkTimeout, 3*time.Second)

	if err := Pull(t.Context(), e.mine); !boundedexec.Interrupted(err) {
		t.Errorf("Pull() = %v, want the deadline", err)
	}
	if IsRebaseInProgress(t.Context(), e.mine) || e.mineCurrentBranch() != "main" || e.head() != before {
		t.Errorf("left at %s on %s, want main as it was", e.head(), e.mineCurrentBranch())
	}
}

// TestStoppedGitLeavesNoChildren checks that no process of a git that was
// stopped is left to hold a lock while the caller repairs the repository.
func TestStoppedGitLeavesNoChildren(t *testing.T) {
	for name, terminal := range map[string]bool{"service": false, "terminal": true} {
		t.Run(name, func(t *testing.T) {
			setHasTerminal(t, terminal)
			setTimeout(t, &writeTimeout, 300*time.Millisecond)
			pidFile := filepath.Join(t.TempDir(), "pid")
			// The child does not hold git's output, so nothing else waits for it.
			useFakeGit(t, "(trap 'sleep 0.3; exit' TERM; while :; do sleep 0.02; done) >/dev/null 2>&1 &\necho $! > '"+pidFile+"'\nwait\n")

			_, err := execRunner{}.Run(t.Context(), "/repo", "stash", "push")
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("Run() = %v, want the deadline", err)
			}
			content, err := os.ReadFile(pidFile)
			if err != nil {
				t.Fatal(err)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(content)))
			if err != nil {
				t.Fatal(err)
			}
			if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				t.Errorf("the child still runs (%v)", err)
			}
		})
	}
}

// halfStashRunner stores the entry of a `git stash push` but leaves the working
// tree as it was, as a git does that is stopped between the two.
type halfStashRunner struct {
	Runner
	after func()
}

func (r *halfStashRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	out, err := r.Runner.Run(ctx, repoPath, args...)
	if len(args) > 1 && args[0] == "stash" && args[1] == "push" {
		r.after()
		return out, errStopped
	}
	return out, err
}

// TestStashStoppedBeforeTheWorkingTreeIsCleared covers the untracked files that
// are both in the entry and in the working tree, where they keep it from being
// popped.
func TestStashStoppedBeforeTheWorkingTreeIsCleared(t *testing.T) {
	const later = "written later\n"
	tests := []struct {
		name string
		// now is what the untracked file holds when the changes are put back.
		now          string
		wantStranded bool
	}{
		{name: "unchanged", now: contentWIP},
		{name: "changed since", now: later, wantStranded: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newSharedBranchEnv(t)
			restore := func() {
				e.write(fileShared, contentSlowWIP)
				e.write(fileWIP, tt.now)
				e.write("path with spaces.txt", "x\n")
			}
			restore()
			e.write(fileWIP, contentWIP)
			useRunner(t, &halfStashRunner{Runner: execRunner{}, after: restore})

			res, err := SyncRepo(t.Context(), e.mine)

			var stranded *strandedError
			if errors.As(err, &stranded) != tt.wantStranded {
				t.Errorf("SyncRepo() = %+v, %v, want stranded = %v", res, err, tt.wantStranded)
			}
			if got := e.read(fileWIP); got != tt.now {
				t.Errorf("untracked file = %q, want %q", got, tt.now)
			}
			stash := gitRun(t, e.mine, "stash", "list")
			if (stash != "") != tt.wantStranded {
				t.Errorf("stash = %q", stash)
			}
			if !tt.wantStranded && (e.read(fileShared) != contentSlowWIP || e.read("path with spaces.txt") != "x\n") {
				t.Error("the other changes are not back")
			}
		})
	}
}

// TestUndoStashLeavesOtherEntriesAlone has someone else store an entry while
// ours fails.
func TestUndoStashLeavesOtherEntriesAlone(t *testing.T) {
	e := newSharedBranchEnv(t)
	e.addWIP()
	gitRun(t, e.mine, "stash", "push", "-u", "-m", "someone else's")
	if err := undoStash(t.Context(), e.mine, ""); err != nil {
		t.Errorf("undoStash() = %v", err)
	}
	if stash := gitRun(t, e.mine, "stash", "list"); stash == "" {
		t.Error("the entry was popped")
	}
}

// TestUndoStashWithoutAnAnswer checks that not knowing whether the changes were
// put away is reported and not taken for "no".
func TestUndoStashWithoutAnAnswer(t *testing.T) {
	const lookUp = testRepo + " rev-parse --verify --quiet refs/stash"
	useMock(t, newMock(map[string]resp{lookUp: {err: errStopped}}))
	var stranded *strandedError
	if err := undoStash(t.Context(), testRepo, ""); !errors.As(err, &stranded) || !errors.Is(err, errStopped) {
		t.Errorf("undoStash() = %v, want it reported", err)
	}
	if _, err := stashChanges(t.Context(), testRepo); !errors.Is(err, errStopped) {
		t.Errorf("stashChanges() = %v, want nothing stashed without knowing what was there", err)
	}
}

// TestRestoreStash covers a pop that fails at the end of a sync.
func TestRestoreStash(t *testing.T) {
	synced := &SyncResult{Status: SyncStatusSynced}
	tests := []struct {
		name         string
		popErr, err  error
		wantStranded bool
	}{
		{name: "popped"},
		{name: "stopped after a sync that went well", popErr: errStopped, wantStranded: true},
		{name: "failed after a sync that did not", popErr: errTest, err: errStopped, wantStranded: true},
		{name: "conflict after a sync that went well", popErr: errTest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{testRepo + " stash pop": {err: tt.popErr}}))
			res, err := restoreStash(t.Context(), testRepo, synced, tt.err)
			var stranded *strandedError
			if errors.As(err, &stranded) != tt.wantStranded || (tt.err != nil && !errors.Is(err, tt.err)) {
				t.Fatalf("restoreStash() = %+v, %v", res, err)
			}
			if tt.wantStranded && (res != nil || !strings.Contains(err.Error(), stashRef)) {
				t.Errorf("restoreStash() = %+v, %v, want an error that names the stash", res, err)
			}
		})
	}
}

// TestSyncRepo_CanceledWithTheChangesStranded checks that the end of the
// context does not hide where the changes are.
func TestSyncRepo_CanceledWithTheChangesStranded(t *testing.T) {
	setTimeout(t, &writeTimeout, 2*time.Second)
	e := newSharedBranchEnv(t)
	e.commitSlowFile(e.mine, contentSlow)
	e.write(fileSlow, contentSlowWIP)
	started, _ := e.useSmudge(smudgeHangs)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := SyncRepo(ctx, e.mine); done <- err }()
	waitFor(t, started)
	cancel()
	err := <-done
	sha := gitRun(t, e.mine, "rev-parse", "refs/stash")
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), sha) {
		t.Errorf("SyncRepo() = %v, want the cancellation and stash %s", err, sha)
	}
}
