package git

import (
	"os"
	"path/filepath"
	"testing"
)

// mergeMainWithExtra merges origin/main into the local branch and records a file
// that is only in the merge commit.
func (e *sharedBranchEnv) mergeMainWithExtra() {
	e.t.Helper()
	gitRun(e.t, e.mine, "fetch", "origin")
	gitRun(e.t, e.mine, "merge", "--no-ff", "--no-commit", "origin/main")
	const mergeOnly = "merge-only.txt"
	if err := os.WriteFile(filepath.Join(e.mine, mergeOnly), []byte("only in merge\n"), 0o644); err != nil {
		e.t.Fatalf("write: %v", err)
	}
	gitRun(e.t, e.mine, "add", mergeOnly)
	gitRun(e.t, e.mine, "commit", "-m", "merge main with extra file")
}

func TestSyncRepoNamesTheDivergedBranch(t *testing.T) {
	t.Parallel()
	localChange := func(e *sharedBranchEnv) {
		writeAndCommit(e.t, e.mine, fileMine, "mine\n", "local change")
	}
	localMerge := func(e *sharedBranchEnv) {
		localChange(e)
		e.advanceMain()
		e.mergeMainWithExtra()
	}
	tests := []struct {
		name       string
		setup      func(e *sharedBranchEnv)
		wantStatus string
		want       string
		// wantFrom is what want diverged from, "" for its upstream.
		wantFrom string
	}{
		{
			name: "both sides of the branch changed a file",
			setup: func(e *sharedBranchEnv) {
				localChange(e)
				e.collaboratorPushes(fileMine, "theirs\n")
			},
			wantStatus: SyncStatusSkipped,
			want:       sharedBranch,
			wantFrom:   "origin/" + sharedBranch,
		},
		{
			name: "only behind, with an untracked file where the remote adds one",
			setup: func(e *sharedBranchEnv) {
				e.collaboratorPushes(fileTheirs, "theirs\n")
				if err := os.WriteFile(filepath.Join(e.mine, fileTheirs), []byte("untracked\n"), 0o644); err != nil {
					e.t.Fatalf("write: %v", err)
				}
			},
			wantStatus: SyncStatusBlocked,
		},
		{
			name: "only behind, after pulled commits were reset away",
			setup: func(e *sharedBranchEnv) {
				e.collaboratorPushes(fileTheirs, "theirs\n")
				gitRun(e.t, e.mine, "pull", "--ff-only")
				gitRun(e.t, e.mine, "reset", "--hard", "HEAD~1")
			},
			wantStatus: SyncStatusSkipped,
		},
		{
			name: "local merge and commits on the remote branch",
			setup: func(e *sharedBranchEnv) {
				localMerge(e)
				e.collaboratorPushes(fileTheirs, "theirs\n")
			},
			wantStatus: SyncStatusSkipped,
			want:       sharedBranch,
			wantFrom:   "origin/" + sharedBranch,
		},
		{
			name: "local merge and a default branch that moved on",
			setup: func(e *sharedBranchEnv) {
				localMerge(e)
				e.advanceMain2()
			},
			wantStatus: SyncStatusSkipped,
			want:       sharedBranch,
			wantFrom:   "origin/main",
		},
		{
			name:       "local merge that has all of the default branch",
			setup:      localMerge,
			wantStatus: SyncStatusSkipped,
		},
		{
			name: "default branch with commits on both sides",
			setup: func(e *sharedBranchEnv) {
				gitRun(e.t, e.mine, "checkout", "main")
				localChange(e)
				e.advanceMain()
			},
			wantStatus: SyncStatusSkipped,
			want:       "main",
		},
		{
			name: "branch without an upstream",
			setup: func(e *sharedBranchEnv) {
				gitRun(e.t, e.mine, "checkout", "-b", "local-only")
			},
			wantStatus: SyncStatusSkipped,
		},
		{
			name: "merge in progress",
			setup: func(e *sharedBranchEnv) {
				localChange(e)
				e.advanceMain()
				gitRun(e.t, e.mine, "fetch", "origin")
				gitRun(e.t, e.mine, "merge", "--no-ff", "--no-commit", "origin/main")
			},
			wantStatus: SyncStatusSkipped,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)

			res, err := SyncRepo(t.Context(), e.mine)
			if err != nil {
				t.Fatalf("SyncRepo: %v", err)
			}
			if res.Status != tt.wantStatus || res.DivergedBranch != tt.want || res.DivergedFrom != tt.wantFrom {
				t.Errorf("got %q, diverged %q from %q (%s), want %q, %q, %q",
					res.Status, res.DivergedBranch, res.DivergedFrom, res.Detail, tt.wantStatus, tt.want, tt.wantFrom)
			}
		})
	}
}
