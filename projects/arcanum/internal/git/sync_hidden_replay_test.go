package git

// An edited assume-unchanged file stops a rebase of a sync only when there are
// commits of the branch to replay.

import (
	"testing"
)

// hideEdit edits the file and has git take it as unchanged.
func (e *sharedBranchEnv) hideEdit() {
	e.t.Helper()
	gitRun(e.t, e.mine, "update-index", "--assume-unchanged", fileShared)
	e.write(fileShared, mineEdit)
}

// pushToBoth has the branch on the remote and the default branch get the same
// commit.
func (e *sharedBranchEnv) pushToBoth() {
	e.t.Helper()
	e.collaboratorPushes(fileTheirs, upstreamEdit)
	gitRun(e.t, e.theirs, "push", "origin", "HEAD:main")
}

// TestSyncRepo_HiddenEditAndNothingToReplay has a branch with no commits of its
// own, so that nothing can conflict and be reset.
func TestSyncRepo_HiddenEditAndNothingToReplay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		upstream func(e *sharedBranchEnv)
		brought  string
	}{
		{
			name:     "behind the branch on the remote",
			upstream: func(e *sharedBranchEnv) { e.collaboratorPushes(fileTheirs, upstreamEdit) },
			brought:  fileTheirs,
		},
		{name: "behind the default branch", upstream: (*sharedBranchEnv).advanceMain, brought: fileMain},
		{
			name: "behind both",
			upstream: func(e *sharedBranchEnv) {
				e.pushToBoth()
				e.pushFromMain(func() { writeAndCommit(e.t, e.theirs, fileMain, "main\n", "advance main") })
			},
			brought: fileMain,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.upstream(e)
			e.hideEdit()
			head := e.head()

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusSynced {
				t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
			}
			if e.head() == head {
				t.Errorf("HEAD stayed at %s", head)
			}
			assertFile(t, e.mine, fileShared, mineEdit)
			if gitRun(t, e.mine, "ls-files", tt.brought) == "" {
				t.Errorf("%s was not brought in", tt.brought)
			}
			e.assertNoStash()
		})
	}
}

// TestSyncRepo_HiddenEditThatAFastForwardChanges has the update change the edited
// file. Git refuses the fast-forward by itself.
func TestSyncRepo_HiddenEditThatAFastForwardChanges(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		upstream func(e *sharedBranchEnv)
		// wantMoved is for a first fast-forward that git did.
		wantMoved bool
	}{
		{
			name:     "onto the branch on the remote",
			upstream: func(e *sharedBranchEnv) { e.collaboratorPushes(fileShared, upstreamEdit) },
		},
		{
			name:     "onto the default branch",
			upstream: func(e *sharedBranchEnv) { e.pushToMain(fileShared, upstreamEdit) },
		},
		{
			// The first fast-forward moves the branch before git refuses the second.
			name: "onto the default branch after the remote one",
			upstream: func(e *sharedBranchEnv) {
				e.pushToBoth()
				e.pushFromMain(func() { writeAndCommit(e.t, e.theirs, fileShared, upstreamEdit, "upstream change") })
			},
			wantMoved: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.upstream(e)
			e.hideEdit()
			head := e.head()

			e.assertBlockedSomewhere(SyncBlockHidden, fileShared)

			if moved := e.head() != head; moved != tt.wantMoved {
				t.Errorf("moved = %v, want %v", moved, tt.wantMoved)
			}
			assertFile(t, e.mine, fileShared, mineEdit)
			e.assertNoStash()
		})
	}
}

// TestSyncRepo_HiddenEditStillStopsASync has commits to replay in one of the two
// rebases.
func TestSyncRepo_HiddenEditStillStopsASync(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
		// movesFirst is for a fast-forward that goes ahead of the block.
		movesFirst bool
	}{
		{
			name: "nothing to replay onto the remote branch, commits onto the default one",
			setup: func(e *sharedBranchEnv) {
				e.collaboratorPushes(fileTheirs, upstreamEdit)
				e.advanceMain()
			},
			movesFirst: true,
		},
		{
			name: "commits to replay onto the remote branch",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
				e.collaboratorPushes(fileTheirs, upstreamEdit)
			},
		},
		{
			name: "commits to replay onto the default branch",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
				e.advanceMain()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			e.hideEdit()

			if tt.movesFirst {
				e.assertBlockedSomewhere(SyncBlockHidden, fileShared)
				return
			}
			e.assertBlocked(SyncBlockHidden, fileShared)
		})
	}
}
