package git

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

// TestRecoverStashesIgnoresABrokenRef has a ref among the auto-stashes that names
// no commit. Git warns of it, and that warning is not an entry to recover.
func TestRecoverStashesIgnoresABrokenRef(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	dir := filepath.Join(e.mine, ".git", filepath.FromSlash(autoStashRefs))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, dir, "broken", "not a commit\n")

	if left, err := recoverStashes(t.Context(), e.mine); left != nil || err != nil {
		t.Errorf("recoverStashes() = %+v, %v, want nothing to recover", left, err)
	}
}

// TestListAutoStashesTakesOnlyItsOwn checks what is read as an entry.
func TestListAutoStashesTakesOnlyItsOwn(t *testing.T) {
	sha := strings.Repeat("a", 40)
	out := strings.Join([]string{
		"warning: ignoring broken ref " + autoStashRefs + "broken",
		sha + " " + autoStashRefs + "one",
		sha + " refs/heads/main",
		"short " + autoStashRefs + "two",
		sha,
	}, "\n")
	useMock(t, newMock(map[string]resp{
		testRepo + " for-each-ref --format=%(objectname) %(refname) " + autoStashRefs: {output: out},
	}))

	stashes, err := listAutoStashes(t.Context(), testRepo)

	if err != nil || len(stashes) != 1 || stashes[0].ref != autoStashRefs+"one" || stashes[0].sha != sha {
		t.Errorf("listAutoStashes() = %+v, %v, want the one entry", stashes, err)
	}
}

// leaveStash puts the changes of the worktree dir where a sync of an earlier
// version did, and returns the commit that has them.
func (e *sharedBranchEnv) leaveStash(dir string) string {
	e.t.Helper()
	writeTestFile(e.t, dir, fileShared, siblingEdit)
	sha := gitRun(e.t, dir, "stash", "create", stashMessage+" token")
	gitRun(e.t, dir, "update-ref", autoStashRefs+"token", sha)
	gitRun(e.t, dir, "checkout", "--", fileShared)
	return sha
}

// TestSyncRepo_RecoversWhatAnOlderSyncLeft has a sync of an earlier version leave
// a stash behind, first with its process still alive.
func TestSyncRepo_RecoversWhatAnOlderSyncLeft(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	sibling := e.addSibling()
	sha := e.leaveStash(sibling)
	refs := func() string {
		return gitRun(t, e.mine, "for-each-ref", "--format=%(objectname)", autoStashRefs)
	}

	release, claimed := claimStashes(t.Context(), sibling)
	if !claimed {
		t.Fatal("the lock is not free")
	}
	e.assertSynced(SyncStatusUnchanged)
	if got := refs(); got != sha {
		t.Errorf("stash = %q, want %s left alone", got, sha)
	}

	release()
	res := e.assertSynced(SyncStatusFailed)
	if !strings.Contains(res.Detail, "git stash apply "+sha) {
		t.Errorf("SyncRepo() = %+v, want it to name stash %s", res, sha)
	}
	if got := refs(); got != "" {
		t.Errorf("stash of the sync left behind: %s", got)
	}
	if list := gitRun(t, e.mine, "stash", "list"); !strings.Contains(list, "On sibling") || strings.Contains(list, "\n") {
		t.Errorf("stash = %q, want one entry that names the branch", list)
	}

	e.assertSynced(SyncStatusUnchanged)
	gitRun(t, sibling, "stash", "pop")
	assertFile(t, sibling, fileShared, siblingEdit)
}

// TestSyncRepo_StashNotTaken has git refuse to move the entry to the user's
// stash. It stays where it is, under a name that works, and the next sync tries
// again.
func TestSyncRepo_StashNotTaken(t *testing.T) {
	e := newSharedBranchEnv(t)
	sha := e.leaveStash(e.mine)
	logged := captureLog(t)
	useRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		return args[0] == gitSubcmdStash && args[1] == "store", "Cannot update refs/stash", errTest
	}})

	res := e.assertSynced(SyncStatusFailed)

	if ref := autoStashRefs + "token"; !strings.Contains(res.Detail, "git stash apply "+ref) || !strings.Contains(logged.String(), ref) {
		t.Errorf("SyncRepo() = %+v, logged %q, want both to name %s", res, logged, ref)
	}
	SetRunner(nil)
	if res = e.assertSynced(SyncStatusFailed); !strings.Contains(res.Detail, sha) {
		t.Errorf("next SyncRepo() = %+v, want it to name %s", res, sha)
	}
}

// TestSyncRepo_StashNotDropped has git fail to delete the entry once the user's
// stash has it. One entry too many loses nothing, but must not be silent.
func TestSyncRepo_StashNotDropped(t *testing.T) {
	e := newSharedBranchEnv(t)
	sha := e.leaveStash(e.mine)
	logged := captureLog(t)
	useRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		return args[0] == gitSubcmdUpdateRef && args[1] == "-d", "cannot lock ref", errTest
	}})

	res := e.assertSynced(SyncStatusFailed)

	if !strings.Contains(res.Detail, sha) || !strings.Contains(logged.String(), "cannot lock ref") {
		t.Errorf("SyncRepo() = %+v, logged %q, want the entry and why it is still there", res, logged)
	}
}
