package git

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	readRepo       = "repo"
	headA          = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	headB          = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	treeStatusKey  = statusCommand + " --untracked-files=normal"
	readListKey    = readRepo + " worktree list --porcelain"
	readDefaultKey = readRepo + " symbolic-ref refs/remotes/origin/HEAD"
	readMainKey    = readRepo + " rev-parse --verify --quiet refs/heads/main"
	readOriginKey  = readRepo + " rev-parse --verify --quiet refs/remotes/origin/main"
	logArgs        = readRepo + " log --no-walk=unsorted --format=%H%x00%ct%x00%s "
	originHead     = "refs/remotes/origin/main"
)

// statusAt is the status of a branch without an upstream.
func statusAt(head, branch, files string) resp {
	return resp{output: "# branch.oid " + head + "\n# branch.head " + branch + "\n" + files}
}

func unreachableKey(revision string, heads string) string {
	return readRepo + " rev-list " + heads + " --not " + revision + " --"
}

func TestListWorktrees(t *testing.T) {
	dir := t.TempDir()
	useMock(t, newMock(map[string]resp{
		readListKey: {output: "worktree " + dir + "\nHEAD " + headA + "\nbranch refs/heads/main\n\n" +
			"worktree /does/not/exist\nHEAD " + headB + "\nbranch refs/heads/gone\n"},
		dir + treeStatusKey: statusAt(headA, "main", "? file.go\n"),
	}))

	got, err := ListWorktrees(t.Context(), readRepo)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 worktrees, got %d", len(got))
	}
	if !got[0].IsMain || got[0].Status != StatusUncommitted || got[0].UncommittedChanges != 1 {
		t.Errorf("main worktree = %+v", got[0])
	}
	if !got[1].Prunable || got[1].PrunableReason != "working directory missing" {
		t.Errorf("missing worktree should be marked prunable, got %+v", got[1])
	}
}

// A worktree whose status is not known gets none of the rest, and the
// repository is not asked about it: the mock would refuse that.
func TestReadWorktreeWithoutStatus(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name string
		wt   WorktreeInfo
		want RepoStatus
	}{
		{"bare", WorktreeInfo{Path: dir, IsBare: true}, ""},
		{"prunable", WorktreeInfo{Path: dir, Prunable: true}, ""},
		{"git fails", WorktreeInfo{Path: dir}, StatusClean},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{dir + treeStatusKey: {err: errTest}}))
			wt := tt.wt
			if _, ok := readWorktree(t.Context(), &wt); ok || wt.Status != tt.want {
				t.Errorf("ok = %v, status = %q, want %q", ok, wt.Status, tt.want)
			}
		})
	}
}

func TestEnrichWorktreesMerged(t *testing.T) {
	merged := resp{output: ""}
	unmerged := resp{output: headB + "\n" + headA + "\n"}
	tests := []struct {
		name   string
		branch string
		status resp
		git    map[string]resp
		want   bool
	}{
		{"into the local branch", "feat", statusAt(headA, "feat", ""), map[string]resp{
			readDefaultKey: {output: originHead}, readMainKey: {}, unreachableKey("refs/heads/main", headA): merged,
		}, true},
		{"not merged", "feat", statusAt(headA, "feat", ""), map[string]resp{
			readDefaultKey: {output: originHead}, readMainKey: {}, unreachableKey("refs/heads/main", headA): unmerged,
		}, false},
		{"into the branch on origin, without a local one", "feat", statusAt(headA, "feat", ""), map[string]resp{
			readDefaultKey: {output: originHead}, readMainKey: {err: errTest}, readOriginKey: {},
			unreachableKey("refs/remotes/origin/main", headA): merged,
		}, true},
		{"on the default branch", "main", statusAt(headA, "main", ""), map[string]resp{
			readDefaultKey: {output: originHead}, readMainKey: {}, unreachableKey("refs/heads/main", headA): merged,
		}, false},
		{"git cannot tell", "feat", statusAt(headA, "feat", ""), map[string]resp{
			readDefaultKey: {output: originHead}, readMainKey: {}, unreachableKey("refs/heads/main", headA): {err: errTest},
		}, false},
		{"the default branch has no ref", "feat", statusAt(headA, "feat", ""), map[string]resp{
			readDefaultKey: {output: originHead}, readMainKey: {err: errTest}, readOriginKey: {err: errTest},
		}, false},
		{"no default branch", "feat", statusAt(headA, "feat", ""), nil, false},
		{"conflict", "feat", statusAt(headA, "feat", "u UU N... a\n"), map[string]resp{
			readDefaultKey: {output: originHead}, readMainKey: {}, unreachableKey("refs/heads/main", headA): merged,
		}, false},
		{"no commits", "feat", statusAt("(initial)", "feat", ""), map[string]resp{
			readDefaultKey: {output: originHead}, readMainKey: {},
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			answers := map[string]resp{dir + treeStatusKey: tt.status}
			maps.Copy(answers, tt.git)
			useMock(t, newMock(answers))
			worktrees := []WorktreeInfo{{Path: dir, Branch: tt.branch}}
			enrichWorktrees(t.Context(), readRepo, worktrees)
			if worktrees[0].Merged != tt.want {
				t.Errorf("merged = %v, want %v: %+v", worktrees[0].Merged, tt.want, worktrees[0])
			}
		})
	}
}

func TestCommitsAt(t *testing.T) {
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	ids := []string{headA, headB}
	tests := []struct {
		name string
		git  resp
		want map[string]Commit
	}{
		{"both", resp{output: headA + "\x001767261600\x00feat: add a thing\n" + headB + "\x001767261600\x00\n"},
			map[string]Commit{headA: {Subject: "feat: add a thing", At: at}, headB: {At: at}}},
		{"a line that is no commit", resp{output: "gpg: Good signature\n" + headA + "\x00soon\x00x\n" + headB + "\x001767261600\x00fix\n"},
			map[string]Commit{headB: {Subject: "fix", At: at}}},
		{"git fails", resp{output: headA + "\x001767261600\x00x\n", err: errTest}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{logArgs + headA + " " + headB + " --": tt.git}))
			if got := commitsAt(t.Context(), readRepo, ids); !maps.Equal(got, tt.want) {
				t.Errorf("commitsAt = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNotReachableFrom(t *testing.T) {
	const other = "cccccccccccccccccccccccccccccccccccccccc"
	tests := []struct {
		name   string
		git    resp
		want   map[string]bool
		wantOK bool
	}{
		{"one of two", resp{output: headB + "\n" + other + "\n"}, map[string]bool{headB: true}, true},
		{"none", resp{}, nil, true},
		{"git fails", resp{output: headA + "\n", err: errTest}, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{unreachableKey("--remotes", headA+" "+headB): tt.git}))
			got, ok := notReachableFrom(t.Context(), readRepo, []string{headA, headB}, "--remotes")
			if ok != tt.wantOK || !maps.Equal(got, tt.want) {
				t.Errorf("notReachableFrom = %v, %v, want %v, %v", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

// Worktrees that are read together keep their own answers, whatever the others
// are like, and a file named like the default branch confuses nothing.
func TestListWorktreesTellsThemApart(t *testing.T) {
	repo, ahead := freshRepo(t)
	addBranch(t, repo, ahead)
	commitIn(t, ahead)
	detached, unborn, same := ahead+"-detached", ahead+"-unborn", ahead+"-same"
	realGit(t, repo, "worktree", "add", "-q", "--detach", detached)
	realGit(t, repo, "worktree", "add", "-q", "-b", "same", same, "new")
	realGit(t, repo, "worktree", "add", "-q", "--detach", unborn)
	realGit(t, unborn, "checkout", "-q", "--orphan", "empty")
	if err := os.WriteFile(filepath.Join(repo, "main"), []byte("named like the branch"), 0o600); err != nil {
		t.Fatal(err)
	}

	want := map[string]WorktreeInfo{
		ahead:    {Unpushed: true},
		same:     {Unpushed: true},
		detached: {Merged: true},
		unborn:   {},
	}
	for path, wt := range want {
		got := linkedWorktree(t, repo, path)
		if got.Unpushed != wt.Unpushed || got.Merged != wt.Merged {
			t.Errorf("%s: unpushed, merged = %v, %v, want %v, %v", path, got.Unpushed, got.Merged, wt.Unpushed, wt.Merged)
		}
		if hasCommit := path != unborn; got.LastCommitAt.IsZero() == hasCommit {
			t.Errorf("%s: last commit = %+v", path, got.LastCommit)
		}
	}
}

func TestAttachWorktreeSummary(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	useMock(t, newMock(map[string]resp{
		readListKey: {output: "worktree " + dir + "\nHEAD " + headA + "\nbranch refs/heads/main\n\n" +
			"worktree " + other + "\nHEAD " + headB + "\nbranch refs/heads/feat\n"},
		dir + treeStatusKey:   statusAt(headA, "main", ""),
		other + treeStatusKey: statusAt(headB, "feat", "? a\n"),
	}))

	info := &RepoInfo{}
	attachWorktreeSummary(t.Context(), info, readRepo)
	if len(info.Worktrees) != 2 {
		t.Fatalf("expected 2 worktrees attached, got %d", len(info.Worktrees))
	}
	if info.Worktrees[0].Status != StatusClean || info.Worktrees[1].Status != StatusUncommitted {
		t.Errorf("worktrees = %+v", info.Worktrees)
	}
}
