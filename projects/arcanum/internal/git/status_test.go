package git

import (
	"fmt"
	"os"
	"path/filepath"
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
// countUncommitted
// ---------------------------------------------------------------------------

func TestCountUncommitted(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  int
	}{
		{"empty", "", 0},
		{"single line", "M  file.go", 1},
		{"two lines", "M  a.go\nA  b.go", 2},
		{"three lines", "M  a.go\nA  b.go\n?? c.go", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := countUncommitted(tt.input)
			if got != tt.want {
				t.Errorf("countUncommitted(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// detectConflicts
// ---------------------------------------------------------------------------

func TestDetectConflicts(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{"empty", "", false},
		{"modified only", "M  file.go", false},
		{"UU conflict", "UU file.go", true},
		{"AA conflict", "AA file.go", true},
		{"DD conflict", "DD file.go", true},
		{"DU conflict", "DU file.go", true},
		{"UD conflict", "UD file.go", true},
		{"AU conflict", "AU file.go", true},
		{"mixed with one conflict", "M  a.go\nUU b.go\nA  c.go", true},
		{"multiple non-conflict", "M  a.go\nA  b.go\n?? c.go", false},
		{"short line", "M", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := detectConflicts(tt.input)
			if got != tt.want {
				t.Errorf("detectConflicts(%q) = %v, want %v", tt.input, got, tt.want)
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

const testRepo = "/repo"

func repoMock(overrides map[string]resp) *mockRunner {
	defaults := map[string]resp{
		testRepo + " rev-parse --abbrev-ref HEAD":                      {output: "main"},
		testRepo + " status --porcelain":                               {output: ""},
		testRepo + " rev-parse --abbrev-ref @{upstream}":               {output: "origin/main"},
		testRepo + " rev-list --left-right --count HEAD...@{upstream}": {output: "0\t0"},
		testRepo + " log -1 --format=%cr":                              {output: "2 hours ago"},
	}
	for k, v := range overrides {
		defaults[k] = v
	}
	return newMock(defaults)
}

func TestGetRepoInfo_Clean(t *testing.T) {
	useMock(t, repoMock(nil))
	info, err := GetRepoInfo(t.Context(), testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Branch != "main" {
		t.Errorf("Branch = %q, want %q", info.Branch, "main")
	}
	if info.Status != StatusClean {
		t.Errorf("Status = %q, want %q", info.Status, StatusClean)
	}
	if info.Ahead != 0 || info.Behind != 0 {
		t.Errorf("Ahead/Behind = (%d,%d), want (0,0)", info.Ahead, info.Behind)
	}
	if info.UncommittedChanges != 0 {
		t.Errorf("UncommittedChanges = %d, want 0", info.UncommittedChanges)
	}
	if info.LastCommit != "2 hours ago" {
		t.Errorf("LastCommit = %q, want %q", info.LastCommit, "2 hours ago")
	}
}

func TestGetRepoInfo_Uncommitted(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " status --porcelain": {output: "M  file.go"},
	}))
	info, err := GetRepoInfo(t.Context(), testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusUncommitted {
		t.Errorf("Status = %q, want %q", info.Status, StatusUncommitted)
	}
	if info.UncommittedChanges != 1 {
		t.Errorf("UncommittedChanges = %d, want 1", info.UncommittedChanges)
	}
}

func TestGetRepoInfo_Conflict(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " status --porcelain": {output: "UU conflicted.go"},
	}))
	info, err := GetRepoInfo(t.Context(), testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusConflict {
		t.Errorf("Status = %q, want %q", info.Status, StatusConflict)
	}
}

func TestGetRepoInfo_Diverged(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " rev-list --left-right --count HEAD...@{upstream}": {output: "2\t3"},
	}))
	info, err := GetRepoInfo(t.Context(), testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusDiverged {
		t.Errorf("Status = %q, want %q", info.Status, StatusDiverged)
	}
	if info.Ahead != 2 || info.Behind != 3 {
		t.Errorf("Ahead/Behind = (%d,%d), want (2,3)", info.Ahead, info.Behind)
	}
}

func TestGetRepoInfo_Ahead(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " rev-list --left-right --count HEAD...@{upstream}": {output: "5\t0"},
	}))
	info, err := GetRepoInfo(t.Context(), testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusAhead {
		t.Errorf("Status = %q, want %q", info.Status, StatusAhead)
	}
}

func TestGetRepoInfo_Behind(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " rev-list --left-right --count HEAD...@{upstream}": {output: "0\t4"},
	}))
	info, err := GetRepoInfo(t.Context(), testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusBehind {
		t.Errorf("Status = %q, want %q", info.Status, StatusBehind)
	}
}

func TestGetRepoInfo_BranchError(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " rev-parse --abbrev-ref HEAD": {err: fmt.Errorf("not a git repo")},
	}))
	_, err := GetRepoInfo(t.Context(), testRepo)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGetRepoInfo_StatusError(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " rev-parse --abbrev-ref HEAD": {output: "main"},
		testRepo + " status --porcelain":          {err: fmt.Errorf("status failed")},
	}))
	_, err := GetRepoInfo(t.Context(), testRepo)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGetRepoInfo_NoUpstream(t *testing.T) {
	useMock(t, repoMock(map[string]resp{
		testRepo + " rev-parse --abbrev-ref @{upstream}": {err: fmt.Errorf("no upstream")},
	}))
	info, err := GetRepoInfo(t.Context(), testRepo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Status != StatusClean {
		t.Errorf("Status = %q, want %q", info.Status, StatusClean)
	}
	if info.Ahead != 0 || info.Behind != 0 {
		t.Errorf("Ahead/Behind = (%d,%d), want (0,0)", info.Ahead, info.Behind)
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
