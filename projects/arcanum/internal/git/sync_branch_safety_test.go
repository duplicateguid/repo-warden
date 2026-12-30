package git

import (
	"errors"
	"strings"
	"testing"
)

const (
	localOnlyBranch = "local-only"
	fileUnpushed    = "unpushed.txt"
)

var errTest = errors.New("git failed")

// deleteSharedBranchOnRemote removes the shared branch from the remote, as a
// merged pull request does.
func (e *sharedBranchEnv) deleteSharedBranchOnRemote() {
	e.t.Helper()
	gitRun(e.t, e.theirs, "push", "origin", "--delete", sharedBranch)
}

func (e *sharedBranchEnv) mineBranches() string {
	e.t.Helper()
	return gitRun(e.t, e.mine, "branch", "--format=%(refname:short)")
}

func (e *sharedBranchEnv) mineCurrentBranch() string {
	e.t.Helper()
	return strings.TrimSpace(gitRun(e.t, e.mine, revParseVerb, "--abbrev-ref", "HEAD"))
}

func TestSyncRepo_NeverPushedBranchIsKept(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "checkout", "-b", localOnlyBranch)
	writeAndCommit(t, e.mine, fileUnpushed, "work\n", "unpushed work")
	want := e.head()

	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil {
		t.Fatalf("SyncRepo: %v", err)
	}
	if res.Status != SyncStatusSkipped || res.Detail != detailNoUpstream {
		t.Fatalf("result = %q (%s), want skipped (%s)", res.Status, res.Detail, detailNoUpstream)
	}
	if got := e.mineCurrentBranch(); got != localOnlyBranch {
		t.Errorf("current branch = %q, want %q", got, localOnlyBranch)
	}
	if got := e.head(); got != want {
		t.Errorf("HEAD = %s, want the unpushed commit %s", got, want)
	}
}

func TestSyncRepo_PushedBranchDeletedOnRemoteIsCleaned(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.deleteSharedBranchOnRemote()

	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil {
		t.Fatalf("SyncRepo: %v", err)
	}
	if res.Status != SyncStatusCleaned {
		t.Fatalf("Status = %q (%s), want %q", res.Status, res.Detail, SyncStatusCleaned)
	}
	if got := e.mineCurrentBranch(); got != "main" {
		t.Errorf("current branch = %q, want main", got)
	}
	if branches := e.mineBranches(); strings.Contains(branches, sharedBranch) {
		t.Errorf("merged branch still present: %q", branches)
	}
}

func TestSyncRepo_CleanupKeepsUnpushedDefaultBranchCommits(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "checkout", "main")
	writeAndCommit(t, e.mine, fileUnpushed, "work\n", "unpushed work on main")
	want := e.head()
	gitRun(t, e.mine, "checkout", sharedBranch)
	e.advanceMain()
	e.deleteSharedBranchOnRemote()

	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil {
		t.Fatalf("SyncRepo: %v", err)
	}
	if res.Status != SyncStatusCleaned || !strings.Contains(res.Detail, "not updated") {
		t.Fatalf("result = %q (%s), want cleaned with a not-updated detail", res.Status, res.Detail)
	}
	if got := e.head(); got != want {
		t.Errorf("main HEAD = %s, want the unpushed commit %s", got, want)
	}
}

func TestRealignDefaultBranch(t *testing.T) {
	const countCmd = testRepo + " rev-list --count refs/remotes/origin/main..refs/heads/main"
	const mergeCmd = testRepo + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore refs/remotes/origin/main"
	tests := []struct {
		name       string
		mock       map[string]resp
		wantDetail string
		wantErr    string
	}{
		{name: "nothing unpushed moves it", mock: map[string]resp{countCmd: {output: "0\n"}, mergeCmd: {output: ""}}},
		{name: "unpushed commits are kept", mock: map[string]resp{countCmd: {output: "2\n"}}, wantDetail: "not updated"},
		{name: "count failure keeps the branch", mock: map[string]resp{countCmd: {err: errTest}}, wantDetail: "not updated"},
		{name: "unreadable count keeps the branch", mock: map[string]resp{countCmd: {output: "x"}}, wantDetail: "not updated"},
		{name: "a refused update is reported", mock: map[string]resp{countCmd: {output: "0"}, mergeCmd: {err: errTest}}, wantErr: "fast-forward failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMock(tt.mock)
			useMock(t, m)
			got, err := realignDefaultBranch(t.Context(), testRepo, "main")
			if (err != nil) != (tt.wantErr != "") || (err != nil && !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
			if (got == "") != (tt.wantDetail == "") || !strings.Contains(got, tt.wantDetail) {
				t.Fatalf("detail = %q, want %q", got, tt.wantDetail)
			}
		})
	}
}
