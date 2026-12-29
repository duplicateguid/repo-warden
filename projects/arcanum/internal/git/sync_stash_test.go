package git

// When a sync puts uncommitted changes aside, with real git: only when HEAD has
// to move, and only what git would overwrite.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// assertNoStash checks that no stash is left, neither one of a sync nor one that
// was moved to the user's.
func (e *sharedBranchEnv) assertNoStash() {
	e.t.Helper()
	if refs := gitRun(e.t, e.mine, "for-each-ref", autoStashRefs, "refs/stash"); refs != "" {
		e.t.Errorf("stash left behind: %s", refs)
	}
}

// recordingRunner notes the commands that run in the repository dir.
type recordingRunner struct {
	Runner
	commands []string
}

func (r *recordingRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	r.commands = append(r.commands, strings.Join(args, " "))
	return r.Runner.Run(ctx, repoPath, args...)
}

func (r *recordingRunner) index(prefix string) int {
	return slices.IndexFunc(r.commands, func(command string) bool { return strings.HasPrefix(command, prefix) })
}

func TestSyncRepo_StashesOnlyWhenHeadMoves(t *testing.T) {
	t.Parallel()
	toMain := func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "checkout", "main") }
	tests := []struct {
		name       string
		setup      func(e *sharedBranchEnv)
		wantStatus string
		wantStash  bool
	}{
		{name: "default branch, current", setup: toMain, wantStatus: SyncStatusUnchanged},
		{name: "default branch, behind", setup: func(e *sharedBranchEnv) { e.advanceMain(); toMain(e) }, wantStatus: SyncStatusSynced, wantStash: true},
		{
			name: "default branch, diverged",
			setup: func(e *sharedBranchEnv) {
				e.advanceMain()
				toMain(e)
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", "own change")
			},
			wantStatus: SyncStatusSkipped,
		},
		{name: "task branch, current", setup: func(*sharedBranchEnv) {}, wantStatus: SyncStatusUnchanged},
		{
			name:       "task branch, only to push",
			setup:      func(e *sharedBranchEnv) { writeAndCommit(e.t, e.mine, fileMine, "mine\n", "own change") },
			wantStatus: SyncStatusSynced,
		},
		{name: "task branch, main has moved", setup: (*sharedBranchEnv).advanceMain, wantStatus: SyncStatusSynced, wantStash: true},
		{
			name:       "task branch, a collaborator pushed",
			setup:      func(e *sharedBranchEnv) { e.collaboratorPushes(fileTheirs, "theirs\n") },
			wantStatus: SyncStatusSynced,
			wantStash:  true,
		},
		{name: "merged branch", setup: (*sharedBranchEnv).deleteSharedBranchOnRemote, wantStatus: SyncStatusCleaned, wantStash: true},
		{
			name:       "never pushed",
			setup:      func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "checkout", "-b", "local") },
			wantStatus: SyncStatusSkipped,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			e.write(fileShared, mineEdit)
			e.addWIP()
			r := &recordingRunner{Runner: execRunner{}}
			routeRunner(t, r)

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != tt.wantStatus {
				t.Errorf("SyncRepo() = %+v, %v, want %s", res, err, tt.wantStatus)
			}
			stash := r.index("stash create")
			if (stash >= 0) != tt.wantStash {
				t.Errorf("stashed = %v, want %v", stash >= 0, tt.wantStash)
			}
			if fetch := r.index("fetch"); tt.wantStash && stash < fetch {
				t.Errorf("stashed before the fetch: %q", r.commands)
			}
			assertFile(t, e.mine, fileShared, mineEdit)
			assertFile(t, e.mine, fileWIP, contentWIP)
			e.assertNoStash()
		})
	}
}

// TestFailedPushKeepsWhatWasNotStashed has the push fail on a branch that did not
// have to move, so that the changes are in no stash when the sync backs out.
func TestFailedPushKeepsWhatWasNotStashed(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", "own change")
	e.write(fileShared, mineEdit)
	head := e.head()
	routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		return args[0] == "push", "rejected", errTest
	}})

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusFailed || !strings.Contains(res.Detail, "reverted") {
		t.Errorf("SyncRepo() = %+v, %v, want the push to fail", res, err)
	}
	if e.head() != head {
		t.Errorf("HEAD = %s, want %s", e.head(), head)
	}
	assertFile(t, e.mine, fileShared, mineEdit)
}

// TestFailedPushKeepsLaterEdits has the user edit a file that the sync brought
// in, while it pushes. Backing out must not take that edit away.
func TestFailedPushKeepsLaterEdits(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", "own change")
	e.advanceMain()
	e.write(fileShared, mineEdit)
	routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		if args[0] != "push" {
			return false, "", nil
		}
		e.write(fileMain, "edited later\n")
		return true, "rejected", errTest
	}})

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusFailed || !strings.Contains(res.Detail, "could not revert") {
		t.Errorf("SyncRepo() = %+v, %v, want it to say that the branch stays rebased", res, err)
	}
	assertFile(t, e.mine, fileMain, "edited later\n")
	assertFile(t, e.mine, fileShared, mineEdit)
	e.assertNoStash()
}

// changes describes what is not committed: which files, and their content in the
// index and in the working tree.
func (e *sharedBranchEnv) changes() string {
	e.t.Helper()
	return strings.Join([]string{
		gitRun(e.t, e.mine, "status", "--porcelain"),
		gitRun(e.t, e.mine, "diff", "--cached"),
		gitRun(e.t, e.mine, "diff"),
	}, "\n---\n")
}

// TestSyncRepo_ChangesComeBackAsTheyWere checks every kind of change, staged and
// not.
func TestSyncRepo_ChangesComeBackAsTheyWere(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	for _, name := range []string{"staged", "partly", "deleted", "removed", "renamed", "script"} {
		writeAndCommit(t, e.mine, name, name+"\n", "add "+name)
	}
	e.advanceMain()
	e.write("staged", "edited\n")
	e.write("partly", "staged edit\n")
	e.write("added", "new\n")
	gitRun(t, e.mine, "add", ".")
	e.write("partly", "staged edit\nand more\n")
	gitRun(t, e.mine, "rm", "-q", "removed")
	gitRun(t, e.mine, "mv", "renamed", "renamed to")
	if err := os.Remove(filepath.Join(e.mine, "deleted")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(e.mine, "script"), 0o755); err != nil { //nolint:gosec // the mode is what is tested
		t.Fatal(err)
	}
	e.addWIP()
	before := e.changes()

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusSynced || !e.mineHas(fileMain) {
		t.Fatalf("SyncRepo() = %+v, %v", res, err)
	}
	if after := e.changes(); after != before {
		t.Errorf("changes = %s\nwant %s", after, before)
	}
	e.assertNoStash()
}

// TestSyncRepo_UntrackedInTheWay has an untracked file, or several, where a
// tracked one belongs. A reset would delete them without a word.
func TestSyncRepo_UntrackedInTheWay(t *testing.T) {
	t.Parallel()
	const dir, inDir = "dir", "dir/file.txt"
	remove := func(e *sharedBranchEnv, name string) {
		if err := os.RemoveAll(filepath.Join(e.mine, name)); err != nil {
			e.t.Fatal(err)
		}
	}
	mkdir := func(e *sharedBranchEnv, name string) {
		if err := os.MkdirAll(filepath.Join(e.mine, name), 0o755); err != nil {
			e.t.Fatal(err)
		}
	}
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
		// precious is the file that only the user has.
		precious   string
		wantStatus string
	}{
		{
			name:       "a file replaced by a directory",
			setup:      func(e *sharedBranchEnv) { remove(e, fileShared); mkdir(e, fileShared) },
			precious:   fileShared + "/new.txt",
			wantStatus: SyncStatusSkipped,
		},
		{
			name:       "a directory replaced by a file",
			setup:      func(e *sharedBranchEnv) { remove(e, dir) },
			precious:   dir,
			wantStatus: SyncStatusSkipped,
		},
		{
			name:       "a file taken out of the index",
			setup:      func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "rm", "-q", "--cached", fileShared) },
			precious:   fileShared,
			wantStatus: SyncStatusSkipped,
		},
		{
			name:       "an ignored file in a directory that replaced a file",
			setup:      func(e *sharedBranchEnv) { remove(e, fileShared); mkdir(e, fileShared) },
			precious:   fileShared + "/ignored.log",
			wantStatus: SyncStatusSkipped,
		},
		{
			name:       "nothing in the way",
			setup:      func(e *sharedBranchEnv) { remove(e, dir); mkdir(e, dir) },
			precious:   dir + "/other.txt",
			wantStatus: SyncStatusSynced,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			writeTestFile(t, e.mine, gitIgnoreFile, "*.log\n")
			mkdir(e, dir)
			writeTestFile(t, e.mine, inDir, "tracked\n")
			gitRun(t, e.mine, "add", ".")
			gitRun(t, e.mine, "commit", "-m", "a directory")
			e.advanceMain()
			tt.setup(e)
			e.write(tt.precious, "precious\n")
			before := e.changes()

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != tt.wantStatus {
				t.Errorf("SyncRepo() = %+v, %v, want %s", res, err, tt.wantStatus)
			}
			assertFile(t, e.mine, tt.precious, "precious\n")
			if after := e.changes(); after != before {
				t.Errorf("changes = %s\nwant %s", after, before)
			}
			e.assertNoStash()
		})
	}
}

// TestSyncRepo_UntrackedFileThatTheUpdateAdds has the remote add a file that is
// there already, untracked and with other content.
func TestSyncRepo_UntrackedFileThatTheUpdateAdds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		setup      func(e *sharedBranchEnv)
		wantStatus string
	}{
		{name: "default branch", setup: func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "checkout", "main") }, wantStatus: SyncStatusSkipped},
		{name: "task branch", setup: func(*sharedBranchEnv) {}, wantStatus: SyncStatusSkipped},
		{name: "merged branch", setup: (*sharedBranchEnv).deleteSharedBranchOnRemote, wantStatus: SyncStatusCleaned},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.advanceMain()
			tt.setup(e)
			e.write(fileMain, mineEdit)
			e.write(fileShared, mineEdit)

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != tt.wantStatus || !strings.Contains(res.Detail, fileMain) {
				t.Errorf("SyncRepo() = %+v, %v, want %s naming the file", res, err, tt.wantStatus)
			}
			assertFile(t, e.mine, fileMain, mineEdit)
			assertFile(t, e.mine, fileShared, mineEdit)
			e.assertNoStash()
		})
	}
}
