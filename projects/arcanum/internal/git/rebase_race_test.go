package git

// What the user or the resolver can do to a repository while Accept, RollBack or
// a sync is at it, or after the rebase has ended, which none may take away.

import (
	"errors"
	"strings"
	"testing"
)

const fileLater = "later.txt"

// during runs do once, ahead of the first git command in mine that starts with
// subcommand.
func (e *sharedBranchEnv) during(subcommand string, do func()) (unroute func()) {
	e.t.Helper()
	done := false
	return routeRunner(e.t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		if !done && args[0] == subcommand {
			done = true
			do()
		}
		return false, "", nil
	}})
}

// moves are what takes HEAD or the branch away from the tip that is checked.
func moves() map[string]func(e *sharedBranchEnv, kept *KeptRebase) {
	return map[string]func(e *sharedBranchEnv, kept *KeptRebase){
		"committed on": func(e *sharedBranchEnv, _ *KeptRebase) {
			writeAndCommit(e.t, e.mine, fileLater, markedContent, ownChange)
		},
		"another branch checked out": func(e *sharedBranchEnv, kept *KeptRebase) {
			gitRun(e.t, e.mine, "checkout", "-b", otherBranch, kept.Onto)
		},
		"detached": func(e *sharedBranchEnv, kept *KeptRebase) {
			gitRun(e.t, e.mine, "checkout", "--detach", kept.Onto)
		},
	}
}

func TestKeptRebase_AcceptBranchMovesDuringCheck(t *testing.T) {
	t.Parallel()
	for name, move := range moves() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, true)
			kept := e.keep()
			e.resolve(kept, fileMine, resolvedEdit)
			unroute := e.during(gitSubcmdCatFile, func() { move(e, kept) })
			defer unroute()

			e.assertRefused(kept, "while the result was checked")
		})
	}
}

// TestKeptRebase_AcceptPushesWhatWasChecked has HEAD or the branch move when the
// push starts.
func TestKeptRebase_AcceptPushesWhatWasChecked(t *testing.T) {
	t.Parallel()
	for name, move := range moves() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, true)
			kept := e.keep()
			e.resolve(kept, fileMine, resolvedEdit)
			checked := e.head()
			unroute := e.during(gitSubcmdPush, func() { move(e, kept) })

			res, err := kept.Accept(t.Context())
			unroute()

			if err != nil || res.Status != SyncStatusSynced {
				t.Fatalf("Accept() = %+v, %v, want it synced", res, err)
			}
			if got := e.remoteSHA(); got != checked {
				t.Errorf("origin = %s, want the checked %s", got, checked)
			}
		})
	}
}

// TestSyncRepo_PushesTheRebasedCommit has another branch checked out when the
// push of a sync starts.
func TestSyncRepo_PushesTheRebasedCommit(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	e.pushToMain(fileTheirs, upstreamEdit)
	rebased := ""
	unroute := e.during(gitSubcmdPush, func() {
		rebased = e.head()
		gitRun(t, e.mine, "checkout", "-b", otherBranch, remoteOriginPrefix+"main")
	})

	res, err := SyncRepo(t.Context(), e.mine)
	unroute()

	if err != nil || res.Status != SyncStatusSynced {
		t.Fatalf("SyncRepo() = %+v, %v, want it synced", res, err)
	}
	if got := e.remoteSHA(); got != rebased {
		t.Errorf("origin = %s, want the rebased %s", got, rebased)
	}
}

// rebasedByHand has the user abort the kept rebase, commit, and rebase onto the
// same base, which ends as the kept one would in the reflog.
func rebasedByHand(e *sharedBranchEnv, kept *KeptRebase) {
	e.t.Helper()
	gitRun(e.t, e.mine, "rebase", "--abort")
	writeAndCommit(e.t, e.mine, ownFix, ownEdit, ownFix)
	if out, err := e.resolverGit(&KeptRebase{}, "rebase", remoteOriginPrefix+"main"); err == nil {
		e.t.Fatalf("rebase = %s, want a conflict", out)
	}
	e.resolve(kept, fileMine, resolvedEdit)
}

// failingPush leaves a finished rebase, as end makes it, whose push the lease
// refuses.
func failingPush(t *testing.T, end func(e *sharedBranchEnv, kept *KeptRebase)) (*sharedBranchEnv, *KeptRebase) {
	t.Helper()
	e := newConflictEnv(t, true)
	kept := e.keep()
	if end == nil {
		e.resolve(kept, fileMine, resolvedEdit)
	} else {
		end(e, kept)
	}
	gitRun(t, e.theirs, "checkout", sharedBranch)
	e.collaboratorPushes(fileTheirs, upstreamEdit)
	return e, kept
}

// assertNotReverted requires a failed push that left the branch at head, said
// why and kept the mark.
func (e *sharedBranchEnv) assertNotReverted(res *SyncResult, err error, head, why string) {
	e.t.Helper()
	if err != nil || res.Status != SyncStatusFailed || !strings.Contains(res.Detail, "could not revert") || !strings.Contains(res.Detail, why) {
		e.t.Fatalf("Accept() = %+v, %v, want the branch left for %q", res, err, why)
	}
	if got := e.commitOf(sharedBranch); got != head {
		e.t.Errorf("%s = %s, want it left at %s", sharedBranch, got, head)
	}
	if e.ref(uncheckedRef(sharedBranch)) == "" {
		e.t.Error("the unchecked mark is gone")
	}
}

// TestKeptRebase_AcceptPushFailsOverWork has the push fail when the branch holds
// more than what the rebase made.
func TestKeptRebase_AcceptPushFailsOverWork(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// end is how the rebase ended, if not as the resolver ends it.
		end func(e *sharedBranchEnv, kept *KeptRebase)
		// before is done ahead of Accept, then while the push runs.
		before, then func(e *sharedBranchEnv)
	}{
		{name: "rebased by hand after an abort", end: rebasedByHand},
		{name: "committed on before", before: func(e *sharedBranchEnv) { writeAndCommit(e.t, e.mine, ownFix, ownEdit, ownFix) }},
		{name: "committed on during the push", then: func(e *sharedBranchEnv) { writeAndCommit(e.t, e.mine, ownFix, ownEdit, ownFix) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, kept := failingPush(t, tt.end)
			if tt.before != nil {
				tt.before(e)
			}
			head := e.head()
			unroute := e.during(gitSubcmdPush, func() {
				if tt.then != nil {
					tt.then(e)
					head = e.head()
				}
			})

			res, err := kept.Accept(t.Context())
			unroute()

			e.assertNotReverted(res, err, head, "since the rebase ended")
		})
	}
}

// TestKeptRebase_AcceptPushFailsElsewhere has another branch checked out while
// the push runs. The branch goes back, and HEAD stays.
func TestKeptRebase_AcceptPushFailsElsewhere(t *testing.T) {
	t.Parallel()
	e, kept := failingPush(t, nil)
	unroute := e.during(gitSubcmdPush, func() { gitRun(t, e.mine, "checkout", "-b", otherBranch) })
	result := e.head()

	res, err := kept.Accept(t.Context())
	unroute()

	if err != nil || res.Status != SyncStatusFailed || !strings.Contains(res.Detail, "(reverted)") {
		t.Fatalf("Accept() = %+v, %v, want it reverted", res, err)
	}
	if e.commitOf(sharedBranch) != kept.Back || e.head() != result {
		t.Errorf("branch = %s, head = %s, want %s and %s", e.commitOf(sharedBranch), e.head(), kept.Back, result)
	}
	e.assertNoMarks()
}

// TestKeptRebase_AcceptPushFailsAfterAPush has the user push what the resolver
// made, and amend it, so that the branch must stay.
func TestKeptRebase_AcceptPushFailsAfterAPush(t *testing.T) {
	t.Parallel()
	e := newConflictEnv(t, true)
	kept := e.keep()
	e.resolve(kept, fileMine, resolvedEdit)
	e.pushResult()
	gitRun(t, e.mine, "commit", "--amend", "-m", "amended")
	head, remote := e.head(), e.remoteSHA()

	res, err := kept.Accept(t.Context())

	if err != nil || res.Status != SyncStatusFailed || !strings.Contains(res.Detail, "has been pushed since the sync") {
		t.Fatalf("Accept() = %+v, %v, want the branch left", res, err)
	}
	if e.head() != head || e.remoteSHA() != remote {
		t.Errorf("head = %s, origin = %s, want %s and %s", e.head(), e.remoteSHA(), head, remote)
	}
	e.assertNoMarks()
}

// ignoredInTheWay leaves a finished rebase onto a base that stopped tracking
// fileEnv and ignores it, with a new one written since.
func ignoredInTheWay(t *testing.T) (*sharedBranchEnv, *KeptRebase) {
	t.Helper()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileEnv, "tracked\n", "track "+fileEnv)
	gitRun(t, e.mine, "push", "origin", "HEAD:main", "HEAD:"+sharedBranch)
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	e.pushFromMain(func() {
		gitRun(t, e.theirs, "rm", "--cached", fileEnv)
		writeAndCommit(t, e.theirs, ".gitignore", fileEnv+"\n", "ignore "+fileEnv)
		writeAndCommit(t, e.theirs, fileMine, upstreamEdit, "upstream change")
	})
	kept := e.keep()
	e.resolve(kept, fileMine, resolvedEdit)
	e.write(fileEnv, envEdit)
	return e, kept
}

func TestKeptRebase_AcceptPushFailsOverAnIgnoredFile(t *testing.T) {
	t.Parallel()
	e, kept := ignoredInTheWay(t)
	gitRun(t, e.theirs, "fetch", "origin")
	gitRun(t, e.theirs, "checkout", "-f", "-B", sharedBranch, remoteOriginPrefix+sharedBranch)
	e.collaboratorPushes(fileTheirs, upstreamEdit)
	head := e.head()

	res, err := kept.Accept(t.Context())

	e.assertNotReverted(res, err, head, fileEnv)
	assertFile(t, e.mine, fileEnv, envEdit)
}

// TestResetKeepsAnIgnoredFile has the two ways a sync goes back after a failure
// meet a file that the reset would write over.
func TestResetKeepsAnIgnoredFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		back func(e *sharedBranchEnv, head, saved string) error
	}{
		{name: "after a rebase", back: func(e *sharedBranchEnv, _, saved string) error {
			return restoreHead(e.t.Context(), e.mine, saved)
		}},
		{name: "after a push", back: func(e *sharedBranchEnv, head, saved string) error {
			return undoRebase(e.t.Context(), e.mine, head, saved)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, kept := ignoredInTheWay(t)
			head := e.head()

			err := tt.back(e, head, kept.Back)

			if err == nil || !strings.Contains(err.Error(), fileEnv) || e.head() != head {
				t.Errorf("err = %v at %s, want %s named and the branch left", err, e.head(), fileEnv)
			}
			assertFile(t, e.mine, fileEnv, envEdit)
		})
	}
}

// TestKeptRebase_RollBackLeavesWorkOnTheResult has the branch hold what the
// rebase did not make, none of it pushed.
func TestKeptRebase_RollBackLeavesWorkOnTheResult(t *testing.T) {
	t.Parallel()
	resolved := func(e *sharedBranchEnv, kept *KeptRebase) { e.resolve(kept, fileMine, resolvedEdit) }
	tests := []struct {
		name  string
		leave func(e *sharedBranchEnv, kept *KeptRebase)
	}{
		{name: "committed on", leave: func(e *sharedBranchEnv, kept *KeptRebase) {
			resolved(e, kept)
			writeAndCommit(e.t, e.mine, ownFix, ownEdit, ownFix)
		}},
		{name: "amended", leave: func(e *sharedBranchEnv, kept *KeptRebase) {
			resolved(e, kept)
			gitRun(e.t, e.mine, "commit", "--amend", "-m", "amended")
		}},
		{name: "rebased by hand after an abort", leave: rebasedByHand},
		{name: "committed on and squashed", leave: func(e *sharedBranchEnv, kept *KeptRebase) {
			resolved(e, kept)
			e.write(ownFix, ownEdit)
			gitRun(e.t, e.mine, "add", ownFix)
			gitRun(e.t, e.mine, "commit", "--fixup", "HEAD")
			if out, err := e.resolverGit(kept, "rebase", "--interactive", "--autosquash", kept.Onto); err != nil {
				e.t.Fatalf("rebase --interactive: %v\n%s", err, out)
			}
		}},
		{name: "merged after an abort", leave: func(e *sharedBranchEnv, kept *KeptRebase) {
			gitRun(e.t, e.mine, "rebase", "--abort")
			if out, err := e.resolverGit(kept, "merge", kept.Onto); err == nil {
				e.t.Fatalf("merge = %s, want a conflict", out)
			}
			e.write(fileMine, resolvedEdit)
			gitRun(e.t, e.mine, "add", fileMine)
			gitRun(e.t, e.mine, "commit", "--no-edit")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, true)
			kept := e.keep()
			tt.leave(e, kept)
			before := e.snapshot()

			res, err := kept.RollBack(t.Context())

			if res != nil || err == nil || !strings.Contains(err.Error(), "since the rebase ended") {
				t.Fatalf("RollBack() = %+v, %v, want it refused", res, err)
			}
			if after := e.snapshot(); after != before {
				t.Errorf("after RollBack():\n%s\nwant:\n%s", after, before)
			}
			if e.ref(uncheckedRef(sharedBranch)) == "" {
				t.Error("the unchecked mark is gone")
			}
		})
	}
}

// TestKeptRebase_RollBackTakesACommitOfTheResolver has the resolver commit by
// hand before it continues, which is part of what the rebase made.
func TestKeptRebase_RollBackTakesACommitOfTheResolver(t *testing.T) {
	t.Parallel()
	e := newConflictEnv(t, true)
	before := e.head()
	kept := e.keep()
	e.write(fileMine, resolvedEdit)
	gitRun(t, e.mine, "add", fileMine)
	gitRun(t, e.mine, "commit", "-m", "by hand")
	if out, err := e.resolverGit(kept, "rebase", "--continue"); err != nil {
		t.Fatalf("rebase --continue: %v\n%s", err, out)
	}

	res, err := kept.RollBack(t.Context())

	if err != nil || e.head() != before || !strings.Contains(res.Detail, "discarded") {
		t.Errorf("RollBack() = %+v, %v at %s, want the branch back at %s", res, err, e.head(), before)
	}
}

// TestKeptRebase_QuitRebase has the rebase quit, which leaves HEAD detached.
func TestKeptRebase_QuitRebase(t *testing.T) {
	t.Parallel()
	e := newConflictEnv(t, true)
	kept := e.keep()
	gitRun(t, e.mine, "rebase", "--quit")

	res, err := kept.RollBack(t.Context())

	if res != nil || err == nil || !strings.Contains(err.Error(), "detached") {
		t.Fatalf("RollBack() = %+v, %v, want it refused", res, err)
	}
	if e.ref(uncheckedRef(sharedBranch)) == "" {
		t.Error("the unchecked mark is gone")
	}
	if _, err := kept.Accept(t.Context()); !errors.Is(err, ErrNotAccepted) {
		t.Errorf("Accept() = %v, want it refused", err)
	}
}
