package refresh

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/repolock"
)

// mockRunner records calls and returns pre-configured output. It is safe for
// concurrent use so RefreshAll's parallel fan-out can be exercised under -race.
type mockRunner struct {
	mu      sync.Mutex
	calls   []string
	outputs map[string]string
	errors  map[string]error
}

func newMockRunner() *mockRunner {
	return &mockRunner{
		outputs: make(map[string]string),
		errors:  make(map[string]error),
	}
}

func (m *mockRunner) Run(_ context.Context, repoPath string, args ...string) (string, error) {
	key := repoPath + ":" + strings.Join(args, " ")
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, key)
	if err, ok := m.errors[key]; ok {
		return m.outputs[key], err
	}
	return m.outputs[key], nil
}

func (m *mockRunner) set(repoPath, args, output string) {
	m.outputs[repoPath+":"+args] = output
}

func (m *mockRunner) setErr(repoPath, args, output string, err error) {
	key := repoPath + ":" + args
	m.outputs[key] = output
	m.errors[key] = err
}

// fastForwardMain is the command that moves a checked-out main.
const fastForwardMain = "-c merge.directoryRenames=false -c submodule.recurse=false -c pull.twohead=ort " +
	"-c branch.main.mergeOptions= merge --ff-only --no-autostash --no-squash --no-overwrite-ignore @{upstream}"

// useAsGit has git.FastForward, which runs through the package's runner, ask m.
func useAsGit(t *testing.T, m *mockRunner) {
	t.Helper()
	git.SetRunner(m)
	t.Cleanup(func() { git.SetRunner(nil) })
}

// ---------------------------------------------------------------------------
// RefreshRepo tests
// ---------------------------------------------------------------------------

func TestRefreshRepo_BasicFlow(t *testing.T) {
	r := newMockRunner()
	useAsGit(t, r)
	repo := "/test/repo"

	r.set(repo, "fetch --all --prune", "")
	r.set(repo, "rev-parse --abbrev-ref HEAD", "main")
	// Two branches: main (behind by 2) and feature (up to date)
	r.set(repo, "for-each-ref --format=%(refname:short)|%(upstream:short)|%(upstream:track) refs/heads/",
		"main|origin/main|[behind 2]\nfeature|origin/feature|\n")
	r.set(repo, fastForwardMain, "")

	result := RefreshRepo(t.Context(), repo, r)

	if result.Error != "" {
		t.Fatalf("unexpected error: %s", result.Error)
	}
	if len(result.Branches) != 2 {
		t.Fatalf("expected 2 branches, got %d", len(result.Branches))
	}

	// main should be updated (it's the current branch, so merge --ff-only)
	if result.Branches[0].Status != StatusUpdated {
		t.Errorf("main: expected StatusUpdated, got %d", result.Branches[0].Status)
	}
	// feature should be up to date
	if result.Branches[1].Status != StatusUpToDate {
		t.Errorf("feature: expected StatusUpToDate, got %d", result.Branches[1].Status)
	}
}

func TestRefreshRepo_FetchError(t *testing.T) {
	r := newMockRunner()
	repo := "/test/repo"
	r.setErr(repo, "fetch --all --prune", "", fmt.Errorf("network error"))

	result := RefreshRepo(t.Context(), repo, r)

	if result.Error == "" {
		t.Fatal("expected error when fetch fails")
	}
	if !strings.Contains(result.Error, "fetch failed") {
		t.Errorf("unexpected error message: %s", result.Error)
	}
}

func TestRefreshRepo_DivergedBranch(t *testing.T) {
	r := newMockRunner()
	repo := "/test/repo"

	r.set(repo, "fetch --all --prune", "")
	r.set(repo, "rev-parse --abbrev-ref HEAD", "main")
	r.set(repo, "for-each-ref --format=%(refname:short)|%(upstream:short)|%(upstream:track) refs/heads/",
		"main|origin/main|[ahead 1, behind 3]\n")

	result := RefreshRepo(t.Context(), repo, r)

	if result.Error != "" {
		t.Fatalf("unexpected error: %s", result.Error)
	}
	if len(result.Branches) != 1 {
		t.Fatalf("expected 1 branch, got %d", len(result.Branches))
	}
	if result.Branches[0].Status != StatusSkipped {
		t.Errorf("expected StatusSkipped for diverged branch, got %d", result.Branches[0].Status)
	}
}

func TestRefreshRepo_NoUpstream(t *testing.T) {
	r := newMockRunner()
	repo := "/test/repo"

	r.set(repo, "fetch --all --prune", "")
	r.set(repo, "rev-parse --abbrev-ref HEAD", "main")
	r.set(repo, "for-each-ref --format=%(refname:short)|%(upstream:short)|%(upstream:track) refs/heads/",
		"local-only||\n")

	result := RefreshRepo(t.Context(), repo, r)

	if len(result.Branches) != 1 {
		t.Fatalf("expected 1 branch, got %d", len(result.Branches))
	}
	if result.Branches[0].Status != StatusNoUpstream {
		t.Errorf("expected StatusNoUpstream, got %d", result.Branches[0].Status)
	}
}

func TestRefreshRepo_NonCurrentBranch(t *testing.T) {
	r := newMockRunner()
	repo := "/test/repo"

	r.set(repo, "fetch --all --prune", "")
	r.set(repo, "rev-parse --abbrev-ref HEAD", "main")
	r.set(repo, "for-each-ref --format=%(refname:short)|%(upstream:short)|%(upstream:track) refs/heads/",
		"develop|origin/develop|[behind 5]\n")
	r.set(repo, "branch -f develop origin/develop", "")

	result := RefreshRepo(t.Context(), repo, r)

	if result.Branches[0].Status != StatusUpdated {
		t.Errorf("expected StatusUpdated, got %d", result.Branches[0].Status)
	}
}

func TestRefreshRepo_FastForwardError(t *testing.T) {
	r := newMockRunner()
	useAsGit(t, r)
	repo := "/test/repo"

	r.set(repo, "fetch --all --prune", "")
	r.set(repo, "rev-parse --abbrev-ref HEAD", "main")
	r.set(repo, "for-each-ref --format=%(refname:short)|%(upstream:short)|%(upstream:track) refs/heads/",
		"main|origin/main|[behind 1]\n")
	r.setErr(repo, fastForwardMain, "merge conflict", fmt.Errorf("exit status 1"))

	result := RefreshRepo(t.Context(), repo, r)

	if result.Branches[0].Status != StatusError {
		t.Errorf("expected StatusError, got %d", result.Branches[0].Status)
	}
}

// ---------------------------------------------------------------------------
// RefreshAll tests
// ---------------------------------------------------------------------------

func TestRefreshAll_MultipleRepos(t *testing.T) {
	r := newMockRunner()
	useAsGit(t, r)

	for _, repo := range []string{"/repo1", "/repo2"} {
		r.set(repo, "fetch --all --prune", "")
		r.set(repo, "rev-parse --abbrev-ref HEAD", "main")
		r.set(repo, "for-each-ref --format=%(refname:short)|%(upstream:short)|%(upstream:track) refs/heads/",
			"main|origin/main|[behind 1]\n")
		r.set(repo, fastForwardMain, "")
	}

	summary := RefreshAll(t.Context(), []string{"/repo1", "/repo2"}, r, repolock.New())

	if summary.TotalRepos != 2 {
		t.Errorf("expected 2 repos, got %d", summary.TotalRepos)
	}
	if summary.TotalUpdated != 2 {
		t.Errorf("expected 2 updated, got %d", summary.TotalUpdated)
	}
	if summary.FinishedAt.IsZero() {
		t.Error("FinishedAt should be set")
	}
}

func TestRefreshAll_MixedResults(t *testing.T) {
	r := newMockRunner()
	useAsGit(t, r)

	// Repo1: one branch updated
	r.set("/repo1", "fetch --all --prune", "")
	r.set("/repo1", "rev-parse --abbrev-ref HEAD", "main")
	r.set("/repo1", "for-each-ref --format=%(refname:short)|%(upstream:short)|%(upstream:track) refs/heads/",
		"main|origin/main|[behind 1]\n")
	r.set("/repo1", fastForwardMain, "")

	// Repo2: fetch fails
	r.setErr("/repo2", "fetch --all --prune", "", fmt.Errorf("timeout"))

	summary := RefreshAll(t.Context(), []string{"/repo1", "/repo2"}, r, repolock.New())

	if summary.TotalRepos != 2 {
		t.Errorf("expected 2 repos, got %d", summary.TotalRepos)
	}
	if summary.TotalUpdated != 1 {
		t.Errorf("expected 1 updated, got %d", summary.TotalUpdated)
	}
	if summary.TotalErrors != 1 {
		t.Errorf("expected 1 error, got %d", summary.TotalErrors)
	}
}

// ---------------------------------------------------------------------------
// parseBranchLine / parseTrackInfo tests
// ---------------------------------------------------------------------------

func TestParseBranchLine(t *testing.T) {
	tests := []struct {
		line string
		want branchInfo
	}{
		{"main|origin/main|[behind 2]", branchInfo{"main", "origin/main", 0, 2}},
		{"feature|origin/feature|[ahead 3, behind 1]", branchInfo{"feature", "origin/feature", 3, 1}},
		{"local||", branchInfo{"local", "", 0, 0}},
		{"dev|origin/dev|", branchInfo{"dev", "origin/dev", 0, 0}},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			got := parseBranchLine(tt.line)
			if got != tt.want {
				t.Errorf("parseBranchLine(%q) = %+v, want %+v", tt.line, got, tt.want)
			}
		})
	}
}

// trackingRunner records the peak number of concurrent Run calls so tests can
// assert that mutating work on aliased repositories is serialized.
type trackingRunner struct {
	mu     sync.Mutex
	active int
	max    int
}

func (r *trackingRunner) Run(_ context.Context, _ string, args ...string) (string, error) {
	r.mu.Lock()
	r.active++
	if r.active > r.max {
		r.max = r.active
	}
	r.mu.Unlock()

	time.Sleep(2 * time.Millisecond)

	r.mu.Lock()
	r.active--
	r.mu.Unlock()

	if len(args) >= 1 && args[0] == "rev-parse" {
		return "main", nil
	}
	return "", nil
}

// TestRefreshAll_SerializesAliasedRepos checks that two config entries for the
// same repository, a directory and a symlink to it, are never refreshed at once:
// they are one checkout.
func TestRefreshAll_SerializesAliasedRepos(t *testing.T) {
	tmp := t.TempDir()
	real := filepath.Join(tmp, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tmp, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	r := &trackingRunner{}
	summary := RefreshAll(t.Context(), []string{real, link}, r, repolock.New())
	if len(summary.Repos) != 2 {
		t.Fatalf("want 2 repo results, got %d", len(summary.Repos))
	}
	if r.max != 1 {
		t.Fatalf("aliased repositories ran concurrently: peak concurrency %d, want 1", r.max)
	}
}

// TestRefreshAll_RunsDistinctReposConcurrently guards the other direction:
// genuinely distinct repositories must still fan out in parallel. Coordination
// is deterministic — a watcher only releases the two fetches once both have
// arrived, so a serial implementation would deadlock (and time out) rather than
// flake on a busy runner.
func TestRefreshAll_RunsDistinctReposConcurrently(t *testing.T) {
	tmp := t.TempDir()
	repos := make([]string, 2)
	for i := range repos {
		d := filepath.Join(tmp, fmt.Sprintf("repo-%d", i))
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		repos[i] = d
	}

	r := &gatedRunner{arrived: make(chan struct{}, len(repos)), release: make(chan struct{})}
	go func() {
		for range repos {
			<-r.arrived
		}
		close(r.release)
	}()

	summary := RefreshAll(t.Context(), repos, r, repolock.New())
	if len(summary.Repos) != len(repos) {
		t.Fatalf("want %d repo results, got %d", len(repos), len(summary.Repos))
	}
}

// gatedRunner blocks each repo's initial fetch until every repo has reached it,
// so a test can prove distinct repos are in flight simultaneously without timing
// assumptions.
type gatedRunner struct {
	arrived chan struct{}
	release chan struct{}
}

func (r *gatedRunner) Run(_ context.Context, _ string, args ...string) (string, error) {
	if len(args) >= 1 && args[0] == "fetch" {
		r.arrived <- struct{}{}
		<-r.release
	}
	if len(args) >= 1 && args[0] == "rev-parse" {
		return "main", nil
	}
	return "", nil
}
