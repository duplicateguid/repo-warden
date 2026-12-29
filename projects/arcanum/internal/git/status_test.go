package git

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// timeAgo
// ---------------------------------------------------------------------------

func TestTimeAgo(t *testing.T) {
	tests := []struct {
		name   string
		offset time.Duration
		want   string
	}{
		{"zero", 0, "just now"},
		{"30s", 30 * time.Second, "just now"},
		{"1m", 1 * time.Minute, "1m ago"},
		{"5m", 5 * time.Minute, "5m ago"},
		{"1h", 1 * time.Hour, "1h ago"},
		{"3h", 3 * time.Hour, "3h ago"},
		{"1d", 24 * time.Hour, "1d ago"},
		{"3d", 3 * 24 * time.Hour, "3d ago"},
		{"1w", 7 * 24 * time.Hour, "1w ago"},
		{"3w", 3 * 7 * 24 * time.Hour, "3w ago"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Add a small buffer so we don't land exactly on a boundary.
			got := timeAgo(time.Now().Add(-tt.offset - 500*time.Millisecond))
			if got != tt.want {
				t.Errorf("timeAgo(-%v) = %q, want %q", tt.offset, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// determineStatus
// ---------------------------------------------------------------------------

func TestDetermineStatus(t *testing.T) {
	tests := []struct {
		name        string
		uncommitted int
		ahead       int
		behind      int
		want        RepoStatus
	}{
		{"clean", 0, 0, 0, StatusClean},
		{"uncommitted", 1, 0, 0, StatusUncommitted},
		{"ahead", 0, 1, 0, StatusAhead},
		{"behind", 0, 0, 1, StatusBehind},
		{"diverged", 0, 1, 1, StatusDiverged},
		{"uncommitted takes priority", 5, 3, 2, StatusUncommitted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := determineStatus(tt.uncommitted, tt.ahead, tt.behind)
			if got != tt.want {
				t.Errorf("determineStatus(%d,%d,%d) = %q, want %q",
					tt.uncommitted, tt.ahead, tt.behind, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// GetRepoInfo (integration-level with mock runner)
// ---------------------------------------------------------------------------

const (
	testRepo      = "/repo"
	statusCommand = " status --porcelain=v2 --branch"
	statusKey     = testRepo + statusCommand
	headKey       = testRepo + " log -1 --format=%h%x00%cr"
	remoteKey     = testRepo + " remote get-url origin"
	treesKey      = testRepo + " worktree list --porcelain"
	testRemote    = "git@github.com:example-org/repo.git"
	testHead      = "a1b2c3d4e5f60718293a4b5c6d7e8f9001122334"
)

// onMain is the status of a branch with an upstream it is ahead and behind of,
// followed by the lines of the changed files.
func onMain(ahead, behind int, files ...string) string {
	return fmt.Sprintf("# branch.oid %s\n# branch.head main\n# branch.upstream origin/main\n# branch.ab +%d -%d\n%s",
		testHead, ahead, behind, strings.Join(files, "\n"))
}

func TestGetRepoInfo(t *testing.T) {
	const modified = "1 .M N... 100644 100644 100644 aaa aaa file.go"
	const unmerged = "u UU N... 100644 100644 100644 100644 aaa bbb ccc file.go"
	tests := []struct {
		name          string
		status        string
		wantBranch    string
		wantStatus    RepoStatus
		ahead, behind int
		changes       int
	}{
		{"clean", onMain(0, 0), "main", StatusClean, 0, 0, 0},
		{"uncommitted", onMain(1, 0, modified, "? new.go"), "main", StatusUncommitted, 1, 0, 2},
		{"conflict", onMain(2, 3, unmerged), "main", StatusConflict, 0, 0, 1},
		{"diverged", onMain(2, 3), "main", StatusDiverged, 2, 3, 0},
		{"ahead", onMain(5, 0), "main", StatusAhead, 5, 0, 0},
		{"behind", onMain(0, 4), "main", StatusBehind, 0, 4, 0},
		{"no upstream", "# branch.oid " + testHead + "\n# branch.head main\n", "main", StatusClean, 0, 0, 0},
		{"detached", "# branch.oid " + testHead + "\n# branch.head (detached)\n", "HEAD", StatusClean, 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Nothing else is asked for: the mock refuses it.
			useMock(t, newMock(map[string]resp{
				statusKey: {output: tt.status},
				headKey:   {output: "a1b2c3d\x002 hours ago\n"},
				remoteKey: {output: testRemote},
				treesKey:  {output: "worktree " + testRepo + "\nHEAD " + testHead + "\n"},
			}))
			info, err := GetRepoInfo(t.Context(), testRepo)
			if err != nil {
				t.Fatal(err)
			}
			if info.Branch != tt.wantBranch || info.Status != tt.wantStatus {
				t.Errorf("branch, status = %q, %q, want %q, %q", info.Branch, info.Status, tt.wantBranch, tt.wantStatus)
			}
			if info.Ahead != tt.ahead || info.Behind != tt.behind || info.UncommittedChanges != tt.changes {
				t.Errorf("ahead, behind, changes = %d, %d, %d, want %d, %d, %d",
					info.Ahead, info.Behind, info.UncommittedChanges, tt.ahead, tt.behind, tt.changes)
			}
			if info.HeadCommit != "a1b2c3d" || info.LastCommit != "2 hours ago" || !info.IsGitHub {
				t.Errorf("head %q, last commit %q, GitHub %v", info.HeadCommit, info.LastCommit, info.IsGitHub)
			}
		})
	}
}

func TestGetRepoInfoErrors(t *testing.T) {
	tests := []struct {
		name   string
		status resp
		want   error
	}{
		{"status fails", resp{err: errTest}, errTest},
		{"no commits yet", resp{output: "# branch.oid (initial)\n# branch.head main\n"}, errNoCommits},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{statusKey: tt.status}))
			if _, err := GetRepoInfo(t.Context(), testRepo); !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

// The rest of a repository is still shown when its last commit cannot be read.
func TestGetRepoInfoWithoutLastCommit(t *testing.T) {
	useMock(t, newMock(map[string]resp{statusKey: {output: onMain(0, 0)}, headKey: {err: errTest}}))
	info, err := GetRepoInfo(t.Context(), testRepo)
	if err != nil {
		t.Fatal(err)
	}
	if info.HeadCommit != "" || info.LastCommit != "" || info.Status != StatusClean {
		t.Errorf("info = %+v", info)
	}
}

// ---------------------------------------------------------------------------
// getLastPullTime
// ---------------------------------------------------------------------------

func TestGetLastPullTime(t *testing.T) {
	t.Run("file exists", func(t *testing.T) {
		dir := t.TempDir()
		gitDir := filepath.Join(dir, ".git")
		if err := os.MkdirAll(gitDir, 0o755); err != nil {
			t.Fatal(err)
		}
		fh := filepath.Join(gitDir, "FETCH_HEAD")
		if err := os.WriteFile(fh, []byte("dummy"), 0o644); err != nil {
			t.Fatal(err)
		}
		got := getLastPullTime(dir)
		if got != "just now" {
			t.Errorf("getLastPullTime() = %q, want %q", got, "just now")
		}
	})

	t.Run("file missing", func(t *testing.T) {
		dir := t.TempDir()
		got := getLastPullTime(dir)
		if got != "never" {
			t.Errorf("getLastPullTime() = %q, want %q", got, "never")
		}
	})
}
