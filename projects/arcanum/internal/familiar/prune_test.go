package familiar

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/git"
)

const (
	pruneRepo = "/srv/demo/app"
	pruneTree = "/srv/demo/app-feature"
)

func TestPlanPrune(t *testing.T) {
	recent := testNow.Add(-1)
	inTree := []Session{{ID: "one", Cwd: filepath.Join(pruneTree, "pkg", "deep")}}
	elsewhere := []Session{{ID: "one", Cwd: pruneRepo}, {ID: "two", Cwd: pruneTree + "-other"}}

	tests := []struct {
		name     string
		wt       git.WorktreeInfo
		sessions []Session
		// wantSkip is the reason, "" when the worktree is to be removed, and
		// "-" when it is in neither result.
		wantSkip string
	}{
		{"landed", git.WorktreeInfo{Merged: true}, nil, ""},
		{"orphaned by a missing directory", git.WorktreeInfo{Prunable: true}, nil, ""},
		{"orphaned by a deleted remote branch", git.WorktreeInfo{RemoteGone: true}, nil, ""},
		{"landed with sessions elsewhere", git.WorktreeInfo{Merged: true}, elsewhere, ""},
		{"main", git.WorktreeInfo{IsMain: true, Merged: true}, nil, "-"},
		{"bare", git.WorktreeInfo{IsBare: true, Prunable: true}, nil, "-"},
		{"landed with a session below it", git.WorktreeInfo{Merged: true}, inTree, PruneSkipSession},
		{"orphaned with a session", git.WorktreeInfo{Prunable: true}, inTree, PruneSkipSession},
		{"session with no directory", git.WorktreeInfo{Merged: true}, []Session{{ID: "lost"}}, PruneSkipSession},
		{"session with a relative directory", git.WorktreeInfo{Merged: true}, []Session{{ID: "lost", Cwd: "app"}}, PruneSkipSession},
		{"landed and locked", git.WorktreeInfo{Merged: true, Locked: true}, nil, PruneSkipLocked},
		{"orphaned and locked", git.WorktreeInfo{Prunable: true, Locked: true}, nil, PruneSkipLocked},
		{"landed with uncommitted changes", git.WorktreeInfo{Merged: true, UncommittedChanges: 1}, nil, PruneSkipDirty},
		{"landed with a conflict", git.WorktreeInfo{Merged: true, Status: git.StatusConflict}, nil, PruneSkipDirty},
		{"remote gone with uncommitted changes", git.WorktreeInfo{RemoteGone: true, UncommittedChanges: 3}, nil, PruneSkipDirty},
		{"parked", git.WorktreeInfo{LastCommitAt: recent}, nil, "it is parked, not landed or orphaned"},
		{"at risk", git.WorktreeInfo{Ahead: 1, LastCommitAt: testNow.Add(-testStaleAfter)}, nil, "it is at-risk, not landed or orphaned"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.wt.Path = pruneTree
			remove, skipped := PlanPrune([]git.WorktreeInfo{tt.wt}, tt.sessions, testNow, testStaleAfter)
			if skipped == nil {
				t.Fatal("skipped is nil")
			}
			switch tt.wantSkip {
			case "":
				if len(remove) != 1 || remove[0].Path != pruneTree || len(skipped) != 0 {
					t.Errorf("remove %v, skipped %v, want it removed", remove, skipped)
				}
			case "-":
				if len(remove) != 0 || len(skipped) != 0 {
					t.Errorf("remove %v, skipped %v, want neither", remove, skipped)
				}
			default:
				want := []PruneSkip{{Path: pruneTree, Reason: tt.wantSkip}}
				if len(remove) != 0 || !slices.Equal(skipped, want) {
					t.Errorf("remove %v, skipped %v, want %v", remove, skipped, want)
				}
			}
		})
	}
}

func TestPlanPruneKeepsTheOrder(t *testing.T) {
	worktrees := []git.WorktreeInfo{
		{Path: pruneRepo, IsMain: true},
		{Path: "/srv/demo/a", Merged: true},
		{Path: "/srv/demo/b"},
		{Path: "/srv/demo/c", Prunable: true},
		{Path: "/srv/demo/d", Locked: true},
	}
	remove, skipped := PlanPrune(worktrees, nil, testNow, testStaleAfter)
	if len(remove) != 2 || remove[0].Path != "/srv/demo/a" || remove[1].Path != "/srv/demo/c" {
		t.Errorf("remove = %v", remove)
	}
	if len(skipped) != 2 || skipped[0].Path != "/srv/demo/b" || skipped[1].Path != "/srv/demo/d" {
		t.Errorf("skipped = %v", skipped)
	}
}

func TestPlanPruneKeepsAWorktreeHoldingAnother(t *testing.T) {
	inner := filepath.Join(pruneTree, ".claude", "worktrees", "inner")
	worktrees := []git.WorktreeInfo{
		{Path: pruneRepo, IsMain: true},
		{Path: pruneTree + "/", Merged: true},
		{Path: inner, UncommittedChanges: 1},
		{Path: pruneTree + "-two", Merged: true},
	}
	remove, skipped := PlanPrune(worktrees, nil, testNow, testStaleAfter)
	if len(remove) != 1 || remove[0].Path != pruneTree+"-two" {
		t.Errorf("remove = %v", remove)
	}
	want := []PruneSkip{{Path: pruneTree + "/", Reason: PruneSkipNested}, {Path: inner, Reason: PruneSkipDirty}}
	if !slices.Equal(skipped, want) {
		t.Errorf("skipped = %v, want %v", skipped, want)
	}
}

func TestHasSessionIn(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(root, "tree")
	sub := filepath.Join(tree, "pkg")
	sibling := filepath.Join(root, "tree-two")
	for _, dir := range []string{sub, sibling} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// link names the worktree, and inner names a directory outside it from
	// inside it.
	link := filepath.Join(root, "link")
	inner := filepath.Join(tree, "inner")
	symlink(t, tree, link)
	symlink(t, sibling, inner)

	tests := []struct {
		name string
		dir  string
		cwd  string
		want bool
	}{
		{"the directory itself", tree, tree, true},
		{"a subdirectory", tree, sub, true},
		{"a trailing slash and a dot", tree, tree + "/./pkg/", true},
		{"a sibling with the same prefix", tree, sibling, false},
		{"the parent", tree, root, false},
		{"dot dot out of the directory", tree, filepath.Join(tree, "..", "tree-two"), false},
		{"through a symlink to the directory", tree, link, true},
		{"below a symlink to the directory", tree, filepath.Join(link, "pkg"), true},
		{"a directory given by its symlink", link, sub, true},
		{"a deleted subdirectory below a symlink", tree, filepath.Join(link, "gone", "deeper"), true},
		{"a deleted directory elsewhere", tree, filepath.Join(root, "gone"), false},
		{"a missing directory holding the session", filepath.Join(root, "gone"), filepath.Join(root, "gone", "pkg"), true},
		// The session is named below the worktree, which a removal would take
		// the name of away, although the directory is elsewhere.
		{"a symlink out of the directory", tree, inner, true},
		{"the target of a symlink out of it", sibling, inner, true},
		{"no directory", tree, "", true},
		{"a relative directory", tree, "tree", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HasSessionIn(tt.dir, []Session{{ID: "one", Cwd: tt.cwd}}); got != tt.want {
				t.Errorf("HasSessionIn(%q, %q) = %v, want %v", tt.dir, tt.cwd, got, tt.want)
			}
		})
	}
	if HasSessionIn(tree, nil) {
		t.Error("no sessions, yet one was found")
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
}

func TestRegistryDir(t *testing.T) {
	dir := t.TempDir()
	if got := NewRegistry(dir, nil).Dir(); got != dir {
		t.Errorf("Dir() = %q, want %q", got, dir)
	}
}
