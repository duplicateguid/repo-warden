package git

// What the clean-up of a merged branch keeps, with real git.

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// unpushedCommit gives mine a commit that was never pushed.
func (e *sharedBranchEnv) unpushedCommit(content string) {
	e.t.Helper()
	writeAndCommit(e.t, e.mine, fileMine, content, ownChange)
}

// keptRefs lists what is kept of the branches that were pruned.
func (e *sharedBranchEnv) keptRefs() string {
	e.t.Helper()
	return strings.TrimSpace(gitRun(e.t, e.mine, "for-each-ref", "--format=%(refname)", prunedRefsPrefix))
}

// assertKept syncs, and expects the merged branch to stay checked out as it was.
func (e *sharedBranchEnv) assertKept(detail string) {
	e.t.Helper()
	before := e.head()
	res, err := SyncRepo(e.t.Context(), e.mine)
	if err != nil {
		e.t.Fatalf("SyncRepo: %v", err)
	}
	if res.Status != SyncStatusSkipped || !strings.Contains(res.Detail, detail) || res.Changed {
		e.t.Fatalf("result = %+v, want skipped and unchanged: %s", res, detail)
	}
	if got := e.mineCurrentBranch(); got != sharedBranch || e.head() != before {
		e.t.Errorf("on %s at %s, want %s at %s", got, e.head(), sharedBranch, before)
	}
}

func unpushedDetail(count int) string {
	return fmt.Sprintf(detailKeptUnpushed, sharedBranch, count)
}

func TestSyncRepo_MergedBranchThatIsKept(t *testing.T) {
	t.Parallel()
	unknown := fmt.Sprintf(detailKeptUnknown, sharedBranch, reasonPrunedBefore)
	tests := []struct {
		name   string
		setup  func(e *sharedBranchEnv)
		detail string
	}{
		{
			name:   "a commit after the last push",
			setup:  func(e *sharedBranchEnv) { e.unpushedCommit("one\n"); e.deleteSharedBranchOnRemote() },
			detail: unpushedDetail(1),
		},
		{
			name: "two commits after the last push",
			setup: func(e *sharedBranchEnv) {
				e.unpushedCommit("one\n")
				e.unpushedCommit("two\n")
				e.deleteSharedBranchOnRemote()
			},
			detail: unpushedDetail(2),
		},
		{
			name: "an amend after the last push",
			setup: func(e *sharedBranchEnv) {
				e.unpushedCommit("one\n")
				gitRun(e.t, e.mine, "push", "origin", sharedBranch)
				gitRun(e.t, e.mine, "commit", "--amend", "-m", "reworded")
				gitRun(e.t, e.theirs, "push", "origin", "--delete", sharedBranch)
			},
			detail: unpushedDetail(1),
		},
		{
			name: "uncommitted changes as well",
			setup: func(e *sharedBranchEnv) {
				e.unpushedCommit("one\n")
				e.write(fileShared, mineEdit)
				e.deleteSharedBranchOnRemote()
			},
			detail: unpushedDetail(1),
		},
		{
			name: "pruned by a fetch of the user's",
			setup: func(e *sharedBranchEnv) {
				e.deleteSharedBranchOnRemote()
				gitRun(e.t, e.mine, "fetch", "--prune")
			},
			detail: unknown,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)

			e.assertKept(tt.detail)
			// The fetch of the first sync pruned the ref. The next one still knows.
			e.assertKept(tt.detail)
		})
	}
}

func TestSyncRepo_MergedBranchThatIsRemoved(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
	}{
		{
			name:  "behind what was pushed",
			setup: func(e *sharedBranchEnv) { e.collaboratorPushes(fileTheirs, "theirs\n"); gitRun(e.t, e.mine, "fetch") },
		},
		{
			name: "moved on to commits that the default branch has",
			setup: func(e *sharedBranchEnv) {
				e.advanceMain()
				gitRun(e.t, e.mine, "fetch")
				gitRun(e.t, e.mine, "merge", "--ff-only", "origin/main")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			e.deleteSharedBranchOnRemote()

			e.assertSynced(SyncStatusCleaned)

			if branches := e.mineBranches(); strings.Contains(branches, sharedBranch) {
				t.Errorf("merged branch still present: %q", branches)
			}
			if refs := e.keptRefs(); refs != "" {
				t.Errorf("kept refs = %q, want none", refs)
			}
		})
	}
}

// TestSyncRepo_KeptBranchThatIsPushedAgain has the user push what was kept, after
// which nothing is left of the clean-up.
func TestSyncRepo_KeptBranchThatIsPushedAgain(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.unpushedCommit("one\n")
	e.deleteSharedBranchOnRemote()
	e.assertKept(unpushedDetail(1))
	if got := e.keptRefs(); got != prunedRef(sharedBranch) {
		t.Fatalf("kept refs = %q, want %q", got, prunedRef(sharedBranch))
	}

	gitRun(t, e.mine, "push", "-u", "origin", sharedBranch)

	e.assertSynced(SyncStatusUnchanged)
	if refs := e.keptRefs(); refs != "" {
		t.Errorf("kept refs = %q, want none", refs)
	}
}

// TestSyncRepo_MergedBranchAfterAFetchThatFailed has a fetch that prunes the ref
// and then fails, on a second remote.
func TestSyncRepo_MergedBranchAfterAFetchThatFailed(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.deleteSharedBranchOnRemote()
	gitRun(t, e.mine, "remote", "add", "gone", t.TempDir()+"/nothing")

	if _, err := SyncRepo(t.Context(), e.mine); err == nil {
		t.Fatal("SyncRepo() succeeded, want the fetch to fail")
	}
	if branches := gitRun(t, e.mine, "branch", "-r"); slices.Contains(strings.Fields(branches), "origin/"+sharedBranch) {
		t.Fatalf("the fetch did not prune: %q", branches)
	}
	gitRun(t, e.mine, "remote", "remove", "gone")

	e.assertSynced(SyncStatusCleaned)
}

func TestSyncRepo_CleanupNamesTheDivergedDefaultBranch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
		want  string
		from  string
	}{
		{name: "current default branch", setup: func(*sharedBranchEnv) {}},
		{
			name: "default branch with commits of its own",
			setup: func(e *sharedBranchEnv) {
				e.toMain()
				writeAndCommit(e.t, e.mine, fileUnpushed, "work\n", ownChange)
				gitRun(e.t, e.mine, "checkout", sharedBranch)
				e.advanceMain()
			},
			want: "main",
			from: "origin/main",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			e.deleteSharedBranchOnRemote()

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusCleaned || res.DivergedBranch != tt.want || res.DivergedFrom != tt.from {
				t.Fatalf("SyncRepo() = %+v, %v, want cleaned with diverged %q from %q", res, err, tt.want, tt.from)
			}
		})
	}
}
