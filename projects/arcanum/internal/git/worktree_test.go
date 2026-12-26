package git

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestParseWorktreeList(t *testing.T) {
	out := "worktree /home/u/main\n" +
		"HEAD a1b2c3d4e5f6\n" +
		"branch refs/heads/main\n" +
		"\n" +
		"worktree /home/u/wt-feature\n" +
		"HEAD 0123456789ab\n" +
		"branch refs/heads/feature/x\n" +
		"locked needs review\n" +
		"\n" +
		"worktree /home/u/wt-detached\n" +
		"HEAD deadbeefcafe\n" +
		"detached\n" +
		"\n" +
		"worktree /home/u/wt-gone\n" +
		"HEAD 99887766aabb\n" +
		"branch refs/heads/old\n" +
		"prunable gitdir file points to non-existent location\n"

	got := parseWorktreeList(out)
	if len(got) != 4 {
		t.Fatalf("expected 4 worktrees, got %d", len(got))
	}

	if got[0].Path != "/home/u/main" || got[0].Branch != "main" || got[0].Head != "a1b2c3d" {
		t.Errorf("main worktree parsed wrong: %+v", got[0])
	}
	if !got[1].Locked || got[1].LockReason != "needs review" || got[1].Branch != "feature/x" {
		t.Errorf("locked worktree parsed wrong: %+v", got[1])
	}
	if !got[2].Detached || got[2].Branch != "" {
		t.Errorf("detached worktree parsed wrong: %+v", got[2])
	}
	if !got[3].Prunable || got[3].PrunableReason == "" {
		t.Errorf("prunable worktree parsed wrong: %+v", got[3])
	}
}

func TestParseWorktreeListBare(t *testing.T) {
	out := "worktree /home/u/bare\nbare\n"
	got := parseWorktreeList(out)
	if len(got) != 1 || !got[0].IsBare {
		t.Fatalf("expected one bare worktree, got %+v", got)
	}
}

func TestListWorktrees(t *testing.T) {
	dir := t.TempDir()
	out := "worktree " + dir + "\n" +
		"HEAD a1b2c3d4e5f6\n" +
		"branch refs/heads/main\n" +
		"\n" +
		"worktree /does/not/exist\n" +
		"HEAD 0123456789ab\n" +
		"branch refs/heads/gone\n"

	m := newMock(map[string]resp{
		"repo worktree list --porcelain":            {output: out},
		dir + " status --porcelain":                 {output: " M file.go"},
		dir + " rev-parse --abbrev-ref @{upstream}": {output: "", err: errors.New("no upstream")},
	})
	useMock(t, m)

	got, err := ListWorktrees("repo")
	if err != nil {
		t.Fatalf("ListWorktrees: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 worktrees, got %d", len(got))
	}
	if !got[0].IsMain {
		t.Error("first worktree should be main")
	}
	if got[0].Status != StatusUncommitted || got[0].UncommittedChanges != 1 {
		t.Errorf("expected dirty main worktree, got %+v", got[0])
	}
	if !got[1].Prunable || got[1].PrunableReason != "working directory missing" {
		t.Errorf("missing worktree should be marked prunable, got %+v", got[1])
	}
}

func TestListWorktreesError(t *testing.T) {
	m := newMock(map[string]resp{
		"repo worktree list --porcelain": {output: "fatal", err: errors.New("boom")},
	})
	useMock(t, m)

	if _, err := ListWorktrees("repo"); err == nil {
		t.Fatal("expected error when git fails")
	}
}

func TestEnrichWorktreeStatusSkips(t *testing.T) {
	bare := &WorktreeInfo{Path: "/x", IsBare: true}
	enrichWorktreeStatus(bare, "main")
	if bare.Status != "" {
		t.Errorf("bare worktree should not get status, got %q", bare.Status)
	}

	prunable := &WorktreeInfo{Path: "/x", Prunable: true}
	enrichWorktreeStatus(prunable, "main")
	if prunable.Status != "" {
		t.Errorf("prunable worktree should not get status, got %q", prunable.Status)
	}
}

func TestEnrichWorktreeStatusConflict(t *testing.T) {
	dir := t.TempDir()
	m := newMock(map[string]resp{
		dir + " status --porcelain": {output: "UU conflicted.go"},
	})
	useMock(t, m)

	wt := &WorktreeInfo{Path: dir}
	enrichWorktreeStatus(wt, "main")
	if wt.Status != StatusConflict {
		t.Errorf("expected conflict status, got %q", wt.Status)
	}
}

func TestEnrichWorktreeStatusGitError(t *testing.T) {
	dir := t.TempDir()
	m := newMock(map[string]resp{
		dir + " status --porcelain": {output: "", err: errors.New("boom")},
	})
	useMock(t, m)

	wt := &WorktreeInfo{Path: dir}
	enrichWorktreeStatus(wt, "main")
	if wt.Status != StatusClean {
		t.Errorf("expected clean status on git error, got %q", wt.Status)
	}
}

func TestEnrichWorktreeStatusMerged(t *testing.T) {
	dir := t.TempDir()
	m := newMock(map[string]resp{
		dir + " status --porcelain":                 {output: ""},
		dir + " rev-parse --abbrev-ref @{upstream}": {output: "", err: errors.New("none")},
		dir + " rev-parse --verify --quiet main":    {output: "abc123"},
		dir + " merge-base --is-ancestor HEAD main": {output: ""},
	})
	useMock(t, m)

	wt := &WorktreeInfo{Path: dir, Branch: "feature"}
	enrichWorktreeStatus(wt, "main")
	if !wt.Merged {
		t.Errorf("expected merged worktree, got %+v", wt)
	}
}

func TestWorktreeMerged(t *testing.T) {
	const wt = "/wt"
	tests := []struct {
		name          string
		branch        string
		defaultBranch string
		resp          map[string]resp
		want          bool
	}{
		{"no default branch", "feat", "", nil, false},
		{"on default branch", "main", "main", nil, false},
		{"merged via local ref", "feat", "main", map[string]resp{
			wt + " rev-parse --verify --quiet main":    {output: "abc"},
			wt + " merge-base --is-ancestor HEAD main": {output: ""},
		}, true},
		{"not merged", "feat", "main", map[string]resp{
			wt + " rev-parse --verify --quiet main":    {output: "abc"},
			wt + " merge-base --is-ancestor HEAD main": {output: "", err: errors.New("exit 1")},
		}, false},
		{"falls back to origin ref", "feat", "main", map[string]resp{
			wt + " rev-parse --verify --quiet main":           {output: "", err: errors.New("no")},
			wt + " rev-parse --verify --quiet origin/main":    {output: "abc"},
			wt + " merge-base --is-ancestor HEAD origin/main": {output: ""},
		}, true},
		{"no ref resolves", "feat", "main", map[string]resp{
			wt + " rev-parse --verify --quiet main":        {output: "", err: errors.New("no")},
			wt + " rev-parse --verify --quiet origin/main": {output: "", err: errors.New("no")},
		}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			useMock(t, newMock(tc.resp))
			if got := worktreeMerged(wt, tc.branch, tc.defaultBranch); got != tc.want {
				t.Errorf("worktreeMerged = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsStaleWorktree(t *testing.T) {
	tests := []struct {
		name string
		wt   WorktreeInfo
		want bool
	}{
		{"main never stale", WorktreeInfo{IsMain: true, Merged: true}, false},
		{"prunable is stale", WorktreeInfo{Prunable: true}, true},
		{"merged clean is stale", WorktreeInfo{Merged: true}, true},
		{"merged dirty not stale", WorktreeInfo{Merged: true, UncommittedChanges: 2}, false},
		{"merged locked not stale", WorktreeInfo{Merged: true, Locked: true}, false},
		{"merged conflict not stale", WorktreeInfo{Merged: true, Status: StatusConflict}, false},
		{"unmerged not stale", WorktreeInfo{Status: StatusClean}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsStaleWorktree(&tc.wt); got != tc.want {
				t.Errorf("IsStaleWorktree = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPruneStaleWorktrees(t *testing.T) {
	root := t.TempDir()
	mainDir := filepath.Join(root, "main")
	mergedClean := filepath.Join(root, "merged-clean")
	dirtyMerged := filepath.Join(root, "dirty-merged")
	for _, d := range []string{mainDir, mergedClean, dirtyMerged} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	out := "worktree " + mainDir + "\nHEAD aaaaaaa\nbranch refs/heads/main\n\n" +
		"worktree " + mergedClean + "\nHEAD bbbbbbb\nbranch refs/heads/feat-a\n\n" +
		"worktree " + dirtyMerged + "\nHEAD ccccccc\nbranch refs/heads/feat-b\n\n" +
		"worktree /does/not/exist\nHEAD ddddddd\nbranch refs/heads/old\n"

	m := newMock(map[string]resp{
		"repo worktree list --porcelain":             {output: out},
		"repo symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main\n"},

		mainDir + " status --porcelain":                 {output: ""},
		mainDir + " rev-parse --abbrev-ref @{upstream}": {output: "", err: errors.New("none")},

		mergedClean + " status --porcelain":                 {output: ""},
		mergedClean + " rev-parse --abbrev-ref @{upstream}": {output: "", err: errors.New("none")},
		mergedClean + " rev-parse --verify --quiet main":    {output: "x"},
		mergedClean + " merge-base --is-ancestor HEAD main": {output: ""},

		dirtyMerged + " status --porcelain":                 {output: " M f.go"},
		dirtyMerged + " rev-parse --abbrev-ref @{upstream}": {output: "", err: errors.New("none")},
		dirtyMerged + " rev-parse --verify --quiet main":    {output: "x"},
		dirtyMerged + " merge-base --is-ancestor HEAD main": {output: ""},

		"repo worktree remove -- " + mergedClean: {output: ""},
		"repo worktree prune":                    {output: ""},
	})
	useMock(t, m)

	if err := PruneStaleWorktrees("repo"); err != nil {
		t.Fatalf("PruneStaleWorktrees: %v", err)
	}
}

func TestPruneStaleWorktreesListError(t *testing.T) {
	m := newMock(map[string]resp{
		"repo worktree list --porcelain": {output: "boom", err: errors.New("x")},
	})
	useMock(t, m)
	if PruneStaleWorktrees("repo") == nil {
		t.Fatal("expected error when listing fails")
	}
}

func TestPruneStaleWorktreesRemoveError(t *testing.T) {
	root := t.TempDir()
	mergedClean := filepath.Join(root, "merged-clean")
	if err := os.MkdirAll(mergedClean, 0o755); err != nil {
		t.Fatal(err)
	}
	out := "worktree " + root + "\nHEAD aaaaaaa\nbranch refs/heads/main\n\n" +
		"worktree " + mergedClean + "\nHEAD bbbbbbb\nbranch refs/heads/feat-a\n"

	m := newMock(map[string]resp{
		"repo worktree list --porcelain":                    {output: out},
		"repo symbolic-ref refs/remotes/origin/HEAD":        {output: "refs/remotes/origin/main\n"},
		root + " status --porcelain":                        {output: ""},
		root + " rev-parse --abbrev-ref @{upstream}":        {output: "", err: errors.New("none")},
		mergedClean + " status --porcelain":                 {output: ""},
		mergedClean + " rev-parse --abbrev-ref @{upstream}": {output: "", err: errors.New("none")},
		mergedClean + " rev-parse --verify --quiet main":    {output: "x"},
		mergedClean + " merge-base --is-ancestor HEAD main": {output: ""},
		"repo worktree remove -- " + mergedClean:            {output: "busy", err: errors.New("exit 128")},
	})
	useMock(t, m)

	if PruneStaleWorktrees("repo") == nil {
		t.Fatal("expected error when removing a stale worktree fails")
	}
}

func TestRemoveWorktree(t *testing.T) {
	tests := []struct {
		name  string
		force bool
		key   string
	}{
		{"no force", false, "repo worktree remove -- /wt"},
		{"force", true, "repo worktree remove --force -- /wt"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := newMock(map[string]resp{tc.key: {output: ""}})
			useMock(t, m)
			if err := RemoveWorktree("repo", "/wt", tc.force); err != nil {
				t.Fatalf("RemoveWorktree: %v", err)
			}
		})
	}
}

func TestRemoveWorktreeError(t *testing.T) {
	m := newMock(map[string]resp{
		"repo worktree remove -- /wt": {output: "is dirty", err: errors.New("exit 128")},
	})
	useMock(t, m)
	if RemoveWorktree("repo", "/wt", false) == nil {
		t.Fatal("expected error")
	}
}

func TestPruneWorktrees(t *testing.T) {
	m := newMock(map[string]resp{"repo worktree prune": {output: ""}})
	useMock(t, m)
	if err := PruneWorktrees("repo"); err != nil {
		t.Fatalf("PruneWorktrees: %v", err)
	}

	m = newMock(map[string]resp{"repo worktree prune": {output: "x", err: errors.New("boom")}})
	useMock(t, m)
	if PruneWorktrees("repo") == nil {
		t.Fatal("expected error")
	}
}

func TestShortSHA(t *testing.T) {
	tests := map[string]string{
		"a1b2c3d4e5f6": "a1b2c3d",
		"abc":          "abc",
		"":             "",
		"  a1b2c3d4  ": "a1b2c3d",
	}
	for in, want := range tests {
		if got := shortSHA(in); got != want {
			t.Errorf("shortSHA(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAttachWorktreeSummary(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "wt2")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	out := "worktree " + dir + "\nHEAD aaaaaaa\nbranch refs/heads/main\n\n" +
		"worktree " + other + "\nHEAD bbbbbbb\nbranch refs/heads/feat\n"

	m := newMock(map[string]resp{
		"repo worktree list --porcelain":              {output: out},
		dir + " status --porcelain":                   {output: ""},
		dir + " rev-parse --abbrev-ref @{upstream}":   {output: "", err: errors.New("none")},
		other + " status --porcelain":                 {output: ""},
		other + " rev-parse --abbrev-ref @{upstream}": {output: "", err: errors.New("none")},
	})
	useMock(t, m)

	info := &RepoInfo{}
	attachWorktreeSummary(info, "repo")
	if len(info.Worktrees) != 2 {
		t.Fatalf("expected 2 worktrees attached, got %d", len(info.Worktrees))
	}
}

func TestAttachWorktreeSummarySingle(t *testing.T) {
	out := "worktree /home/u/main\nHEAD aaaaaaa\nbranch refs/heads/main\n"
	m := newMock(map[string]resp{"repo worktree list --porcelain": {output: out}})
	useMock(t, m)

	info := &RepoInfo{}
	attachWorktreeSummary(info, "repo")
	if info.Worktrees != nil {
		t.Errorf("single worktree repo should not attach worktrees, got %+v", info.Worktrees)
	}
}
