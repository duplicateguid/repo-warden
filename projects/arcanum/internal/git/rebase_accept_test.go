package git

// The two ends of a kept rebase: what Accept pushes and refuses, and where
// RollBack leaves the branch.

import (
	"errors"
	"strings"
	"testing"
)

const (
	markedContent = "<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> own change\n"
	fixtureLines  = "a merge leaves:\n<<<<<<< ours\n=======\n>>>>>>> theirs\n"
	otherBranch   = "elsewhere"
)

func (e *sharedBranchEnv) assertNoMarks() {
	e.t.Helper()
	if got := e.ref(uncheckedRef(sharedBranch)); got != "" {
		e.t.Errorf("unchecked ref = %q, want none", got)
	}
}

func TestKeptRebase_Accept(t *testing.T) {
	t.Parallel()
	for _, tt := range conflictCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, tt.ontoDefault)
			before := e.head()
			kept := e.keep()
			e.resolve(kept, fileMine, resolvedEdit)

			res, err := kept.Accept(t.Context())

			onto := remoteOriginPrefix + kept.target()
			if err != nil || res.Status != SyncStatusSynced || res.Detail != "rebased onto "+onto || !res.Changed {
				t.Fatalf("Accept() = %+v, %v, want it synced onto %s", res, err, onto)
			}
			if e.remoteSHA() != e.head() {
				t.Error("the result was not pushed")
			}
			e.assertNoMarks()
			if got := e.ref(preRebaseRef(sharedBranch)); got != before {
				t.Errorf("pre-rebase ref = %q, want %q until the next sync", got, before)
			}
			e.assertSynced(SyncStatusUnchanged)
			if got := e.ref(preRebaseRef(sharedBranch)); got != "" {
				t.Errorf("pre-rebase ref = %q, want it gone", got)
			}
		})
	}
}

// TestKeptRebase_AcceptKeepsMarkersOfTheBranch has a file that had lines like
// conflict markers before the rebase.
func TestKeptRebase_AcceptKeepsMarkersOfTheBranch(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileTheirs, fixtureLines, ownChange)
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	e.pushToMain(fileMine, upstreamEdit)
	kept := e.keep()
	e.resolve(kept, fileMine, resolvedEdit)

	res, err := kept.Accept(t.Context())

	if err != nil || res.Status != SyncStatusSynced {
		t.Fatalf("Accept() = %+v, %v, want it synced", res, err)
	}
}

// refusedCase is what a resolver leaves that Accept must not push.
type refusedCase struct {
	name string
	// leave does what the resolver does with the stopped rebase.
	leave func(e *sharedBranchEnv, kept *KeptRebase)
	want  string
	// discards says that RollBack takes back a rebase that had ended.
	discards bool
	// onBranch is the branch that is checked out after RollBack.
	onBranch string
}

func refusedCases() []refusedCase {
	resolved := func(e *sharedBranchEnv, kept *KeptRebase) { e.resolve(kept, fileMine, resolvedEdit) }
	return []refusedCase{
		{name: "not ended", leave: func(*sharedBranchEnv, *KeptRebase) {}, want: detailInProgress},
		{
			name:  "aborted",
			leave: func(e *sharedBranchEnv, _ *KeptRebase) { gitRun(e.t, e.mine, "rebase", "--abort") },
			want:  "where it was",
		},
		{
			name: "markers left",
			leave: func(e *sharedBranchEnv, kept *KeptRebase) {
				e.resolve(kept, fileMine, markedContent)
			},
			want:     "conflict markers are left in " + fileMine,
			discards: true,
		},
		{
			name: "the commit skipped",
			leave: func(e *sharedBranchEnv, kept *KeptRebase) {
				if out, err := e.resolverGit(kept, "rebase", "--skip"); err != nil {
					e.t.Fatalf("rebase --skip: %v\n%s", err, out)
				}
			},
			want:     "is missing a commit that was to be replayed: 1 of 1",
			discards: true,
		},
		{
			name: "the commit resolved away",
			leave: func(e *sharedBranchEnv, kept *KeptRebase) {
				e.resolve(kept, fileMine, upstreamEdit)
			},
			want:     "is missing a commit",
			discards: true,
		},
		{
			name: "the branch moved elsewhere",
			leave: func(e *sharedBranchEnv, kept *KeptRebase) {
				resolved(e, kept)
				gitRun(e.t, e.mine, "reset", "--hard", kept.Back)
				writeAndCommit(e.t, e.mine, fileWIP, contentWIP, ownChange)
			},
			want: "does not descend from origin/main",
		},
		{
			name: "another branch checked out",
			leave: func(e *sharedBranchEnv, kept *KeptRebase) {
				resolved(e, kept)
				gitRun(e.t, e.mine, "checkout", "-b", otherBranch, kept.Onto)
			},
			want:     otherBranch + " is checked out",
			discards: true,
			onBranch: otherBranch,
		},
		{
			name: "files in conflict",
			leave: func(e *sharedBranchEnv, kept *KeptRebase) {
				resolved(e, kept)
				e.write(fileShared, mineEdit)
				gitRun(e.t, e.mine, "stash", "push")
				writeAndCommit(e.t, e.mine, fileShared, upstreamEdit, ownChange)
				if out, err := e.resolverGit(kept, "stash", "pop"); err == nil {
					e.t.Fatalf("stash pop = %s, want a conflict", out)
				}
			},
			want: "files are in conflict: " + fileShared,
		},
	}
}

func TestKeptRebase_Refused(t *testing.T) {
	t.Parallel()
	for _, tt := range refusedCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, true)
			before, remote := e.head(), e.remoteSHA()
			kept := e.keep()
			tt.leave(e, kept)

			res, err := kept.Accept(t.Context())

			if res != nil || !errors.Is(err, ErrNotAccepted) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Accept() = %+v, %v, want it refused: %s", res, err, tt.want)
			}
			if e.remoteSHA() != remote {
				t.Fatal("a refused result was pushed")
			}
			if tt.name == "files in conflict" {
				// Git cannot go back over unmerged files, so the mark stays.
				if _, err := kept.RollBack(t.Context()); err == nil || e.ref(uncheckedRef(sharedBranch)) == "" {
					t.Errorf("RollBack() = %v, want it refused and the mark kept", err)
				}
				return
			}
			e.assertRolledBack(kept, before, tt)
		})
	}
}

// assertRolledBack rolls back what Accept refused. A branch that the resolver
// moved off the result of the rebase stays.
func (e *sharedBranchEnv) assertRolledBack(kept *KeptRebase, before string, tt refusedCase) {
	e.t.Helper()
	want := before
	if tt.name == "the branch moved elsewhere" {
		want = e.head()
	}
	res, err := kept.RollBack(e.t.Context())
	if err != nil {
		e.t.Fatalf("RollBack() = %v", err)
	}
	if res.Status != SyncStatusFailed || !strings.Contains(res.Detail, "auto-aborted") || res.Changed {
		e.t.Errorf("RollBack() = %+v, want what an aborted conflict gives", res)
	}
	if got := strings.Contains(res.Detail, "discarded the result"); got != tt.discards {
		e.t.Errorf("Detail = %q, want a discarded result named: %v", res.Detail, tt.discards)
	}
	if got := e.commitOf(sharedBranch); got != want {
		e.t.Errorf("%s = %s, want %s", sharedBranch, got, want)
	}
	branch := tt.onBranch
	if branch == "" {
		branch = sharedBranch
	}
	if got := e.mineCurrentBranch(); got != branch {
		e.t.Errorf("on %s, want %s", got, branch)
	}
	e.assertNoMarks()
}

// TestKeptRebase_AbortedAfterTheRemoteRebase has the resolver abort a rebase
// onto the default branch that followed one onto the branch on the remote. The
// abort leaves the first one, which RollBack takes back.
func TestKeptRebase_AbortedAfterTheRemoteRebase(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	e.collaboratorPushes(fileTheirs, upstreamEdit)
	e.pushToMain(fileMine, upstreamEdit)
	before := e.head()
	kept := e.keep()
	gitRun(t, e.mine, "rebase", "--abort")
	if kept.OrigHead == kept.Back || e.head() != kept.OrigHead {
		t.Fatalf("OrigHead = %s, Back = %s, head = %s, want the branch rebased once", kept.OrigHead, kept.Back, e.head())
	}

	if _, err := kept.Accept(t.Context()); !errors.Is(err, ErrNotAccepted) {
		t.Fatalf("Accept() = %v, want it refused", err)
	}
	res, err := kept.RollBack(t.Context())

	if err != nil || e.head() != before || strings.Contains(res.Detail, "discarded") {
		t.Errorf("RollBack() = %+v, %v at %s, want the branch back at %s", res, err, e.head(), before)
	}
	e.assertNoMarks()
}

// TestKeptRebase_RefusedInALaterCommit has markers left in a file that was not
// in conflict where the rebase first stopped.
func TestKeptRebase_RefusedInALaterCommit(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	writeAndCommit(t, e.mine, fileTheirs, ownEdit, ownChange)
	e.pushToMain(fileMine, upstreamEdit)
	e.pushToMain(fileTheirs, upstreamEdit)
	kept := e.keep()
	e.write(fileMine, resolvedEdit)
	gitRun(t, e.mine, "add", fileMine)
	if out, err := e.resolverGit(kept, "rebase", "--continue"); err == nil {
		t.Fatalf("rebase --continue = %s, want a second conflict", out)
	}
	e.resolve(kept, fileTheirs, markedContent)

	_, err := kept.Accept(t.Context())

	if !errors.Is(err, ErrNotAccepted) || !strings.Contains(err.Error(), fileTheirs) {
		t.Errorf("Accept() = %v, want it refused for %s", err, fileTheirs)
	}
}

func TestKeptRebase_RollBack(t *testing.T) {
	t.Parallel()
	for _, tt := range conflictCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, tt.ontoDefault)
			before, remote := e.head(), e.remoteSHA()
			kept := e.keep()

			res, err := kept.RollBack(t.Context())

			if err != nil {
				t.Fatalf("RollBack() = %v", err)
			}
			e.assertNotRebasing()
			if e.head() != before || e.remoteSHA() != remote || res.Changed {
				t.Errorf("RollBack() = %+v at %s, want nothing changed", res, e.head())
			}
			e.assertNoMarks()
			assertFile(t, e.mine, fileMine, ownEdit)
			// The same as a sync that does not keep the conflict.
			plain, err := SyncRepo(t.Context(), e.mine)
			if err != nil || plain.Status != res.Status || plain.DivergedBranch != res.DivergedBranch || plain.DivergedFrom != res.DivergedFrom || plain.Kept != nil {
				t.Errorf("SyncRepo() = %+v, %v, want like %+v", plain, err, res)
			}
		})
	}
}

// TestKeptRebase_RollBackRefused has states in which going back would take away
// something that is not the rebase's.
func TestKeptRebase_RollBackRefused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		leave func(e *sharedBranchEnv, kept *KeptRebase)
		want  string
	}{
		{
			name: "another rebase",
			leave: func(e *sharedBranchEnv, _ *KeptRebase) {
				gitRun(e.t, e.mine, "rebase", "--abort")
				gitRun(e.t, e.mine, "checkout", "-b", otherBranch)
				if out, err := e.resolverGit(&KeptRebase{}, "rebase", "origin/main"); err == nil {
					e.t.Fatalf("rebase = %s, want a conflict", out)
				}
			},
			want: "another rebase is in progress",
		},
		{
			name: "an edit over the result",
			leave: func(e *sharedBranchEnv, kept *KeptRebase) {
				e.resolve(kept, fileMine, resolvedEdit)
				e.write(fileMine, mineEdit)
			},
			want: "reset to",
		},
		{
			name: "the branch checked out in another worktree",
			leave: func(e *sharedBranchEnv, kept *KeptRebase) {
				e.resolve(kept, fileMine, resolvedEdit)
				gitRun(e.t, e.mine, "checkout", "-b", otherBranch)
				gitRun(e.t, e.mine, "worktree", "add", e.t.TempDir()+"/linked", sharedBranch)
			},
			want: "moving " + sharedBranch,
		},
		{
			name: "the branch deleted",
			leave: func(e *sharedBranchEnv, kept *KeptRebase) {
				e.resolve(kept, fileMine, resolvedEdit)
				gitRun(e.t, e.mine, "checkout", "-b", otherBranch)
				gitRun(e.t, e.mine, "branch", "-D", sharedBranch)
			},
			want: "is gone",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, true)
			kept := e.keep()
			tt.leave(e, kept)
			before := e.snapshot()

			res, err := kept.RollBack(t.Context())

			if res != nil || err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("RollBack() = %+v, %v, want an error with %q", res, err, tt.want)
			}
			if after := e.snapshot(); after != before {
				t.Errorf("after RollBack():\n%s\nwant:\n%s", after, before)
			}
		})
	}
}

// TestSyncRepo_LeavesAnUncheckedResult has a sync run after the resolver has
// ended the rebase and before its result is accepted.
func TestSyncRepo_LeavesAnUncheckedResult(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// then is what happens to the result before the sync.
		then func(e *sharedBranchEnv, kept *KeptRebase)
		want string
		// drops says that the mark is dropped, and the sync goes on.
		drops bool
	}{
		{name: "not accepted", then: func(*sharedBranchEnv, *KeptRebase) {}, want: SyncStatusSkipped},
		{
			name: "committed on",
			then: func(e *sharedBranchEnv, _ *KeptRebase) { writeAndCommit(e.t, e.mine, fileWIP, contentWIP, ownChange) },
			want: SyncStatusSkipped,
		},
		{
			name: "pushed by the user",
			then: func(e *sharedBranchEnv, _ *KeptRebase) {
				gitRun(e.t, e.mine, "push", "--force-with-lease", "origin", sharedBranch)
			},
			want: SyncStatusUnchanged, drops: true,
		},
		{
			name: "put back by the user",
			then: func(e *sharedBranchEnv, _ *KeptRebase) {
				gitRun(e.t, e.mine, "reset", "--keep", preRebaseRef(sharedBranch))
			},
			// The rebase conflicts again and is aborted.
			want: SyncStatusFailed, drops: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, true)
			kept := e.keep()
			e.resolve(kept, fileMine, resolvedEdit)
			tt.then(e, kept)
			remote := e.remoteSHA()

			res := e.assertSynced(tt.want)

			if tt.drops {
				e.assertNoMarks()
				return
			}
			if !strings.Contains(res.Detail, "has not been accepted") || e.remoteSHA() != remote {
				t.Errorf("SyncRepo() = %+v, want the branch left alone", res)
			}
		})
	}
}

// TestKeptRebase_AcceptPushFails has the remote branch move while the resolver
// is at work, so the lease no longer holds.
func TestKeptRebase_AcceptPushFails(t *testing.T) {
	t.Parallel()
	e := newConflictEnv(t, true)
	before := e.head()
	kept := e.keep()
	e.resolve(kept, fileMine, resolvedEdit)
	gitRun(t, e.theirs, "checkout", sharedBranch)
	e.collaboratorPushes(fileTheirs, upstreamEdit)
	remote := e.remoteSHA()

	res, err := kept.Accept(t.Context())

	if err != nil || res.Status != SyncStatusFailed || !strings.Contains(res.Detail, "push failed (reverted)") || res.Changed {
		t.Fatalf("Accept() = %+v, %v, want the push to fail", res, err)
	}
	if e.head() != before || e.remoteSHA() != remote {
		t.Errorf("head = %s, remote = %s, want %s and %s", e.head(), e.remoteSHA(), before, remote)
	}
	e.assertNoMarks()
}

// TestKeptRebase_GitFails has git fail at one question of Accept or RollBack,
// which must never end in a push or a moved branch.
func TestKeptRebase_GitFails(t *testing.T) {
	t.Parallel()
	accept := func(e *sharedBranchEnv, kept *KeptRebase) error {
		_, err := kept.Accept(e.t.Context())
		return err
	}
	rollBack := func(e *sharedBranchEnv, kept *KeptRebase) error {
		_, err := kept.RollBack(e.t.Context())
		return err
	}
	starts := func(want ...string) func([]string) bool {
		return func(args []string) bool {
			return strings.HasPrefix(strings.Join(args, " "), strings.Join(want, " "))
		}
	}
	tests := []struct {
		name  string
		end   func(e *sharedBranchEnv, kept *KeptRebase) error
		fails func(args []string) bool
	}{
		{name: "git directory", end: accept, fails: starts(gitSubcmdRevParse, "--git-dir")},
		{name: "current branch", end: accept, fails: starts("branch", flagShowCurrent)},
		{name: "files in conflict", end: accept, fails: starts("diff", "--name-only")},
		{name: "head", end: accept, fails: starts(gitSubcmdRevParse, "HEAD")},
		{name: "ancestor", end: accept, fails: starts(gitSubcmdMergeBase)},
		{name: "authors", end: accept, fails: starts("log", flagNoMerges)},
		{name: "files of the commits", end: accept, fails: starts("diff", flagRaw)},
		{name: "content", end: accept, fails: starts(gitSubcmdCatFile)},
		{name: "git directory of a roll back", end: rollBack, fails: starts(gitSubcmdRevParse, "--git-dir")},
		{name: "ancestor of a roll back", end: rollBack, fails: starts(gitSubcmdMergeBase)},
		{name: "current branch of a roll back", end: rollBack, fails: starts("branch", flagShowCurrent)},
		{name: "files that a roll back writes", end: rollBack, fails: starts("diff", flagRaw)},
		{name: "reflog of a roll back", end: rollBack, fails: starts(gitSubcmdReflog)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, true)
			kept := e.keep()
			e.resolve(kept, fileMine, resolvedEdit)
			head, remote := e.head(), e.remoteSHA()
			unroute := routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
				return tt.fails(args), "", errTest
			}})

			err := tt.end(e, kept)
			unroute()

			if !errors.Is(err, errTest) {
				t.Errorf("err = %v, want %v", err, errTest)
			}
			if e.head() != head || e.remoteSHA() != remote {
				t.Error("the branch or the remote moved")
			}
		})
	}
}

// TestKeptRebase_OntoRemoteRollBackError has the question fail that names the
// branch as diverged.
func TestKeptRebase_OntoRemoteRollBackError(t *testing.T) {
	t.Parallel()
	e := newConflictEnv(t, false)
	kept := e.keep()
	routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		return args[0] == gitSubcmdMergeBase, "", errTest
	}})

	res, err := kept.RollBack(t.Context())

	if res != nil || !errors.Is(err, errTest) {
		t.Errorf("RollBack() = %+v, %v, want %v", res, err, errTest)
	}
}

func TestConflictMarker(t *testing.T) {
	t.Parallel()
	tests := []struct {
		content string
		want    int
	}{
		{content: markedContent, want: 2},
		{content: "<<<<<<< ours\r\n||||||| base\r\n=======\r\n>>>>>>> theirs\r\n", want: 3},
		{content: "<<<<<<<<< long\n", want: 1},
		{content: "a <<<<<<< b\n<<<<<<<x\n>>>>>> \n", want: 0},
		{content: "heading\n=======\n", want: 0},
	}
	for _, tt := range tests {
		if got := len(conflictMarker.FindAllString(tt.content, -1)); got != tt.want {
			t.Errorf("markers in %q = %d, want %d", tt.content, got, tt.want)
		}
	}
}

func TestLacking(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		wanted, have []string
		want         int
	}{
		{name: "all there, and one more", wanted: []string{"a", "b"}, have: []string{"b", "c", "a"}},
		{name: "one gone, one added", wanted: []string{"a", "b"}, have: []string{"b", "c"}, want: 1},
		{name: "one of two alike", wanted: []string{"a", "a"}, have: []string{"a"}, want: 1},
		{name: "nothing wanted", have: []string{"a"}},
	}
	for _, tt := range tests {
		if got := lacking(tt.wanted, tt.have); got != tt.want {
			t.Errorf("%s: lacking() = %d, want %d", tt.name, got, tt.want)
		}
	}
}
