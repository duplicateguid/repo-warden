package familiar

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/git"
)

const (
	parkedRepo  = "/srv/demo/app"
	parkedTree  = "/srv/demo/app-pushed"
	parkedAgent = "/srv/demo/app/.claude/worktrees/agent-a1b2"
)

// pushedTree is a parked worktree with nothing to lose.
func pushedTree() git.WorktreeInfo {
	return git.WorktreeInfo{Path: parkedTree, Branch: "feature", HasUpstream: true, LastCommitAt: testNow.Add(-testStaleAfter)}
}

func TestParkedWithNothingToLose(t *testing.T) {
	inTree := []Session{{ID: "one", Cwd: filepath.Join(parkedTree, "pkg")}}
	inRepo := []Session{{ID: "one", Cwd: parkedRepo}}

	tests := []struct {
		name     string
		change   func(*git.WorktreeInfo)
		sessions []Session
		others   []git.WorktreeInfo
		// flag is Familiar.NothingToLose of the worktree's row.
		flag bool
		// removed is whether a prune with IncludeParked takes it.
		removed bool
	}{
		{name: "clean and pushed", flag: true, removed: true},
		{name: "a session elsewhere", sessions: inRepo, flag: true, removed: true},
		{name: "behind its upstream", change: func(wt *git.WorktreeInfo) { wt.Behind = 3 }, flag: true, removed: true},
		{name: "uncommitted or untracked files", change: func(wt *git.WorktreeInfo) { wt.UncommittedChanges = 1 }},
		{name: "a conflict", change: func(wt *git.WorktreeInfo) { wt.Status = git.StatusConflict }},
		{name: "ahead of its upstream", change: func(wt *git.WorktreeInfo) { wt.Ahead = 1; wt.LastCommitAt = testNow }},
		{name: "commits on no remote", change: func(wt *git.WorktreeInfo) { wt.Unpushed = true; wt.LastCommitAt = testNow }},
		{name: "no upstream", change: func(wt *git.WorktreeInfo) { wt.HasUpstream = false }},
		{name: "locked", change: func(wt *git.WorktreeInfo) { wt.Locked = true }},
		{name: "a session in it", sessions: inTree},
		{name: "a session with an unknown directory", sessions: []Session{{ID: "lost"}}},
		{name: "another repository inside", others: []git.WorktreeInfo{{Path: filepath.Join(parkedTree, "vendor", "clone"), IsMain: true}}},
		{name: "a subagent's, with a session in the repository", change: func(wt *git.WorktreeInfo) { wt.Path = parkedAgent }, sessions: inRepo},
		{name: "landed is taken anyway", change: func(wt *git.WorktreeInfo) { wt.Merged = true }, removed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wt := pushedTree()
			if tt.change != nil {
				tt.change(&wt)
			}
			worktrees := []git.WorktreeInfo{{Path: parkedRepo, IsMain: true}, wt}
			repos := []Repo{{ID: "app", Worktrees: worktrees}}
			var protected []string
			if len(tt.others) > 0 {
				repos = append(repos, Repo{ID: "clone", Worktrees: tt.others})
				protected = []string{tt.others[0].Path}
			}

			flagged := false
			for _, row := range Join(repos, tt.sessions, testNow, testStaleAfter).Rows {
				flagged = flagged || row.NothingToLose
				if row.NothingToLose && (row.State != StateParked || row.Worktree.Path != wt.Path) {
					t.Errorf("flagged row %+v", row)
				}
			}
			if flagged != tt.flag {
				t.Errorf("nothingToLose = %t, want %t", flagged, tt.flag)
			}

			req := pruneRequest(worktrees, tt.sessions)
			req.Protected, req.IncludeParked = protected, true
			remove, _ := PlanPrune(req)
			if got := len(remove) == 1; got != tt.removed {
				t.Errorf("removed with parked = %t, want %t", got, tt.removed)
			}
		})
	}
}

func TestPlanPruneLeavesParkedAloneUnlessAsked(t *testing.T) {
	unpushed := pushedTree()
	unpushed.Path, unpushed.HasUpstream, unpushed.LastCommitAt = parkedTree+"-local", false, testNow
	worktrees := []git.WorktreeInfo{{Path: parkedRepo, IsMain: true}, pushedTree(), unpushed}

	remove, skipped := PlanPrune(pruneRequest(worktrees, nil))
	if len(remove) != 0 || len(skipped) != 2 {
		t.Errorf("default: remove %v, skipped %v", remove, skipped)
	}

	req := pruneRequest(worktrees, nil)
	req.IncludeParked = true
	remove, skipped = PlanPrune(req)
	if len(remove) != 1 || remove[0].Path != parkedTree {
		t.Errorf("remove = %v", remove)
	}
	if want := []PruneSkip{{Path: unpushed.Path, Reason: PruneSkipUnpushed}}; !slices.Equal(skipped, want) {
		t.Errorf("skipped = %v, want %v", skipped, want)
	}
}

func TestPrunerKeepsAParkedWorktreeASessionMovedInto(t *testing.T) {
	second := pushedTree()
	second.Path = parkedTree + "-two"
	first := []Session{{ID: "late", Cwd: second.Path}}
	reads := 0
	var removals []string
	pruner := Pruner{
		ListWorktrees: func(context.Context, string) ([]git.WorktreeInfo, error) {
			return []git.WorktreeInfo{{Path: parkedRepo, IsMain: true}, pushedTree(), second}, nil
		},
		RemoveWorktree: func(_ context.Context, _, path string) error { removals = append(removals, path); return nil },
		Sessions: func() (Snapshot, error) {
			reads++
			// The first read plans, the second precedes the first removal.
			if reads > 2 {
				return Snapshot{Sessions: first}, nil
			}
			return Snapshot{}, nil
		},
		Protected:     func(string) ([]string, error) { return nil, nil },
		StaleAfter:    testStaleAfter,
		IncludeParked: true,
	}

	removed, skipped, err := pruner.Prune(t.Context(), parkedRepo)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{parkedTree}; !slices.Equal(removed, want) || !slices.Equal(removals, want) {
		t.Errorf("removed %v, asked %v, want %v", removed, removals, want)
	}
	if want := []PruneSkip{{Path: second.Path, Reason: PruneSkipSession}}; !slices.Equal(skipped, want) {
		t.Errorf("skipped = %v, want %v", skipped, want)
	}
}
