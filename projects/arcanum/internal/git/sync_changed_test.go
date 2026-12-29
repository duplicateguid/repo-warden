package git

// What a sync says it changed, with real git: it decides whether the repository
// is built and scanned again.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func (e *sharedBranchEnv) toMain() {
	e.t.Helper()
	gitRun(e.t, e.mine, "checkout", "main")
}

func (e *sharedBranchEnv) commitMine(content string) {
	e.t.Helper()
	writeAndCommit(e.t, e.mine, fileMine, content, "own change")
}

func TestSyncRepo_SaysWhetherItChangedAnything(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		setup       func(e *sharedBranchEnv)
		wantStatus  string
		wantChanged bool
	}{
		{name: "default branch, current", setup: (*sharedBranchEnv).toMain, wantStatus: SyncStatusUnchanged},
		{
			name:       "default branch, only ahead",
			setup:      func(e *sharedBranchEnv) { e.toMain(); e.commitMine("mine\n") },
			wantStatus: SyncStatusUnchanged,
		},
		{
			name:        "default branch, behind",
			setup:       func(e *sharedBranchEnv) { e.advanceMain(); e.toMain() },
			wantStatus:  SyncStatusSynced,
			wantChanged: true,
		},
		{
			name:       "default branch, diverged",
			setup:      func(e *sharedBranchEnv) { e.advanceMain(); e.toMain(); e.commitMine("mine\n") },
			wantStatus: SyncStatusSkipped,
		},
		{
			name: "default branch, only another branch has moved",
			setup: func(e *sharedBranchEnv) {
				e.collaboratorPushes(fileTheirs, "theirs\n")
				e.toMain()
			},
			wantStatus: SyncStatusUnchanged,
		},
		{name: "task branch, current", setup: func(*sharedBranchEnv) {}, wantStatus: SyncStatusUnchanged},
		{
			name:       "task branch, uncommitted changes",
			setup:      func(e *sharedBranchEnv) { e.write(fileShared, mineEdit); e.addWIP() },
			wantStatus: SyncStatusUnchanged,
		},
		{
			name:        "task branch, only to push",
			setup:       func(e *sharedBranchEnv) { e.commitMine("mine\n") },
			wantStatus:  SyncStatusSynced,
			wantChanged: true,
		},
		{name: "task branch, rebased", setup: (*sharedBranchEnv).advanceMain, wantStatus: SyncStatusSynced, wantChanged: true},
		{
			name:        "task branch, a collaborator pushed",
			setup:       func(e *sharedBranchEnv) { e.collaboratorPushes(fileTheirs, "theirs\n") },
			wantStatus:  SyncStatusSynced,
			wantChanged: true,
		},
		{
			name: "task branch, the rebase conflicts",
			setup: func(e *sharedBranchEnv) {
				e.pushToMain(fileMine, "theirs\n")
				e.commitMine("mine\n")
			},
			wantStatus: SyncStatusFailed,
		},
		{name: "never pushed", setup: func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "checkout", "-b", "local") }, wantStatus: SyncStatusSkipped},
		{
			// Main has the commit of the branch, so only the branch goes.
			name:        "merged branch, same commit",
			setup:       (*sharedBranchEnv).deleteSharedBranchOnRemote,
			wantStatus:  SyncStatusCleaned,
			wantChanged: true,
		},
		{
			name: "merged branch, another commit",
			setup: func(e *sharedBranchEnv) {
				e.advanceMain()
				e.deleteSharedBranchOnRemote()
			},
			wantStatus:  SyncStatusCleaned,
			wantChanged: true,
		},
		{
			name: "blocked",
			setup: func(e *sharedBranchEnv) {
				e.commitMine("mine\n")
				e.advanceMain()
				e.write(fileShared, mineEdit)
			},
			wantStatus: SyncStatusBlocked,
		},
		{
			name: "blocked after a fast-forward",
			setup: func(e *sharedBranchEnv) {
				e.collaboratorPushes(fileTheirs, "theirs\n")
				e.advanceMain()
				e.write(fileShared, mineEdit)
			},
			wantStatus:  SyncStatusBlocked,
			wantChanged: true,
		},
		{
			name:       "not synced, since an earlier sync left a stash",
			setup:      func(e *sharedBranchEnv) { e.leaveStash(e.mine) },
			wantStatus: SyncStatusFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			before := e.head()

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != tt.wantStatus || res.Changed != tt.wantChanged {
				t.Fatalf("SyncRepo() = %+v, %v, want %s, changed %v", res, err, tt.wantStatus, tt.wantChanged)
			}
			if !res.Changed && e.head() != before {
				t.Errorf("HEAD moved from %s to %s", before, e.head())
			}
			if tt.wantStatus != SyncStatusSynced && tt.wantStatus != SyncStatusCleaned {
				return
			}
			if next, err := SyncRepo(t.Context(), e.mine); err != nil || next.Status != SyncStatusUnchanged || next.Changed {
				t.Errorf("next SyncRepo() = %+v, %v, want nothing to do", next, err)
			}
		})
	}
}

// failingRunner fails the commands that start with one of prefixes.
type failingRunner struct {
	Runner
	prefixes []string
}

func (r *failingRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	command := strings.Join(args, " ")
	if slices.ContainsFunc(r.prefixes, func(prefix string) bool { return strings.HasPrefix(command, prefix) }) {
		return "refused", errors.New("exit status 1")
	}
	return r.Runner.Run(ctx, repoPath, args...)
}

// TestSyncRepo_FailedAfterTheBranchMoved covers syncs that fail with HEAD on
// another commit than before. This one has to say that the
// repository has changed, since the next one may not.
func TestSyncRepo_FailedAfterTheBranchMoved(t *testing.T) {
	t.Parallel()
	own := func(e *sharedBranchEnv) { e.commitMine("mine\n") }
	tests := []struct {
		name        string
		setup       func(e *sharedBranchEnv)
		refused     []string
		wantChanged bool
	}{
		{name: "push failed, reverted", setup: own, refused: []string{"push"}},
		{name: "push failed, could not revert", setup: own, refused: []string{"push", "reset"}, wantChanged: true},
		{name: "push failed, fast-forwarded", setup: func(*sharedBranchEnv) {}, refused: []string{"push"}, wantChanged: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			e.advanceMain()
			unroute := routeRunner(t, &failingRunner{Runner: execRunner{}, prefixes: tt.refused})

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusFailed || res.Changed != tt.wantChanged {
				t.Errorf("SyncRepo() = %+v, %v, want it failed, changed %v", res, err, tt.wantChanged)
			}
			unroute()
			if len(tt.refused) == 1 {
				e.assertSynced(SyncStatusSynced)
				if e.remoteSHA() != e.head() {
					t.Error("the next sync did not push")
				}
			}
		})
	}
}
