package git

// What RollBack must not take away: a result that is on origin already, a rebase
// of the user's own, and a file that git does not track.

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const ownFix = "fix"

// pushResult has the user push what the resolver made of the branch.
func (e *sharedBranchEnv) pushResult() {
	e.t.Helper()
	gitRun(e.t, e.mine, "push", "--force-with-lease", "origin", sharedBranch)
}

// TestKeptRebase_RollBackLeavesWhatIsPushed has the result reach origin before
// the roll back, as when the process died and the user went on, or when it died
// right after Accept.
func TestKeptRebase_RollBackLeavesWhatIsPushed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		then func(e *sharedBranchEnv, kept *KeptRebase)
	}{
		{name: "pushed by the user", then: func(e *sharedBranchEnv, _ *KeptRebase) { e.pushResult() }},
		{name: "committed on and pushed", then: func(e *sharedBranchEnv, _ *KeptRebase) {
			writeAndCommit(e.t, e.mine, ownFix, ownEdit, ownFix)
			e.pushResult()
		}},
		{name: "pushed and committed on", then: func(e *sharedBranchEnv, _ *KeptRebase) {
			e.pushResult()
			writeAndCommit(e.t, e.mine, ownFix, ownEdit, ownFix)
		}},
		{name: "pushed and amended", then: func(e *sharedBranchEnv, _ *KeptRebase) {
			writeAndCommit(e.t, e.mine, ownFix, ownEdit, ownFix)
			e.pushResult()
			e.write(ownFix, resolvedEdit)
			gitRun(e.t, e.mine, "commit", "--all", "--amend", "--no-edit")
		}},
		{name: "pushed and squashed", then: func(e *sharedBranchEnv, _ *KeptRebase) {
			writeAndCommit(e.t, e.mine, ownFix, ownEdit, ownFix)
			e.pushResult()
			gitRun(e.t, e.mine, "reset", "--soft", "HEAD~2")
			gitRun(e.t, e.mine, "commit", "-m", "squashed")
		}},
		{name: "accepted", then: func(e *sharedBranchEnv, kept *KeptRebase) {
			if _, err := kept.Accept(e.t.Context()); err != nil {
				e.t.Fatalf("Accept() = %v", err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, true)
			kept := e.keep()
			e.resolve(kept, fileMine, resolvedEdit)
			tt.then(e, kept)
			head, remote := e.head(), e.remoteSHA()

			res, err := kept.RollBack(t.Context())

			if err != nil || res.Status != SyncStatusSkipped || !strings.Contains(res.Detail, "on origin") {
				t.Fatalf("RollBack() = %+v, %v, want the branch left", res, err)
			}
			if e.head() != head {
				t.Errorf("head = %s, want it left at %s", e.head(), head)
			}
			e.assertNoMarks()
			if _, err := SyncRepo(t.Context(), e.mine, KeepConflict()); err != nil {
				t.Fatalf("SyncRepo() = %v", err)
			}
			// The next sync may push what the user rewrote, and nothing else
			// that drops what was pushed.
			if got := e.remoteSHA(); got != remote && got != head && gitBare(t, e.remote, "merge-base", remote, got) != remote {
				t.Errorf("origin went from %s to %s, which drops what was pushed", remote, got)
			}
		})
	}
}

// TestKeptRebase_RollBackKeepsAPushedFirstRebase has the branch pushed while
// the rebase onto the default branch is stopped, after the one onto the branch
// on the remote. The abort returns to what was pushed, and there it stays.
func TestKeptRebase_RollBackKeepsAPushedFirstRebase(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	e.collaboratorPushes(fileTheirs, upstreamEdit)
	e.pushToMain(fileMine, upstreamEdit)
	kept := e.keep()
	e.pushResult()

	res, err := kept.RollBack(t.Context())

	if err != nil || res.Status != SyncStatusFailed {
		t.Fatalf("RollBack() = %+v, %v, want the rebase aborted", res, err)
	}
	e.assertNotRebasing()
	if e.head() != kept.OrigHead || e.remoteSHA() != kept.OrigHead {
		t.Errorf("head = %s, origin = %s, want both at %s", e.head(), e.remoteSHA(), kept.OrigHead)
	}
}

// TestKeptRebase_PublishedGitFails has git fail to compare the branch with what
// was pushed, which must not end in a moved branch.
func TestKeptRebase_PublishedGitFails(t *testing.T) {
	t.Parallel()
	for _, stopped := range []bool{true, false} {
		t.Run(fmt.Sprintf("stopped %v", stopped), func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
			e.collaboratorPushes(fileTheirs, upstreamEdit)
			e.pushToMain(fileMine, upstreamEdit)
			kept := e.keep()
			e.pushResult()
			if !stopped {
				e.resolve(kept, fileMine, resolvedEdit)
			}
			head := e.head()
			unroute := routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
				return args[0] == gitSubcmdMergeBase, "", errTest
			}})

			_, err := kept.RollBack(t.Context())
			unroute()

			if !errors.Is(err, errTest) || e.head() != head {
				t.Errorf("RollBack() = %v at %s, want %v and the branch left at %s", err, e.head(), errTest, head)
			}
		})
	}
}

// TestKeptRebase_RollBackAfterAResetToOrigin has the resolver throw the commits
// of the branch away for what origin had all along, which is not a push.
func TestKeptRebase_RollBackAfterAResetToOrigin(t *testing.T) {
	t.Parallel()
	e := newConflictEnv(t, false)
	before := e.head()
	kept := e.keep()
	gitRun(t, e.mine, "rebase", "--abort")
	gitRun(t, e.mine, "reset", "--hard", kept.Onto)

	res, err := kept.RollBack(t.Context())

	if err != nil || e.head() != before {
		t.Errorf("RollBack() = %+v, %v at %s, want the branch back at %s", res, err, e.head(), before)
	}
}

// TestKeptRebase_RollBackLeavesAnotherRebase has the user abort the kept rebase,
// commit, and rebase onto the same commit.
func TestKeptRebase_RollBackLeavesAnotherRebase(t *testing.T) {
	t.Parallel()
	e := newConflictEnv(t, true)
	kept := e.keep()
	gitRun(t, e.mine, "rebase", "--abort")
	writeAndCommit(t, e.mine, ownFix, ownEdit, ownFix)
	if out, err := e.resolverGit(kept, "rebase", kept.Onto); err == nil {
		t.Fatalf("rebase = %s, want a conflict", out)
	}
	before := e.snapshot()

	res, err := kept.RollBack(t.Context())

	if res != nil || err == nil || !strings.Contains(err.Error(), "another rebase is in progress") {
		t.Fatalf("RollBack() = %+v, %v, want it refused", res, err)
	}
	if after := e.snapshot(); after != before {
		t.Errorf("after RollBack():\n%s\nwant:\n%s", after, before)
	}
}

// TestKeptRebase_RollBackKeepsAnIgnoredFile has upstream stop tracking a file
// and ignore it, and the user write a new one while the rebase is away from the
// commits that have it.
func TestKeptRebase_RollBackKeepsAnIgnoredFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		ended bool
	}{
		{name: "stopped"},
		{name: "ended", ended: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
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
			if tt.ended {
				e.resolve(kept, fileMine, resolvedEdit)
			}
			e.write(fileEnv, envEdit)
			head := e.head()

			res, err := kept.RollBack(t.Context())

			if res != nil || err == nil || !strings.Contains(err.Error(), fileEnv) {
				t.Errorf("RollBack() = %+v, %v, want it to name %s", res, err, fileEnv)
			}
			assertFile(t, e.mine, fileEnv, envEdit)
			if e.head() != head {
				t.Errorf("head = %s, want it left at %s", e.head(), head)
			}
		})
	}
}
