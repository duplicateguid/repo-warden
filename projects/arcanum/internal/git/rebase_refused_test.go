package git

// Results of a resolver that look finished and must not be pushed, and ones that
// must not be taken for that.

import (
	"errors"
	"strings"
	"testing"
)

const (
	ownHeading   = "Mine\n=======\n"
	theirHeading = "Theirs\n=======\n"
	threeHeads   = ownHeading + "\nTwo\n=======\n\nThree\n=======\n"
)

// keepOwnAgainst has mine and the default branch add fileMine with the contents,
// and returns the rebase that conflicts.
func keepOwnAgainst(t *testing.T, mine, upstream string) (*sharedBranchEnv, *KeptRebase) {
	t.Helper()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, mine, ownChange)
	e.pushToMain(fileMine, upstream)
	return e, e.keep()
}

// assertRefused requires Accept to refuse, for want, and to push nothing.
func (e *sharedBranchEnv) assertRefused(kept *KeptRebase, want string) {
	e.t.Helper()
	remote := e.remoteSHA()
	res, err := kept.Accept(e.t.Context())
	if res != nil || !errors.Is(err, ErrNotAccepted) || !strings.Contains(err.Error(), want) {
		e.t.Fatalf("Accept() = %+v, %v, want it refused: %s", res, err, want)
	}
	if e.remoteSHA() != remote {
		e.t.Fatal("a refused result was pushed")
	}
}

// TestKeptRebase_MarkersByKind has underlines of headings, which look like the
// line between the sides of a conflict.
func TestKeptRebase_MarkersByKind(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		mine     string
		upstream string
		resolved string
		refused  bool
	}{
		{name: "markers in place of headings", mine: threeHeads, upstream: upstreamEdit, resolved: markedContent, refused: true},
		{name: "one marker", mine: threeHeads, upstream: upstreamEdit, resolved: "<<<<<<< HEAD\n" + ownHeading, refused: true},
		{name: "the headings of both sides", mine: ownHeading, upstream: theirHeading, resolved: ownHeading + "\n" + theirHeading},
		{name: "a heading of its own", mine: ownEdit, upstream: upstreamEdit, resolved: ownHeading},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, kept := keepOwnAgainst(t, tt.mine, tt.upstream)
			e.resolve(kept, fileMine, tt.resolved)

			if tt.refused {
				e.assertRefused(kept, "conflict markers are left in "+fileMine)
				return
			}
			if res, err := kept.Accept(t.Context()); err != nil || res.Status != SyncStatusSynced {
				t.Fatalf("Accept() = %+v, %v, want it synced", res, err)
			}
		})
	}
}

// TestKeptRebase_RefusedCommitReplaced has the resolver skip a commit and add
// another, which leaves as many commits as there were to replay.
func TestKeptRebase_RefusedCommitReplaced(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	writeAndCommit(t, e.mine, fileTheirs, ownEdit, ownChange)
	e.pushToMain(fileMine, upstreamEdit)
	kept := e.keep()
	if out, err := e.resolverGit(kept, "rebase", "--skip"); err != nil {
		t.Fatalf("rebase --skip: %v\n%s", err, out)
	}
	writeAndCommit(t, e.mine, fileWIP, contentWIP, "extra")

	e.assertRefused(kept, "is missing a commit")
}

// TestKeptRebase_RefusedAsASyncWouldBe has the remote hold the change of a
// commit of the branch already, which git drops without a word. A sync that
// rebases onto the remote calls that diverged.
func TestKeptRebase_RefusedAsASyncWouldBe(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileTheirs, upstreamEdit, ownChange)
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	e.collaboratorPushes(fileTheirs, upstreamEdit)
	e.collaboratorPushes(fileMine, upstreamEdit)
	kept := e.keep()
	e.resolve(kept, fileMine, resolvedEdit)

	e.assertRefused(kept, "diverged")
}

// TestKeptRebase_RefusedMerge has the resolver abort the rebase and merge in its
// place, which gives a tip that has all of the base too.
func TestKeptRebase_RefusedMerge(t *testing.T) {
	t.Parallel()
	e := newConflictEnv(t, true)
	kept := e.keep()
	gitRun(t, e.mine, "rebase", "--abort")
	if out, err := e.resolverGit(kept, "merge", kept.Onto); err == nil {
		t.Fatalf("merge = %s, want a conflict", out)
	}
	e.write(fileMine, resolvedEdit)
	gitRun(t, e.mine, "add", fileMine)
	gitRun(t, e.mine, "commit", "--no-edit")

	e.assertRefused(kept, "was not rebased")
}
