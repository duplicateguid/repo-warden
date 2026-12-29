package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/refresh"
)

// ---------------------------------------------------------------------------
// syncAllRepos concurrency tests
//
// syncAllRepos (scheduler.go) fans repos out across parallel.Map and
// serializes aliases of the same repository via a keyed lock on
// git.CanonicalRepoKey. git.SyncRepo has no injectable per-call runner of its
// own, but the git package already exposes a package-level runner hook
// (git.SetRunner, used elsewhere in this file's mockRunner) that every git.*
// helper — including SyncRepo and CanonicalRepoKey — goes through. That
// existing seam is enough to drive syncAllRepos deterministically without a
// real git repository or a production code change, reusing the gating and
// peak-concurrency patterns already established in
// internal/refresh/refresh_test.go (gatedRunner / trackingRunner).
// ---------------------------------------------------------------------------

// syncFakeRunner drives git.SyncRepo through its default-branch fast-forward
// path (checkout is on the default branch, fetch and pull both succeed, so
// every repo resolves to git.SyncStatusSynced) so tests can focus purely on
// the concurrency and ordering behavior of syncAllRepos.
type syncFakeRunner struct {
	stateMu      sync.Mutex
	active       int
	maxActive    int
	canonicalDir func(repoPath string) string
	onFetch      func(repoPath string)
}

func (r *syncFakeRunner) Run(_ context.Context, repoPath string, args ...string) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	switch args[0] {
	case "rev-parse":
		return r.revParse(repoPath, args)
	case "symbolic-ref":
		return "refs/remotes/origin/main", nil
	case "rev-list":
		// One commit behind the upstream.
		return "0\t1", nil
	case "fetch":
		r.trackFetch(repoPath)
		return "", nil
	default:
		// Covers "merge" (--ff-only succeeds) and any other subcommand.
		return "", nil
	}
}

// revParse answers the handful of `git rev-parse` forms SyncRepo's helpers
// issue: --abbrev-ref HEAD (current branch), --git-dir (rebase/merge-in-
// progress checks), and --git-common-dir (git.CanonicalRepoKey's identity).
func (r *syncFakeRunner) revParse(repoPath string, args []string) (string, error) {
	if len(args) < 2 {
		return "abc123", nil
	}
	switch args[1] {
	case "--abbrev-ref":
		return "main", nil
	case "--git-dir":
		// A path that will never exist, so the checks for a rebase or a merge
		// (which os.Stat under this dir) always report false.
		return "/nonexistent", nil
	case "--git-common-dir":
		if r.canonicalDir != nil {
			return r.canonicalDir(repoPath), nil
		}
		return repoPath, nil
	default:
		return "abc123", nil
	}
}

// trackFetch records peak concurrent "fetch" calls and, if set, invokes
// onFetch while the call is "in flight" so tests can gate or delay it.
func (r *syncFakeRunner) trackFetch(repoPath string) {
	r.stateMu.Lock()
	r.active++
	if r.active > r.maxActive {
		r.maxActive = r.active
	}
	r.stateMu.Unlock()

	if r.onFetch != nil {
		r.onFetch(repoPath)
	}

	r.stateMu.Lock()
	r.active--
	r.stateMu.Unlock()
}

func (r *syncFakeRunner) peakConcurrency() int {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	return r.maxActive
}

// installSyncFakeRunner installs r as the git package's global runner for the
// duration of the test and restores it afterward. git.SetRunner is
// process-global, so callers must not run these tests with t.Parallel().
func installSyncFakeRunner(t *testing.T, r *syncFakeRunner) {
	t.Helper()
	git.SetRunner(r)
	t.Cleanup(func() { git.SetRunner(nil) })
}

// distinctCanonicalDir returns each repo's own path as its canonical
// directory, i.e. every repo is a distinct identity.
func distinctCanonicalDir(repoPath string) string {
	return repoPath
}

// TestSyncAllRepos_RunsDistinctReposConcurrently guards that genuinely
// distinct repositories still fan out in parallel through syncAllRepos.
// Coordination is deterministic: the fetch call for every repo blocks until
// all repos have arrived, so a serial (or over-serialized) implementation
// would deadlock and time out rather than flake on a busy runner.
func TestSyncAllRepos_RunsDistinctReposConcurrently(t *testing.T) {
	repos := []string{"/repos/alpha", "/repos/beta", "/repos/gamma"}

	arrived := make(chan struct{}, len(repos))
	release := make(chan struct{})
	go func() {
		for range repos {
			<-arrived
		}
		close(release)
	}()

	r := &syncFakeRunner{
		canonicalDir: distinctCanonicalDir,
		onFetch: func(string) {
			arrived <- struct{}{}
			<-release
		},
	}
	installSyncFakeRunner(t, r)

	s := New(nil, nil)
	summary := refresh.SummarizeSyncs(s.syncAllRepos(t.Context(), repos, nil))

	if summary.TotalRepos != len(repos) {
		t.Fatalf("want %d repos, got %d", len(repos), summary.TotalRepos)
	}
	if summary.TotalErrors != 0 {
		t.Fatalf("want 0 errors, got %d", summary.TotalErrors)
	}
	if got := r.peakConcurrency(); got != len(repos) {
		t.Fatalf("want peak concurrency %d, got %d: distinct repos did not run in parallel", len(repos), got)
	}
}

// TestSyncAllRepos_SerializesAliasedRepos is the regression test for the
// keyed lock: two repo paths that alias the same underlying git directory
// (e.g. a symlink or a duplicate config entry) must never fetch/rebase at
// the same time, even though they are still processed for every entry.
func TestSyncAllRepos_SerializesAliasedRepos(t *testing.T) {
	repos := []string{"/repos/real", "/repos/alias-of-real"}

	r := &syncFakeRunner{
		// Every repo path canonicalizes to the same identity, so the keyed
		// lock must serialize them. Must be absolute: CanonicalRepoKey joins
		// a relative --git-common-dir response onto repoPath, which would
		// make the "shared" key diverge per repo again.
		canonicalDir: func(string) string { return "/shared-canonical-dir" },
		onFetch: func(string) {
			// Sleep briefly so an incorrectly-unserialized second fetch has a
			// real window to overlap and be observed; the pass/fail
			// assertion itself is the deterministic peak-concurrency count
			// below, not this delay. Mirrors internal/refresh's trackingRunner.
			time.Sleep(2 * time.Millisecond)
		},
	}
	installSyncFakeRunner(t, r)

	s := New(nil, nil)
	summary := refresh.SummarizeSyncs(s.syncAllRepos(t.Context(), repos, nil))

	if summary.TotalRepos != len(repos) {
		t.Fatalf("want %d repos, got %d", len(repos), summary.TotalRepos)
	}
	if got := r.peakConcurrency(); got != 1 {
		t.Fatalf("aliased repositories ran concurrently: peak concurrency %d, want 1", got)
	}
}

// TestSyncAllRepos_StableOrderAndCounts asserts that syncAllRepos' results
// stay in input order and the resulting counts stay stable, regardless of
// which repo's fetch happens to finish first. Repo "slow-first" is made to
// finish last while listed first, so a completion-order-dependent
// aggregation bug would reorder or miscount the summary.
func TestSyncAllRepos_StableOrderAndCounts(t *testing.T) {
	repos := []string{"/repos/slow-first", "/repos/fast-second", "/repos/fast-third"}

	r := &syncFakeRunner{
		canonicalDir: distinctCanonicalDir,
		onFetch: func(repoPath string) {
			if repoPath == "/repos/slow-first" {
				time.Sleep(15 * time.Millisecond)
			}
		},
	}
	installSyncFakeRunner(t, r)

	s := New(nil, nil)
	summary := refresh.SummarizeSyncs(s.syncAllRepos(t.Context(), repos, nil))

	if summary.TotalRepos != len(repos) {
		t.Fatalf("want %d repos, got %d", len(repos), summary.TotalRepos)
	}
	if summary.TotalErrors != 0 {
		t.Fatalf("want 0 errors, got %d", summary.TotalErrors)
	}
	if summary.TotalUpdated != len(repos) {
		t.Fatalf("want %d updated (all synced), got %d", len(repos), summary.TotalUpdated)
	}
	if len(summary.Repos) != len(repos) {
		t.Fatalf("want %d repo results, got %d", len(repos), len(summary.Repos))
	}
	for i, want := range repos {
		if got := summary.Repos[i].Path; got != want {
			t.Fatalf("result order broken at index %d: want %q, got %q", i, want, got)
		}
	}
}

func TestSyncAllRepos_SkipsExcluded(t *testing.T) {
	const keep = "/repos/keep"
	tests := []struct {
		name        string
		repos       []string
		excluded    func(string) bool
		wantFetches int
		wantSkipped int
	}{
		{"nil predicate syncs all", []string{keep, "/repos/frozen"}, nil, 2, 0},
		{"excluded repo skipped", []string{keep, "/repos/frozen"}, func(p string) bool { return p == "/repos/frozen" }, 1, 1},
		{"all excluded", []string{"/repos/frozen"}, func(string) bool { return true }, 0, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var mu sync.Mutex
			fetches := 0
			installSyncFakeRunner(t, &syncFakeRunner{
				canonicalDir: distinctCanonicalDir,
				onFetch: func(string) {
					mu.Lock()
					fetches++
					mu.Unlock()
				},
			})

			summary := refresh.SummarizeSyncs(New(nil, nil).syncAllRepos(t.Context(), tt.repos, tt.excluded))

			if summary.TotalRepos != len(tt.repos) {
				t.Errorf("TotalRepos = %d, want %d", summary.TotalRepos, len(tt.repos))
			}
			if fetches != tt.wantFetches {
				t.Errorf("fetches = %d, want %d", fetches, tt.wantFetches)
			}
			skipped := 0
			for _, rr := range summary.Repos {
				for _, br := range rr.Branches {
					if br.Detail == config.AutoSyncExcludedDetail && br.Status == refresh.StatusSkipped {
						skipped++
					}
				}
			}
			if skipped != tt.wantSkipped || summary.TotalSkipped < tt.wantSkipped {
				t.Errorf("excluded skipped = %d (TotalSkipped %d), want %d", skipped, summary.TotalSkipped, tt.wantSkipped)
			}
		})
	}
}

func TestSetExcludeFunc(t *testing.T) {
	s := New(nil, nil)
	s.SetExcludeFunc(func(string) bool { return true })
	if s.excluded == nil {
		t.Fatal("exclude func not stored")
	}
	s.SetExcludeFunc(nil)
	if s.excluded != nil {
		t.Fatal("exclude func not cleared")
	}
}
