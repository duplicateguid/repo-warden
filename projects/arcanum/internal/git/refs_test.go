package git

// A tag is found before a branch or a remote-tracking ref of the same short
// name. These tests have one in the way of each.

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

const (
	tagDefault       = "main"
	tagOriginDefault = remoteOriginPrefix + tagDefault
)

// tagFirstCommit adds a tag at the first commit, which none of the refs that the
// tests move is at.
func (e *sharedBranchEnv) tagFirstCommit(name string) {
	e.t.Helper()
	gitRun(e.t, e.mine, "tag", name, gitRun(e.t, e.mine, "rev-list", "--max-parents=0", "HEAD"))
}

func TestSyncRepo_TagNamedLikeARef(t *testing.T) {
	t.Parallel()
	tags := map[string]string{
		"like the branch":                   sharedBranch,
		"like the branch on origin":         remoteBranchP,
		"like the default branch":           tagDefault,
		"like the default branch on origin": tagOriginDefault,
	}
	moves := map[string]struct {
		theirs, mine, main bool
	}{
		"behind":             {theirs: true, main: true},
		"diverged":           {theirs: true, mine: true, main: true},
		"commits to push":    {mine: true},
		"behind the default": {main: true},
	}
	for tagName, tag := range tags {
		for moveName, move := range moves {
			t.Run("tag "+tagName+", "+moveName, func(t *testing.T) {
				t.Parallel()
				e := newSharedBranchEnv(t)
				var want []string
				if move.theirs {
					e.collaboratorPushes(fileTheirs, "theirs\n")
					want = append(want, fileTheirs)
				}
				if move.mine {
					writeAndCommit(t, e.mine, fileMine, "mine\n", "local change")
					want = append(want, fileMine)
				}
				if move.main {
					e.advanceMain()
					want = append(want, fileMain)
				}
				e.tagFirstCommit(tag)

				res, err := SyncRepo(t.Context(), e.mine)
				if err != nil {
					t.Fatalf("SyncRepo: %v", err)
				}
				if res.Status != SyncStatusSynced {
					t.Fatalf("Status = %q (%s), want synced", res.Status, res.Detail)
				}
				for _, file := range want {
					if !e.mineHas(file) || !e.remoteHas(file) {
						t.Errorf("%s is missing locally or on origin", file)
					}
				}
				if got, want := e.head(), e.remoteSHA(); got != want {
					t.Errorf("local HEAD %s != remote %s", got, want)
				}
			})
		}
	}
}

func TestSyncRepo_TagNamedLikeTheDefaultBranchOfAMergedBranch(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", "local change")
	gitRun(t, e.mine, "push", "origin", sharedBranch)
	gitRun(t, e.mine, "tag", tagDefault)
	gitRun(t, e.mine, "branch", "--unset-upstream", tagDefault)
	e.advanceMain()
	e.deleteSharedBranchOnRemote()

	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil {
		t.Fatalf("SyncRepo: %v", err)
	}
	if res.Status != SyncStatusCleaned || !strings.Contains(res.Detail, "removed") {
		t.Fatalf("result = %q (%s), want the branch removed", res.Status, res.Detail)
	}
	if !e.mineHas(fileMain) {
		t.Error("the default branch was not brought forward")
	}
}

func TestPull_TagNamedLikeTheBranchOfASkippedRemote(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.tagFirstCommit(sharedBranch)
	gitRun(t, e.mine, "config", "remote.origin"+keySkipFetchAll, "true")
	e.collaboratorPushes(fileTheirs, "theirs\n")

	if err := Pull(t.Context(), e.mine); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if !e.mineHas(fileTheirs) {
		t.Error("Pull reported success without fetching")
	}
}

func TestGetCurrentBranch_Repository(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, want string
		prepare    func(e *sharedBranchEnv)
	}{
		{name: "tag named like the branch", want: sharedBranch, prepare: func(e *sharedBranchEnv) { e.tagFirstCommit(sharedBranch) }},
		{name: "detached", want: "HEAD", prepare: func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "checkout", "--detach") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.prepare(e)
			got, err := GetCurrentBranch(t.Context(), e.mine)
			if err != nil || got != tt.want {
				t.Errorf("GetCurrentBranch() = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestGetDefaultBranch_TagNamedLikeTheBranchOnOrigin(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "update-ref", "refs/remotes/origin/master", "refs/remotes/origin/main")
	gitRun(t, e.mine, "remote", "set-head", "origin", "--delete")
	gitRun(t, e.mine, "update-ref", "-d", "refs/remotes/origin/main")
	gitRun(t, e.mine, "tag", tagOriginDefault)

	got, err := GetDefaultBranch(t.Context(), e.mine)
	if err != nil || got != "master" {
		t.Errorf("GetDefaultBranch() = %q, %v, want master", got, err)
	}
}

func TestListWorktrees_TagNamedLikeTheDefaultBranch(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "checkout", tagDefault)
	writeAndCommit(t, e.mine, fileMain, "main\n", "work")
	gitRun(t, e.mine, "worktree", "add", "-b", "merged", filepath.Join(t.TempDir(), "merged"))
	e.tagFirstCommit(tagDefault)

	worktrees, err := ListWorktrees(t.Context(), e.mine)
	if err != nil {
		t.Fatalf("ListWorktrees: %v", err)
	}
	for _, wt := range worktrees {
		if !wt.IsMain && !wt.Merged {
			t.Errorf("worktree of %s is not reported as merged", wt.Branch)
		}
	}
}

// matchingRunner fails the commands that match, and runs the others.
type matchingRunner struct {
	Runner
	match func(args []string) bool
}

var errMergeBase = errors.New("merge-base failed")

func (r matchingRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	if r.match(args) {
		return "", errMergeBase
	}
	return r.Runner.Run(ctx, repoPath, args...)
}

func TestSyncRepo_FailedAncestorCheckIsNotDivergence(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileShared, "mine\n", "local change")
	e.collaboratorPushes(fileShared, "theirs\n")
	start := e.head()
	routeRunner(t, matchingRunner{Runner: execRunner{}, match: func(args []string) bool {
		return len(args) == 4 && args[0] == gitSubcmdMergeBase && args[1] == flagIsAncestor && args[2] == start
	}})

	res, err := SyncRepo(t.Context(), e.mine)
	if !errors.Is(err, errMergeBase) {
		t.Fatalf("SyncRepo() = %+v, %v, want the failure of merge-base", res, err)
	}
	if got := e.head(); got != start {
		t.Errorf("HEAD = %s, want %s", got, start)
	}
}

func TestShortRef(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		localRef("feature/x"):  "feature/x",
		remoteRef("feature/x"): "origin/feature/x",
		"@{upstream}":          "@{upstream}",
	}
	for ref, want := range tests {
		if got := shortRef(ref); got != want {
			t.Errorf("shortRef(%q) = %q, want %q", ref, got, want)
		}
	}
}

func TestOnRemoteBranch(t *testing.T) {
	const key = testRepo + " merge-base --is-ancestor saved1 refs/remotes/origin/feature"
	tests := []struct {
		name         string
		resp         resp
		wantDiverged string
		wantErr      error
	}{
		{name: "origin has the commits", resp: resp{}},
		{name: "origin lacks commits", resp: resp{err: exitError(1)}, wantDiverged: "feature"},
		{name: "git fails", resp: resp{err: exitError(128)}, wantErr: exitError(128)},
		{name: "git does not run", resp: resp{err: errTest}, wantErr: errTest},
		{name: "git is stopped", resp: resp{err: errStopped}, wantErr: errStopped},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{key: tt.resp}))

			res, err := onRemoteBranch(t.Context(), testRepo, "feature", "saved1", &SyncResult{})

			if !errors.Is(err, tt.wantErr) || (res == nil) != (tt.wantErr != nil) {
				t.Fatalf("onRemoteBranch() = %+v, %v, want the error %v", res, err, tt.wantErr)
			}
			if res == nil {
				return
			}
			wantFrom := ""
			if tt.wantDiverged != "" {
				wantFrom = "origin/" + tt.wantDiverged
			}
			if res.DivergedBranch != tt.wantDiverged || res.DivergedFrom != wantFrom {
				t.Errorf("diverged %q from %q, want %q from %q", res.DivergedBranch, res.DivergedFrom, tt.wantDiverged, wantFrom)
			}
		})
	}
}
