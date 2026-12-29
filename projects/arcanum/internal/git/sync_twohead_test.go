package git

import "testing"

// With pull.twohead=ours a rebase that names no strategy drops each commit of the
// branch as "already upstream", and the sync would push the branch without them.
func TestSyncKeepsCommitsWithAStrategyOfOurs(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "config", "pull.twohead", "ours")
	writeAndCommit(t, e.mine, fileMine, "mine\n", "own change")
	gitRun(t, e.mine, "push", "-q", "origin", sharedBranch)
	e.advanceMain()

	e.assertSynced(SyncStatusSynced)

	for _, file := range []string{fileMine, fileMain} {
		if !e.mineHas(file) || !e.remoteHas(file) {
			t.Errorf("%s: in the clone %v, on origin %v, want both", file, e.mineHas(file), e.remoteHas(file))
		}
	}
}
