package git

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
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

func TestListWorktreesError(t *testing.T) {
	m := newMock(map[string]resp{
		"repo worktree list --porcelain": {output: "fatal", err: errors.New("boom")},
	})
	useMock(t, m)

	if _, err := ListWorktrees(t.Context(), "repo"); err == nil {
		t.Fatal("expected error when git fails")
	}
}

func TestRemoveWorktree(t *testing.T) {
	tests := []struct {
		name  string
		force bool
		key   string
	}{
		{"no force", false, "repo -c status.showUntrackedFiles=normal worktree remove -- /wt"},
		{"force", true, "repo -c status.showUntrackedFiles=normal worktree remove --force --force -- /wt"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := newMock(map[string]resp{tc.key: {output: ""}})
			useMock(t, m)
			if err := RemoveWorktree(t.Context(), "repo", "/wt", tc.force); err != nil {
				t.Fatalf("RemoveWorktree: %v", err)
			}
		})
	}
}

func TestRemoveWorktreeError(t *testing.T) {
	m := newMock(map[string]resp{
		"repo -c status.showUntrackedFiles=normal worktree remove -- /wt": {output: "is dirty", err: errors.New("exit 128")},
	})
	useMock(t, m)
	if RemoveWorktree(t.Context(), "repo", "/wt", false) == nil {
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

func TestAttachWorktreeSummarySingle(t *testing.T) {
	out := "worktree /home/u/main\nHEAD aaaaaaa\nbranch refs/heads/main\n"
	m := newMock(map[string]resp{"repo worktree list --porcelain": {output: out}})
	useMock(t, m)

	info := &RepoInfo{}
	attachWorktreeSummary(t.Context(), info, "repo")
	if info.Worktrees != nil {
		t.Errorf("single worktree repo should not attach worktrees, got %+v", info.Worktrees)
	}
}

func TestWorktreePaths(t *testing.T) {
	const list = " worktree list --porcelain"
	repo, empty := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		dir     string
		answer  resp
		want    []string
		wantErr bool
	}{
		{name: "listed", dir: repo, answer: resp{output: "worktree /a\nHEAD 1\n\nworktree /b c\nHEAD 2\n"}, want: []string{"/a", "/b c"}},
		{name: "cannot be listed", dir: repo, answer: resp{err: errStopped}, wantErr: true},
		{name: "no repository there", dir: empty, answer: resp{err: errTest}},
		{name: "nothing there", dir: filepath.Join(empty, "gone"), answer: resp{err: errTest}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// No status of a worktree is asked for: the mock would refuse it.
			useMock(t, newMock(map[string]resp{tt.dir + list: tt.answer}))
			got, err := WorktreePaths(t.Context(), tt.dir)
			if (err != nil) != tt.wantErr || !slices.Equal(got, tt.want) {
				t.Errorf("WorktreePaths() = %v, %v, want %v, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
