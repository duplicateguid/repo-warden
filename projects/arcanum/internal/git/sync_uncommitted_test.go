package git

// What a sync does with changes that are not committed, with real git.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// ownCommit gives mine a commit that its branch on the remote lacks.
func (e *sharedBranchEnv) ownCommit() {
	e.t.Helper()
	writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
}

// TestSyncRepo_WithUncommittedChanges has one edited file that no update
// changes, and one that git does not track.
func TestSyncRepo_WithUncommittedChanges(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
		// clean and dirty are the results without and with the edit.
		clean, dirty string
		// movesFirst is for a fast-forward that goes ahead of the block.
		movesFirst bool
	}{
		{name: "default branch, current", setup: (*sharedBranchEnv).toMain, clean: SyncStatusUnchanged, dirty: SyncStatusUnchanged},
		{
			name:  "default branch, behind",
			setup: func(e *sharedBranchEnv) { e.advanceMain(); e.toMain() },
			clean: SyncStatusSynced, dirty: SyncStatusSynced,
		},
		{
			name:  "default branch, diverged",
			setup: func(e *sharedBranchEnv) { e.advanceMain(); e.toMain(); e.ownCommit() },
			clean: SyncStatusSkipped, dirty: SyncStatusSkipped,
		},
		{name: "task branch, current", setup: func(*sharedBranchEnv) {}, clean: SyncStatusUnchanged, dirty: SyncStatusUnchanged},
		{
			name:  "task branch, behind its branch on the remote",
			setup: func(e *sharedBranchEnv) { e.collaboratorPushes(fileTheirs, "theirs\n") },
			clean: SyncStatusSynced, dirty: SyncStatusSynced,
		},
		{name: "task branch, behind the default branch", setup: (*sharedBranchEnv).advanceMain, clean: SyncStatusSynced, dirty: SyncStatusSynced},
		{name: "task branch, only to push", setup: (*sharedBranchEnv).ownCommit, clean: SyncStatusSynced, dirty: SyncStatusSynced},
		{
			name:  "task branch, commits to replay onto the default branch",
			setup: func(e *sharedBranchEnv) { e.ownCommit(); e.advanceMain() },
			clean: SyncStatusSynced, dirty: SyncStatusBlocked,
		},
		{
			name:  "task branch, commits to replay onto its branch on the remote",
			setup: func(e *sharedBranchEnv) { e.ownCommit(); e.collaboratorPushes(fileTheirs, "theirs\n") },
			clean: SyncStatusSynced, dirty: SyncStatusBlocked,
		},
		{
			name:  "task branch, a fast-forward and then commits to replay",
			setup: func(e *sharedBranchEnv) { e.collaboratorPushes(fileTheirs, "theirs\n"); e.advanceMain() },
			clean: SyncStatusSynced, dirty: SyncStatusBlocked, movesFirst: true,
		},
		{name: "merged branch", setup: (*sharedBranchEnv).deleteSharedBranchOnRemote, clean: SyncStatusCleaned, dirty: SyncStatusBlocked},
		{
			name:  "never pushed",
			setup: func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "checkout", "-b", "local") },
			clean: SyncStatusSkipped, dirty: SyncStatusSkipped,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name+", clean", func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			e.addWIP()
			e.assertSynced(tt.clean)
			assertFile(t, e.mine, fileWIP, contentWIP)
		})
		t.Run(tt.name+", dirty", func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			e.write(fileShared, mineEdit)
			e.addWIP()
			before := e.changes()

			switch {
			case tt.movesFirst:
				e.assertBlockedSomewhere(SyncBlockUncommitted, fileShared)
				if e.head() != e.remoteSHA() {
					t.Errorf("HEAD = %s, want the fast-forward to %s kept", e.head(), e.remoteSHA())
				}
			case tt.dirty == SyncStatusBlocked:
				e.assertBlocked(SyncBlockUncommitted, fileShared)
			default:
				e.assertSynced(tt.dirty)
			}

			if after := e.changes(); after != before {
				t.Errorf("changes = %s\nwant %s", after, before)
			}
			e.assertNoStash()
			if tt.dirty != SyncStatusBlocked {
				return
			}
			gitRun(t, e.mine, "checkout", "--", fileShared)
			e.assertSynced(tt.clean)
		})
	}
}

// TestSyncRepo_CommittingUnblocksIt is the other way out of a block.
func TestSyncRepo_CommittingUnblocksIt(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.ownCommit()
	e.advanceMain()
	e.write(fileShared, mineEdit)
	e.assertBlocked(SyncBlockUncommitted, fileShared)

	gitRun(t, e.mine, "commit", "-am", "the edit")

	e.assertSynced(SyncStatusSynced)
	assertFile(t, e.mine, fileShared, mineEdit)
	if e.remoteSHA() != e.head() {
		t.Error("the branch was not pushed")
	}
}

// TestSyncRepo_UpdateOfAnEditedFile has the update change the file that the user
// edited, so that git refuses the fast-forward.
func TestSyncRepo_UpdateOfAnEditedFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
	}{
		{name: "default branch", setup: func(e *sharedBranchEnv) { e.pushToMain(fileShared, upstreamEdit); e.toMain() }},
		{name: "task branch, from the default branch", setup: func(e *sharedBranchEnv) { e.pushToMain(fileShared, upstreamEdit) }},
		{name: "task branch, from the remote", setup: func(e *sharedBranchEnv) { e.collaboratorPushes(fileShared, upstreamEdit) }},
	}
	for _, tt := range tests {
		for _, staged := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, staged %v", tt.name, staged), func(t *testing.T) {
				t.Parallel()
				e := newSharedBranchEnv(t)
				tt.setup(e)
				e.write(fileShared, mineEdit)
				if staged {
					gitRun(t, e.mine, "add", fileShared)
				}
				e.assertBlocked(SyncBlockUncommitted, fileShared)
			})
		}
	}
}

// TestSyncRepo_KindsOfChangesThatStopARebase has each kind of change to a tracked
// file. A rebase starts with none of them.
func TestSyncRepo_KindsOfChangesThatStopARebase(t *testing.T) {
	t.Parallel()
	const spaced = "new file.txt"
	tests := []struct {
		name   string
		change func(e *sharedBranchEnv)
		want   []string
	}{
		{name: "deleted", change: func(e *sharedBranchEnv) { _ = os.Remove(filepath.Join(e.mine, fileShared)) }, want: []string{fileShared}},
		{name: "removed", change: func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "rm", "-q", fileShared) }, want: []string{fileShared}},
		{name: "renamed", change: func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "mv", fileShared, spaced) }, want: []string{spaced, fileShared}},
		{name: "added", change: func(e *sharedBranchEnv) { e.write(spaced, "x\n"); gitRun(e.t, e.mine, "add", spaced) }, want: []string{spaced}},
		{name: "to be added", change: func(e *sharedBranchEnv) { e.write(spaced, "x\n"); gitRun(e.t, e.mine, "add", "-N", spaced) }, want: []string{spaced}},
		{
			name: "mode only",
			change: func(e *sharedBranchEnv) {
				if err := os.Chmod(filepath.Join(e.mine, fileShared), 0o755); err != nil { //nolint:gosec // the mode is what is tested
					e.t.Fatal(err)
				}
			},
			want: []string{fileShared},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.ownCommit()
			e.advanceMain()
			tt.change(e)
			e.assertBlocked(SyncBlockUncommitted, tt.want...)
		})
	}
}

// TestSyncRepo_UsersAutoStashStaysOut has a setting by which git would stash by
// itself.
func TestSyncRepo_UsersAutoStashStaysOut(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "config", "rebase.autoStash", "true")
	e.ownCommit()
	e.advanceMain()
	// The edit is made after the check, so that git gets to see it.
	r := &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		if withoutConfig(args)[0] == gitSubcmdRebase {
			e.write(fileShared, mineEdit)
		}
		return false, "", nil
	}}
	routeRunner(t, r)
	head := e.head()

	e.assertBlockedSomewhere(SyncBlockUncommitted, fileShared)

	if e.head() != head {
		t.Errorf("HEAD = %s, want %s", e.head(), head)
	}
	assertFile(t, e.mine, fileShared, mineEdit)
}

// TestSyncRepo_BranchWithAnEqualsSign has a name that git's -c cannot turn a
// setting off for.
func TestSyncRepo_BranchWithAnEqualsSign(t *testing.T) {
	t.Parallel()
	const branch = "fix/a=b"
	for _, option := range []string{"", "-s ours"} {
		t.Run("options "+option, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			gitRun(t, e.mine, "checkout", "-b", branch)
			gitRun(t, e.mine, "push", "-u", "origin", branch)
			e.advanceMain()
			if option == "" {
				e.assertSynced(SyncStatusSynced)
				assertFile(t, e.mine, fileMain, "main\n")
				return
			}
			gitRun(t, e.mine, "config", "branch."+branch+".mergeOptions", option)
			before := e.snapshot()

			res := e.assertSynced(SyncStatusSkipped)

			if !strings.Contains(res.Detail, "branch."+branch+".mergeOptions") {
				t.Errorf("detail = %q, want it to name the setting", res.Detail)
			}
			if after := e.snapshot(); after != before {
				t.Errorf("after the sync:\n%s\nwant:\n%s", after, before)
			}
		})
	}
}

// TestSyncRepo_MergedBranchThatUntrackedAFile has a pull request that stopped
// tracking a file, which the user still has. The local default branch, not
// updated since, tracks it.
func TestSyncRepo_MergedBranchThatUntrackedAFile(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.toMain()
	writeAndCommit(t, e.mine, fileEnv, "committed\n", "add "+fileEnv)
	gitRun(t, e.mine, "push", "origin", "main")
	gitRun(t, e.mine, "checkout", sharedBranch)
	gitRun(t, e.mine, "merge", "--ff-only", "main")
	writeTestFile(t, e.mine, gitIgnoreFile, fileEnv+"\n")
	gitRun(t, e.mine, "add", gitIgnoreFile)
	e.untrack(e.mine, fileEnv)
	gitRun(t, e.mine, "push", "origin", "HEAD:main", "HEAD:"+sharedBranch)
	e.deleteSharedBranchOnRemote()
	e.write(fileEnv, envEdit)
	// A prune must not take the default branch away.
	gitRun(t, e.mine, "config", "fetch.prune", "true")

	e.assertSynced(SyncStatusCleaned)

	assertFile(t, e.mine, fileEnv, envEdit)
	if e.mineCurrentBranch() != "main" || e.head() != gitRun(t, e.mine, "rev-parse", "origin/main") {
		t.Errorf("on %s at %s, want main up to date", e.mineCurrentBranch(), e.head())
	}
	e.assertSynced(SyncStatusUnchanged)
}

// TestSyncRepo_MergedBranchWithoutALocalDefault has the checkout make the default
// branch, which then must have an upstream.
func TestSyncRepo_MergedBranchWithoutALocalDefault(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "branch", "-D", "main")
	e.advanceMain()
	e.deleteSharedBranchOnRemote()

	e.assertSynced(SyncStatusCleaned)
	e.assertSynced(SyncStatusUnchanged)
}

// TestSyncRepo_SubmoduleThatAFastForwardReplaces has work in a submodule that the
// update turns into a file or a link. Git would delete it without a word.
func TestSyncRepo_SubmoduleThatAFastForwardReplaces(t *testing.T) {
	t.Parallel()
	branches := map[string]func(e *sharedBranchEnv){
		"default branch": (*sharedBranchEnv).toMain,
		"task branch":    func(*sharedBranchEnv) {},
		"merged branch":  (*sharedBranchEnv).deleteSharedBranchOnRemote,
	}
	for name, setup := range branches {
		for kind, write := range map[string]func(string) error{"file": asFile, "link": asLink} {
			t.Run(name+", "+kind, func(t *testing.T) {
				t.Parallel()
				e := newSharedBranchEnv(t)
				e.seedModule(submodulePath)
				gitRun(t, e.mine, "branch", "-f", "main", sharedBranch)
				e.theyReplace("main", submodulePath, write)
				setup(e)
				e.write(submodulePath+"/"+submoduleWork, envEdit)

				e.assertBlocked(SyncBlockInTheWay, submodulePath)
			})
		}
	}
}

// TestSyncRepo_SubmoduleChangesAndARebase covers which changes of a submodule
// stop a rebase: only a commit that is staged.
func TestSyncRepo_SubmoduleChangesAndARebase(t *testing.T) {
	t.Parallel()
	commit := func(e *sharedBranchEnv) {
		writeAndCommit(e.t, filepath.Join(e.mine, submodulePath), submoduleWork, envEdit, "in the submodule")
	}
	tests := []struct {
		name   string
		change func(e *sharedBranchEnv)
		want   []string
	}{
		{name: "commit staged", change: func(e *sharedBranchEnv) { commit(e); gitRun(e.t, e.mine, "add", submodulePath) }, want: []string{submodulePath}},
		{name: "at another commit", change: commit},
		{name: "edited inside", change: func(e *sharedBranchEnv) { e.write(submodulePath+"/"+submoduleFile, mineEdit) }},
		{name: "directory gone", change: func(e *sharedBranchEnv) {
			if err := os.RemoveAll(filepath.Join(e.mine, submodulePath)); err != nil {
				e.t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.seedModule(submodulePath)
			e.ownCommit()
			e.advanceMain()
			tt.change(e)
			if tt.want != nil {
				e.assertBlocked(SyncBlockUncommitted, tt.want...)
				return
			}
			before := gitRun(t, e.mine, "status", "--porcelain")
			e.assertSynced(SyncStatusSynced)
			if after := gitRun(t, e.mine, "status", "--porcelain"); after != before {
				t.Errorf("status = %q, want %q", after, before)
			}
		})
	}
}

// TestFailedPushKeepsWhatIsStaged has the user stage one version of a file and
// write another while the sync pushes. Backing out would forget the first.
func TestFailedPushKeepsWhatIsStaged(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.ownCommit()
	e.advanceMain()
	routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		if args[0] != "push" {
			return false, "", nil
		}
		e.write(fileShared, "staged\n")
		gitRun(t, e.mine, "add", fileShared)
		e.write(fileShared, mineEdit)
		return true, "rejected", errTest
	}})

	res := e.assertSynced(SyncStatusFailed)

	if !strings.Contains(res.Detail, "changes are staged") {
		t.Errorf("detail = %q, want it to say why the branch stays", res.Detail)
	}
	if staged := gitRun(t, e.mine, "show", ":"+fileShared); staged != "staged" {
		t.Errorf("staged = %q", staged)
	}
	assertFile(t, e.mine, fileShared, mineEdit)
}

// TestUncommittedFiles covers output that a repository seldom gives.
func TestUncommittedFiles(t *testing.T) {
	const command = testRepo + " status --porcelain=v2 -z --untracked-files=no --ignore-submodules=dirty --no-renames"
	tests := []struct {
		name    string
		resp    resp
		want    string
		wantErr string
	}{
		{name: "headers", resp: resp{output: "# stash 2\x001 .M N... 100644 100644 100644 a a b.txt\x00"}, want: "b.txt"},
		{name: "conflict", resp: resp{output: "u UU N... 100644 100644 100644 100644 a a a b c.txt\x00"}, want: "b c.txt"},
		{name: "submodule turned into a file", resp: resp{output: "1 .T S... 160000 160000 100644 a a sub\x00"}, want: "sub"},
		{name: "unknown entry", resp: resp{output: "3 x\x00"}, wantErr: "unexpected output"},
		{name: "short entry", resp: resp{output: "1 .M\x00"}, wantErr: "unexpected output"},
		{name: "git fails", resp: resp{err: errTest}, wantErr: "looking for uncommitted changes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{command: tt.resp}))
			got, err := UncommittedFiles(t.Context(), testRepo)
			if (err != nil) != (tt.wantErr != "") || (err != nil && !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
			if strings.Join(got, "|") != tt.want {
				t.Errorf("UncommittedFiles() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBlockedErrorNamesTheFiles(t *testing.T) {
	files := make([]string, MaxBlockedFiles+2)
	for i := range files {
		files[i] = fmt.Sprintf("f%d", i)
	}
	got := blocked(SyncBlockInTheWay, "main", "move them", files).Error()
	if !strings.HasPrefix(got, "move them: f0, f1, ") || !strings.HasSuffix(got, "f9 and 2 more") {
		t.Errorf("Error() = %q", got)
	}
}

// TestSyncRepo_ChangesStayAsTheyAre checks every kind of change, staged and
// not, through a fast-forward and the push after it.
func TestSyncRepo_ChangesStayAsTheyAre(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	for _, name := range []string{"staged", "partly", "deleted", "removed", "renamed", "script"} {
		writeAndCommit(t, e.mine, name, name+"\n", "add "+name)
	}
	gitRun(t, e.mine, "push", "origin", "HEAD:main", "HEAD:"+sharedBranch)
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

// TestFailedPushKeepsUncommittedChanges has the push fail on a branch that did not
// have to move, with uncommitted changes when the sync backs out.
func TestFailedPushKeepsUncommittedChanges(t *testing.T) {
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
	e.assertNoStash()
}

// TestConcurrentSyncsOfWorktrees syncs worktrees of one repository at once and
// expects each to keep its own changes.
func TestConcurrentSyncsOfWorktrees(t *testing.T) {
	t.Parallel()
	const worktrees = 5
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
			// Git may refuse a fetch while another one holds a lock. Only what
			// becomes of the changes matters.
			if res, err := SyncRepo(t.Context(), dir); err == nil && res.Status == SyncStatusBlocked {
				t.Errorf("sync of %s: %+v", dir, res)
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
