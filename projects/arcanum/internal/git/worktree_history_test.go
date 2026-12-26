package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestWorktreeHistoryHelpers(t *testing.T) {
	const (
		wt       = "/wt"
		logKey   = wt + " log -1 --format=%ct HEAD"
		trackKey = wt + " for-each-ref --format=%(upstream:track) refs/heads/feat"
		countKey = wt + " rev-list --count HEAD --not --remotes"
	)
	failed := errors.New("boom")
	stamp := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		responses    map[string]resp
		wantTime     time.Time
		wantGone     bool
		wantUnpushed bool
	}{
		{"all present", map[string]resp{
			logKey:   {output: "1767261600"},
			trackKey: {output: "[gone]"},
			countKey: {output: "2"},
		}, stamp, true, true},
		{"nothing to report", map[string]resp{
			logKey:   {output: ""},
			trackKey: {output: "[ahead 1]"},
			countKey: {output: "0"},
		}, time.Time{}, false, false},
		{"git fails", map[string]resp{
			logKey:   {err: failed},
			trackKey: {output: "[gone]", err: failed},
			countKey: {output: "3", err: failed},
		}, time.Time{}, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.responses))
			if got := lastCommitTime(wt); !got.Equal(tt.wantTime) {
				t.Errorf("lastCommitTime = %v, want %v", got, tt.wantTime)
			}
			if got := upstreamGone(wt, "feat"); got != tt.wantGone {
				t.Errorf("upstreamGone = %v, want %v", got, tt.wantGone)
			}
			if got := hasUnpushedCommits(wt); got != tt.wantUnpushed {
				t.Errorf("hasUnpushedCommits = %v, want %v", got, tt.wantUnpushed)
			}
		})
	}
}

func TestUpstreamGoneDetached(t *testing.T) {
	useMock(t, newMock(nil))
	if upstreamGone("/wt", "") {
		t.Error("a detached worktree has no upstream to lose")
	}
}

// The git commands behave as assumed against a real repository.
func TestListWorktreesHistory(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	remote := filepath.Join(root, "remote.git")
	repo := filepath.Join(root, "repo")
	linked := filepath.Join(root, "linked")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) {
		t.Helper()
		full := append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	commit := func(dir string) { git(dir, "commit", "--allow-empty", "-m", "change") }

	git(root, "init", "--bare", remote)
	git(repo, "init", "-b", "main")
	commit(repo)
	git(repo, "remote", "add", "origin", remote)
	git(repo, "push", "-u", "origin", "main")
	git(repo, "worktree", "add", "-b", "feat", linked)

	listLinked := func() WorktreeInfo {
		t.Helper()
		got, err := ListWorktrees(repo)
		if err != nil || len(got) != 2 {
			t.Fatalf("ListWorktrees = %+v, %v", got, err)
		}
		return got[1]
	}

	commit(linked)
	if wt := listLinked(); !wt.Unpushed || wt.Ahead != 0 || wt.RemoteGone || wt.LastCommitAt.IsZero() {
		t.Errorf("without upstream: %+v", wt)
	}

	git(linked, "push", "-u", "origin", "feat")
	commit(linked)
	if wt := listLinked(); !wt.Unpushed || wt.Ahead != 1 || wt.Behind != 0 || wt.Status != StatusAhead {
		t.Errorf("ahead of upstream: %+v", wt)
	}

	git(linked, "push")
	git(repo, "push", "origin", "--delete", "feat")
	if wt := listLinked(); !wt.RemoteGone || wt.Ahead != 0 {
		t.Errorf("remote branch deleted: %+v", wt)
	}
}
