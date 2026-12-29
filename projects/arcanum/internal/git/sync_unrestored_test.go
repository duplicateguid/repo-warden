package git

// What a sync says and leaves behind when the uncommitted changes do not go
// back onto what it brought in, with real git.

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"testing"
)

const upstreamEdit = "from upstream\n"

// conflictingEdit has upstream and the user change the same line of a file, with
// main checked out.
func (e *sharedBranchEnv) conflictingEdit() {
	e.t.Helper()
	e.pushToMain(fileShared, upstreamEdit)
	gitRun(e.t, e.mine, "checkout", "main")
	e.write(fileShared, mineEdit)
}

func (e *sharedBranchEnv) pushToMain(name, content string) {
	e.t.Helper()
	gitRun(e.t, e.theirs, "checkout", "main")
	writeAndCommit(e.t, e.theirs, name, content, "upstream change")
	gitRun(e.t, e.theirs, "push", "origin", "main")
}

// assertUnrestored checks that a sync said that the changes are in the user's
// stash, and returns the commit it named.
func (e *sharedBranchEnv) assertUnrestored(res *SyncResult) (sha string) {
	e.t.Helper()
	if res.Status != SyncStatusUnrestored {
		e.t.Fatalf("SyncRepo() = %+v, want it unrestored", res)
	}
	sha = gitRun(e.t, e.mine, "rev-parse", "refs/stash")
	if !strings.Contains(res.Detail, "git stash apply "+sha) {
		e.t.Errorf("SyncRepo() = %+v, want it to name stash %s", res, sha)
	}
	if stashes := gitRun(e.t, e.mine, "stash", "list"); strings.Count(stashes, stashMessage) != 1 || strings.Contains(stashes, "\n") {
		e.t.Errorf("stash = %q, want one entry", stashes)
	}
	if refs := gitRun(e.t, e.mine, "for-each-ref", autoStashRefs); refs != "" {
		e.t.Errorf("auto-stash left behind: %s", refs)
	}
	return sha
}

// captureLog returns what is logged during the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &logged
}

// TestSyncRepo_ConflictingRestoreIsNotSynced is the fault this had: the sync
// said that it went well, and left conflict markers and a stash nobody knew of.
func TestSyncRepo_ConflictingRestoreIsNotSynced(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
		// want is what else the result says.
		want string
	}{
		{name: "default branch", setup: (*sharedBranchEnv).conflictingEdit, want: "fast-forwarded main"},
		{
			name: "task branch",
			setup: func(e *sharedBranchEnv) {
				e.pushToMain(fileShared, upstreamEdit)
				e.write(fileShared, mineEdit)
			},
			want: "rebased onto origin/main",
		},
		{
			name: "merged branch",
			setup: func(e *sharedBranchEnv) {
				e.pushToMain(fileShared, upstreamEdit)
				e.deleteSharedBranchOnRemote()
				e.write(fileShared, mineEdit)
			},
			want: "merged branch " + sharedBranch + " removed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)

			res, err := SyncRepo(t.Context(), e.mine)
			if err != nil {
				t.Fatal(err)
			}

			sha := e.assertUnrestored(res)
			for _, want := range []string{tt.want, "resolve the conflicts in " + fileShared} {
				if !strings.Contains(res.Detail, want) {
					t.Errorf("detail = %q, want %q", res.Detail, want)
				}
			}
			if got := gitRun(t, e.mine, "show", sha+":"+fileShared); got+"\n" != mineEdit {
				t.Errorf("stashed file = %q, want the edit", got)
			}

			// The next one has to move HEAD again, which the conflict prevents.
			e.pushToMain(fileMain, "more\n")
			if res, err := SyncRepo(t.Context(), e.mine); err != nil || res.Status != SyncStatusSkipped {
				t.Errorf("next SyncRepo() = %+v, %v, want it skipped", res, err)
			}
			if got := e.read(fileShared); !strings.Contains(got, "<<<<<<<") || !strings.Contains(got, mineEdit) {
				t.Errorf("file = %q, want the conflict still there", got)
			}
		})
	}
}

// TestSyncRepo_EditedWhileStashed has the user write the file again after its
// changes were put aside. Neither version may be lost.
func TestSyncRepo_EditedWhileStashed(t *testing.T) {
	t.Parallel()
	const later = "edited later\n"
	for _, step := range []string{"merge", "stash apply"} {
		t.Run("before "+step, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.pushToMain(fileMain, "main\n")
			gitRun(t, e.mine, "checkout", "main")
			e.write(fileShared, mineEdit)
			routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
				if strings.HasPrefix(strings.Join(withoutConfig(args), " "), step) {
					e.write(fileShared, later)
				}
				return false, "", nil
			}})

			res, err := SyncRepo(t.Context(), e.mine)
			if err != nil {
				t.Fatal(err)
			}

			sha := e.assertUnrestored(res)
			assertFile(t, e.mine, fileShared, later)
			if got := gitRun(t, e.mine, "show", sha+":"+fileShared); got+"\n" != mineEdit {
				t.Errorf("stashed file = %q, want the first edit", got)
			}
		})
	}
}

// TestSyncRepo_EditedWhileItIsStored has the user write the file after the stash
// was stored and before the working tree is reset.
func TestSyncRepo_EditedWhileItIsStored(t *testing.T) {
	t.Parallel()
	const later = "edited later\n"
	e := newSharedBranchEnv(t)
	e.advanceMain()
	e.write(fileShared, mineEdit)
	routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		if args[0] == gitSubcmdUpdateRef && args[1] != "-d" {
			e.write(fileShared, later)
		}
		return false, "", nil
	}})

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusSkipped || !strings.Contains(res.Detail, fileShared+" has changes that are not in the stash") {
		t.Errorf("SyncRepo() = %+v, %v, want it skipped", res, err)
	}
	assertFile(t, e.mine, fileShared, later)
	e.assertNoStash()
}

// TestSyncRepo_StagedPartConflicts has the user stage one edit and then make the
// one that upstream made. The files merge, but what was staged is only in the
// stash.
func TestSyncRepo_StagedPartConflicts(t *testing.T) {
	t.Parallel()
	const staged = "staged\n"
	e := newSharedBranchEnv(t)
	e.pushToMain(fileShared, upstreamEdit)
	gitRun(t, e.mine, "checkout", "main")
	e.write(fileShared, staged)
	gitRun(t, e.mine, "add", ".")
	e.write(fileShared, upstreamEdit)

	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil {
		t.Fatal(err)
	}

	sha := e.assertUnrestored(res)
	if !strings.Contains(res.Detail, "what was staged conflicts") {
		t.Errorf("detail = %q", res.Detail)
	}
	assertFile(t, e.mine, fileShared, upstreamEdit)
	if got := gitRun(t, e.mine, "show", sha+"^2:"+fileShared); got+"\n" != staged {
		t.Errorf("staged file in the stash = %q", got)
	}
}

// TestAutoStashApply covers the answers that git gives rarely.
func TestAutoStashApply(t *testing.T) {
	const (
		withIndex = testRepo + " stash apply --quiet --index 5a5"
		plain     = testRepo + " stash apply --quiet 5a5"
		unmerged  = testRepo + " diff --name-only -z --diff-filter=U"
		staged    = testRepo + " diff --name-only --ignore-submodules=all 5a5^2 5a5"
	)
	tests := []struct {
		name string
		mock map[string]resp
		want string
	}{
		{name: "stopped", mock: map[string]resp{withIndex: {err: errStopped}}, want: errStopped.Error()},
		{name: "conflicts unknown", mock: map[string]resp{withIndex: {err: errTest}, unmerged: {err: errTest}}, want: "looking for conflicts"},
		{name: "refused", mock: map[string]resp{withIndex: {err: errTest}, unmerged: {}, plain: {output: "would be overwritten", err: errTest}}, want: "would be overwritten"},
		{name: "all of it was staged", mock: map[string]resp{withIndex: {err: errTest}, unmerged: {}, plain: {}, staged: {}}},
		{name: "staged part unknown", mock: map[string]resp{withIndex: {err: errTest}, unmerged: {}, plain: {}, staged: {err: errTest}}, want: "comparing with what was staged"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := (&autoStash{sha: "5a5"}).apply(t.Context(), testRepo)
			if (err == nil) != (tt.want == "") || (err != nil && !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("apply() = %v, want %q", err, tt.want)
			}
		})
	}
}

// TestSyncRepo_StashNotTaken has git refuse to move the entry to the user's
// stash. It stays where it is, under a name that works, and the next sync tries
// again.
func TestSyncRepo_StashNotTaken(t *testing.T) {
	e := newSharedBranchEnv(t)
	e.conflictingEdit()
	logged := captureLog(t)
	refuse := &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		return args[0] == gitSubcmdStash && args[1] == "store", "Cannot update refs/stash", errTest
	}}
	useRunner(t, refuse)

	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil {
		t.Fatal(err)
	}

	ref := gitRun(t, e.mine, "for-each-ref", "--format=%(refname)", autoStashRefs)
	if ref == "" || res.Status != SyncStatusUnrestored || !strings.Contains(res.Detail, "git stash apply "+ref) {
		t.Errorf("SyncRepo() = %+v, want it to name %q", res, ref)
	}
	if !strings.Contains(logged.String(), ref) {
		t.Errorf("logged %q, want %s", logged, ref)
	}
	SetRunner(nil)
	if res, err = SyncRepo(t.Context(), e.mine); err != nil {
		t.Fatal(err)
	}
	e.assertUnrestored(res)
}

// TestSyncRepo_StashNotDropped has git fail to delete the entry after the changes
// are back. One entry too many loses nothing, but must not be silent.
func TestSyncRepo_StashNotDropped(t *testing.T) {
	e := newSharedBranchEnv(t)
	e.advanceMain()
	e.write(fileShared, mineEdit)
	logged := captureLog(t)
	useRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		return args[0] == gitSubcmdUpdateRef && args[1] == "-d", "cannot lock ref", errTest
	}})

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusSynced {
		t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
	}
	assertFile(t, e.mine, fileShared, mineEdit)
	if !strings.Contains(logged.String(), autoStashRefs) || !strings.Contains(logged.String(), "cannot lock ref") {
		t.Errorf("logged %q, want the entry and why it is still there", logged)
	}
}

// TestSyncRepo_RecoversWhatAKilledSyncLeft puts the changes of a worktree aside
// as a sync does, and then has the process that did it go away.
func TestSyncRepo_RecoversWhatAKilledSyncLeft(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	sibling := e.addSibling()
	killed := &workTree{repoPath: sibling}
	if err := killed.setAside(t.Context()); err != nil {
		t.Fatal(err)
	}

	// While it is alive, a sync elsewhere leaves its stash alone.
	if res, err := SyncRepo(t.Context(), e.mine); err != nil || res.Status != SyncStatusUnchanged {
		t.Errorf("SyncRepo() = %+v, %v, want nothing to do", res, err)
	}
	if entry := gitRun(t, e.mine, "for-each-ref", "--format=%(objectname)", autoStashRefs); entry != killed.stash.sha {
		t.Errorf("auto-stash = %q, want %s still there", entry, killed.stash.sha)
	}

	killed.stash.release()
	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil {
		t.Fatal(err)
	}
	if sha := e.assertUnrestored(res); sha != killed.stash.sha {
		t.Errorf("recovered %s, want %s", sha, killed.stash.sha)
	}
	if list := gitRun(t, e.mine, "stash", "list"); !strings.Contains(list, "On sibling") {
		t.Errorf("stash = %q, want it to name the branch", list)
	}

	if res, err := SyncRepo(t.Context(), e.mine); err != nil || res.Status != SyncStatusUnchanged {
		t.Errorf("next SyncRepo() = %+v, %v, want nothing to do", res, err)
	}
	gitRun(t, sibling, "stash", "pop")
	assertFile(t, sibling, fileShared, siblingEdit)
}

// TestSyncRepo_StoppedAtEachCommand has one command after the other not run, as
// if it was stopped at its deadline. Wherever that is, the changes are in the
// working tree or the result says where.
func TestSyncRepo_StoppedAtEachCommand(t *testing.T) {
	captureLog(t)
	for name, setup := range map[string]func(e *sharedBranchEnv){
		"task branch":    func(*sharedBranchEnv) {},
		"merged branch":  (*sharedBranchEnv).deleteSharedBranchOnRemote,
		"default branch": func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "checkout", "main") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for n, finished := 1, false; !finished; n++ {
				e := newSharedBranchEnv(t)
				e.advanceMain()
				setup(e)
				e.write(fileShared, mineEdit)
				e.addWIP()
				r := &stoppedRunner{Runner: execRunner{}, count: n}
				unroute := routeRunner(t, r)

				res, err := SyncRepo(t.Context(), e.mine)

				unroute()
				finished = r.count > 0
				assertFile(t, e.mine, fileWIP, contentWIP)
				if err == nil && res.Status == SyncStatusUnrestored {
					stash := res.Detail[strings.LastIndex(res.Detail, " ")+1:]
					if got := gitRun(t, e.mine, "show", stash+":"+fileShared); got+"\n" != mineEdit {
						t.Errorf("stashed file = %q", got)
					}
				} else {
					assertFile(t, e.mine, fileShared, mineEdit)
				}
				if t.Failed() {
					t.Fatalf("command %d stopped: %+v, %v", n, res, err)
				}
			}
		})
	}
}

// TestRecoverStashesFails checks that a look at the stashes that was stopped ends
// the sync, and one that failed does not.
func TestRecoverStashesFails(t *testing.T) {
	const list = testRepo + " for-each-ref --format=%(objectname) %(refname) " + autoStashRefs
	for _, want := range []error{errStopped, nil} {
		listErr := want
		if listErr == nil {
			listErr = errTest
		}
		useMock(t, newMock(map[string]resp{list: {err: listErr}}))
		if res, err := recoverStashes(t.Context(), testRepo); res != nil || !errors.Is(err, want) {
			t.Errorf("recoverStashes() = %+v, %v, want %v", res, err, want)
		}
	}
}

// TestAutoStashChecksFail checks that nothing is reset without knowing that the
// stash holds it.
func TestAutoStashChecksFail(t *testing.T) {
	const (
		diff      = testRepo + " -c core.safecrlf=false diff --name-status -z --no-renames --ignore-submodules=all "
		fromHead  = diff + "HEAD --"
		fromStash = diff + "5a5 --"
	)
	tests := []struct {
		name string
		mock map[string]resp
		want string
	}{
		{name: "changes unknown", mock: map[string]resp{fromHead: {err: errTest}}, want: "comparing with HEAD"},
		{name: "stash unreadable", mock: map[string]resp{fromHead: {}, fromStash: {err: errTest}}, want: "comparing with 5a5"},
		{name: "not understood", mock: map[string]resp{fromHead: {output: "warning: x\nM\x00a\x00"}}, want: "unexpected output"},
		{name: "edited since", mock: map[string]resp{fromHead: {output: "M\x00a b\x00D\x00c\x00"}, fromStash: {output: "D\x00c\x00M\x00a b\x00"}}, want: "a b has changes"},
		{name: "reset fails", mock: map[string]resp{fromHead: {output: "M\x00a\x00"}, fromStash: {}}, want: "reset --hard to HEAD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := (&autoStash{sha: "5a5"}).clear(t.Context(), testRepo)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("clear() = %v, want %q", err, tt.want)
			}
		})
	}
}

// TestNewAutoStashFails checks that a stash that git did not make, or that has no
// ref, is an error and holds no lock.
func TestNewAutoStashFails(t *testing.T) {
	const sha = "0123456789012345678901234567890123456789"
	setTimeout(t, &stashLockWait, 0)
	for name, step := range map[string]string{"create": "stash create", "ref": "update-ref"} {
		t.Run(name, func(t *testing.T) {
			e := newSharedBranchEnv(t)
			e.write(fileShared, mineEdit)
			useRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
				return strings.HasPrefix(strings.Join(args, " "), step), sha, errTest
			}})
			if s, err := newAutoStash(context.Background(), e.mine); s != nil || !errors.Is(err, errTest) {
				t.Errorf("newAutoStash() = %+v, %v", s, err)
			}
			if release, claimed := claimStashes(t.Context(), e.mine); !claimed {
				t.Error("the lock is still held")
			} else {
				release()
			}
			if status := gitRun(t, e.mine, "status", "--porcelain"); status != "M "+fileShared {
				t.Error("the working tree has changed")
			}
		})
	}
}
