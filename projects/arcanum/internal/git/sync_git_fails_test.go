package git

// What a sync says and leaves when git fails for a reason that is not the user's
// files, with real git.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	lockedDir = "locked"
	fileAdded = "added.txt"
)

// lockRef does what a git that was killed can leave behind: nobody can then write
// the ref.
func (e *sharedBranchEnv) lockRef(ref string) (unlock func()) {
	e.t.Helper()
	path := filepath.Join(e.mine, ".git", filepath.FromSlash(ref)+".lock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		e.t.Fatal(err)
	}
	return func() {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			e.t.Error(err)
		}
	}
}

// lockDir keeps git from writing to a directory.
func (e *sharedBranchEnv) lockDir() (unlock func()) {
	e.t.Helper()
	dir := filepath.Join(e.mine, lockedDir)
	chmod := func(mode os.FileMode) {
		if err := os.Chmod(dir, mode); err != nil {
			e.t.Error(err)
		}
	}
	chmod(0o555)
	e.t.Cleanup(func() { _ = os.Chmod(dir, 0o755) }) //nolint:gosec // as it was
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0o600); err == nil {
		e.t.Skip("permissions do not apply to this user")
	}
	return func() { chmod(0o755) }
}

// updateOfThree has main change a file in lockedDir and another one, and add one.
func (e *sharedBranchEnv) updateOfThree() {
	e.t.Helper()
	e.mkdir(lockedDir)
	writeAndCommit(e.t, e.mine, lockedDir+"/file.txt", "one\n", "a directory")
	e.publish()
	e.pushFromMain(func() {
		writeAndCommit(e.t, e.theirs, lockedDir+"/file.txt", "two\n", "change it")
		writeAndCommit(e.t, e.theirs, fileShared, upstreamEdit, "change another")
		writeAndCommit(e.t, e.theirs, fileAdded, upstreamEdit, "add one")
	})
}

// followPartialAdvice does what the detail of a partial update says.
func (e *sharedBranchEnv) followPartialAdvice(detail string, files ...string) {
	e.t.Helper()
	if want := "`git restore --staged --worktree --source=HEAD <file>`"; !strings.Contains(detail, want) {
		e.t.Errorf("detail = %q, want %q", detail, want)
	}
	for _, name := range files {
		if strings.HasPrefix(gitRun(e.t, e.mine, "status", "--porcelain", "--", name), "??") {
			if err := os.Remove(filepath.Join(e.mine, name)); err != nil {
				e.t.Error(err)
			}
			continue
		}
		gitRun(e.t, e.mine, "restore", "--staged", "--worktree", "--source=HEAD", name)
	}
	if status := gitRun(e.t, e.mine, "status", "--porcelain"); status != "" {
		e.t.Errorf("status after the advice = %q", status)
	}
}

// TestSyncRepo_RebaseThatDoesNotGetStarted has git fail in the first checkout of a
// rebase. What that leaves is not the user's: a commit of it would delete the
// file that the branch adds.
func TestSyncRepo_RebaseThatDoesNotGetStarted(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		lock func(e *sharedBranchEnv) (unlock func())
		want []string
		says string
	}{
		{
			name: "a directory that cannot be written", lock: (*sharedBranchEnv).lockDir,
			want: []string{fileMine, fileShared, fileAdded}, says: "Permission denied",
		},
		{
			// Git has written the index by then.
			name: "HEAD locked", lock: func(e *sharedBranchEnv) func() { return e.lockRef("HEAD") },
			want: []string{fileAdded, lockedDir + "/file.txt", fileMine, fileShared}, says: "HEAD",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.updateOfThree()
			e.ownCommit()
			head := e.head()
			unlock := tt.lock(e)

			res := e.assertBlockedSomewhere(SyncBlockPartial, tt.want...)

			unlock()
			if e.head() != head {
				t.Errorf("HEAD = %s, want %s", e.head(), head)
			}
			if !strings.Contains(res.Detail, tt.says) {
				t.Errorf("detail = %q, want what git said: %q", res.Detail, tt.says)
			}
			e.followPartialAdvice(res.Detail, tt.want...)
			e.assertSynced(SyncStatusSynced)
			assertFile(t, e.mine, fileMine, "mine\n")
			assertFile(t, e.mine, fileShared, upstreamEdit)
		})
	}
}

// TestSyncRepo_AbortThatFailsPartWay has a lock on the branch, so that git can
// neither end the rebase nor go back: the abort removes the state of the rebase
// and leaves HEAD detached.
func TestSyncRepo_AbortThatFailsPartWay(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.ownCommit()
	e.pushToMain(fileShared, upstreamEdit)
	head := e.head()
	unlock := e.lockRef("refs/heads/" + sharedBranch)

	res := e.assertSynced(SyncStatusFailed)

	unlock()
	if IsRebaseInProgress(t.Context(), e.mine) {
		t.Skip("this git keeps the rebase in progress")
	}
	if strings.Contains(res.Detail, "auto-aborted") || !strings.Contains(res.Detail, "`git checkout "+sharedBranch+"`") || !strings.Contains(res.Detail, ".lock") {
		t.Errorf("detail = %q, want it to say that the abort failed, why, and the way back", res.Detail)
	}
	gitRun(t, e.mine, "checkout", sharedBranch)
	if status := gitRun(t, e.mine, "status", "--porcelain"); status != "" || e.head() != head {
		t.Errorf("at %s with status %q, want %s and nothing changed", e.head(), status, head)
	}
	e.assertSynced(SyncStatusSynced)
}

// TestSyncRepo_FastForwardThatCannotMoveTheBranch has git write the files and the
// index before it finds out.
func TestSyncRepo_FastForwardThatCannotMoveTheBranch(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.updateOfThree()
	e.toMain()
	unlock := e.lockRef("refs/heads/main")
	files := []string{fileAdded, lockedDir + "/file.txt", fileShared}

	res := e.assertBlockedSomewhere(SyncBlockPartial, files...)

	unlock()
	e.followPartialAdvice(res.Detail, files...)
	e.assertSynced(SyncStatusSynced)
}

// TestSyncRepo_FileSavedJustBeforeTheMerge has the user save a file after the
// check. Git refuses, and the file must not be taken for one of git's.
func TestSyncRepo_FileSavedJustBeforeTheMerge(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, file string
		want       SyncBlockReason
	}{
		{name: "one that the update adds", file: fileAdded, want: SyncBlockInTheWay},
		{name: "one that the update changes", file: fileShared, want: SyncBlockUncommitted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.updateOfThree()
			e.toMain()
			routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
				if withoutConfig(args)[0] == "merge" {
					e.write(tt.file, mineEdit)
				}
				return false, "", nil
			}})

			e.assertBlockedSomewhere(tt.want, tt.file)

			assertFile(t, e.mine, tt.file, mineEdit)
		})
	}
}

// TestSyncRepo_SkipWorktreeEditStopsARebase has the new base change a file whose
// edit git was told to leave alone. Git refuses to start.
func TestSyncRepo_SkipWorktreeEditStopsARebase(t *testing.T) {
	t.Parallel()
	for name, update := range map[string]func(e *sharedBranchEnv, name, content string){
		"on the default branch": (*sharedBranchEnv).pushToMain,
		"on the remote branch":  (*sharedBranchEnv).collaboratorPushes,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.ownCommit()
			update(e, fileShared, upstreamEdit)
			gitRun(t, e.mine, "update-index", "--skip-worktree", fileShared)
			e.write(fileShared, mineEdit)

			e.assertBlocked(SyncBlockHidden, fileShared)
		})
	}
}

// TestSyncRepo_NothingToBringInButAMerge has the default branch merged into the
// branch. A rebase would only flatten that, which can wait.
func TestSyncRepo_NothingToBringInButAMerge(t *testing.T) {
	t.Parallel()
	for name, pushed := range map[string]bool{"pushed": true, "not pushed": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.ownCommit()
			e.advanceMain()
			gitRun(t, e.mine, "fetch")
			gitRun(t, e.mine, "merge", "--no-edit", "origin/main")
			want := SyncStatusSynced
			if pushed {
				gitRun(t, e.mine, "push", "origin", sharedBranch)
				want = SyncStatusUnchanged
			}
			e.write(fileShared, mineEdit)
			head := e.head()

			e.assertSynced(want)

			if e.head() != head || e.remoteSHA() != head {
				t.Errorf("HEAD = %s, remote = %s, want both at %s", e.head(), e.remoteSHA(), head)
			}
			assertFile(t, e.mine, fileShared, mineEdit)
		})
	}
}

// TestSyncRepo_FastForwardStoppedPartWay has a directory that git cannot write
// to, which it finds out once it has written other files.
func TestSyncRepo_FastForwardStoppedPartWay(t *testing.T) {
	t.Parallel()
	const locked, added = "locked", "added.txt"
	e := newSharedBranchEnv(t)
	e.mkdir(locked)
	writeAndCommit(t, e.mine, locked+"/file.txt", "one\n", "a directory")
	e.publish()
	e.pushFromMain(func() {
		writeAndCommit(t, e.theirs, locked+"/file.txt", "two\n", "change it")
		writeAndCommit(t, e.theirs, fileShared, upstreamEdit, "change another")
		writeAndCommit(t, e.theirs, added, upstreamEdit, "add one")
	})
	dir := filepath.Join(e.mine, locked)
	if err := os.Chmod(dir, 0o555); err != nil { //nolint:gosec // it has to be readable
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) }) //nolint:gosec // as it was
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0o600); err == nil {
		t.Skip("permissions do not apply to this user")
	}
	head := e.head()

	res := e.assertBlockedSomewhere(SyncBlockPartial, fileShared, added)

	if e.head() != head {
		t.Errorf("HEAD = %s, want %s", e.head(), head)
	}
	for _, want := range []string{"git restore --staged", "delete the new ones (" + added + ")", "Permission denied"} {
		if !strings.Contains(res.Detail, want) {
			t.Errorf("detail = %q, want %q", res.Detail, want)
		}
	}
	// What the detail says to do.
	if err := os.Chmod(dir, 0o755); err != nil { //nolint:gosec // as it was
		t.Fatal(err)
	}
	gitRun(t, e.mine, "restore", "--staged", "--worktree", "--source=HEAD", fileShared)
	if err := os.Remove(filepath.Join(e.mine, added)); err != nil {
		t.Fatal(err)
	}
	e.assertSynced(SyncStatusSynced)
}

// TestSyncRepo_AbortThatFails has git unable to end a rebase that conflicts. The
// sync must not reset the working tree in its place.
func TestSyncRepo_AbortThatFails(t *testing.T) {
	t.Parallel()
	for name, upstream := range map[string]func(e *sharedBranchEnv){
		"onto the default branch":       func(e *sharedBranchEnv) { e.pushToMain(fileMine, upstreamEdit) },
		"onto the branch on the remote": func(e *sharedBranchEnv) { e.collaboratorPushes(fileMine, upstreamEdit) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.ownCommit()
			upstream(e)
			r := &failingRunner{Runner: execRunner{}, prefixes: []string{"rebase --abort", "reset"}}
			routeRunner(t, r)

			res := e.assertSynced(SyncStatusFailed)

			if !strings.Contains(res.Detail, "git rebase --abort") {
				t.Errorf("detail = %q, want it to say how to end the rebase", res.Detail)
			}
			if !IsRebaseInProgress(t.Context(), e.mine) {
				t.Error("the rebase was ended")
			}
		})
	}
}

// TestFastForwardErrors has a question fail that is asked to explain a refusal.
// Not knowing the reason must not read as there being none.
func TestFastForwardErrors(t *testing.T) {
	refused := func(args []string) bool { return withoutConfig(args)[0] == "merge" }
	for _, question := range []string{"status --porcelain=v2 -z", "ls-files -v"} {
		t.Run(question, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.advanceMain()
			e.toMain()
			gitRun(t, e.mine, "fetch")
			merged := false
			routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
				merged = merged || refused(args)
				fail := refused(args) || merged && strings.HasPrefix(strings.Join(args, " "), question)
				return fail, "", errTest
			}})

			err := FastForward(t.Context(), e.mine, "main", "origin/main")

			if stopped := (*BlockedError)(nil); !errors.Is(err, errTest) || errors.As(err, &stopped) {
				t.Errorf("FastForward() = %v, want the failed question", err)
			}
		})
	}
}

// TestMayHaveWritten covers what is at a path after an update that failed.
func TestMayHaveWritten(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "config", "core.autocrlf", "true")
	writeAndCommit(t, e.mine, fileMine, "one\ntwo\n", ownChange)
	u := &fileUpdate{repoPath: e.mine, ref: gitRefHead}
	e.mkdir("dir")
	if err := os.Symlink("elsewhere", filepath.Join(e.mine, "link")); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, file string
		content    string
		want       bool
	}{
		{name: "the file of the update, as git writes it here", file: fileMine, content: "one\r\ntwo\r\n", want: true},
		{name: "cut off", file: fileMine, content: "one\r", want: true},
		{name: "of the user", file: fileMine, content: "mine\r\n"},
		{name: "more than the update has", file: fileMine, content: "one\r\ntwo\r\nthree\r\n"},
		{name: "not in the update", file: "other", content: "x", want: true},
		{name: "gone", file: "nowhere", want: true},
		{name: "a link", file: "link", want: true},
		{name: "a directory", file: "dir"},
	}
	for _, tt := range tests {
		if tt.content != "" {
			writeTestFile(t, e.mine, tt.file, tt.content)
		}
		if got := u.mayHaveWritten(t.Context(), tt.file); got != tt.want {
			t.Errorf("%s: mayHaveWritten() = %v, want %v", tt.name, got, tt.want)
		}
	}
}
