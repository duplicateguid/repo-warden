package security

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNewFixer(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)

	t.Run("with logger", func(t *testing.T) {
		called := false
		f := NewFixer(scanner, store, func(string, ...any) { called = true })
		if f == nil {
			t.Fatal("expected non-nil fixer")
		}
		f.log("test")
		if !called {
			t.Fatal("expected log function to be called")
		}
	})

	t.Run("nil logger uses no-op", func(t *testing.T) {
		f := NewFixer(scanner, store, nil)
		if f == nil {
			t.Fatal("expected non-nil fixer")
		}
		// Should not panic.
		f.log("test %s %d", "hello", 42)
	})
}

func TestFixerStatusNil(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)

	job := f.FixStatus("no-such-repo")
	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}
}

func TestFixerCancelNoOp(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)

	// Should not panic when cancelling a non-existent job.
	f.Cancel("non-existent-repo")
}

func TestFixerCancelActiveJob(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	repoID := "cancel-fix-repo"
	cancelled := false

	f.mu.Lock()
	f.active[repoID] = &FixJob{
		status: FixFixing,
		cancel: func() { cancelled = true },
	}

	f.mu.Unlock()

	f.Cancel(repoID)
	if !cancelled {
		t.Fatal("expected cancel function to be called")
	}
}

func TestFixerCancelStoresFunc(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	repoID := "cancel-stores-test"

	cancelled := false
	f.mu.Lock()
	f.active[repoID] = &FixJob{
		status: FixFixing,
		output: []string{},
		cancel: func() { cancelled = true },
	}
	f.mu.Unlock()

	ok := f.Cancel(repoID)
	if !ok {
		t.Fatal("expected Cancel to return true")
	}
	if !cancelled {
		t.Fatal("expected cancel function to be called")
	}

	job := f.FixStatus(repoID)
	if job == nil {
		t.Fatal("expected job to still exist")
		return
	}
	if job.GetStatus() != FixFailed {
		t.Fatalf("expected status FixFailed, got %q", job.GetStatus())
	}
	if job.GetError() != "cancelled by user" {
		t.Fatalf("expected error 'cancelled by user', got %q", job.GetError())
	}
}

func TestRecoverStaleFixes(t *testing.T) {
	tests := []struct {
		name           string
		status         FixStatus
		wantRecovered  bool
		expectedStatus FixStatus
	}{
		{"in-progress fixing", FixFixing, true, FixFailed},
		{"in-progress creating_worktree", FixCreatingWorktree, true, FixFailed},
		{"in-progress analyzing", FixAnalyzing, true, FixFailed},
		{"in-progress committing", FixCommitting, true, FixFailed},
		{"in-progress verifying", FixVerifying, true, FixFailed},
		{"in-progress creating_pr", FixCreatingPR, true, FixFailed},
		{"terminal done", FixDone, false, FixDone},
		{"terminal failed", FixFailed, false, FixFailed},
		{"terminal idle", FixIdle, false, FixIdle},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := tempSecurityStore(t)
			scanner := NewScanner(store, nil)
			repoID := "recover-" + string(tc.status)
			state := &FixJobState{
				RepoID:    repoID,
				Status:    tc.status,
				Step:      2,
				Output:    []string{"some output"},
				StartedAt: time.Now().Add(-10 * time.Minute),
				UpdatedAt: time.Now().Add(-5 * time.Minute),
			}
			if err := store.SaveFixState(state); err != nil {
				t.Fatalf("SaveFixState: %v", err)
			}

			var logs []string
			f := NewFixer(scanner, store, func(format string, args ...any) {
				logs = append(logs, fmt.Sprintf(format, args...))
			})
			f.RecoverStaleFixes(nil)

			got, err := store.GetFixState(repoID)
			if err != nil {
				t.Fatalf("GetFixState: %v", err)
			}
			if got == nil {
				t.Fatal("expected state to still exist")
				return
			}
			if got.Status != tc.expectedStatus {
				t.Fatalf("expected status %q, got %q", tc.expectedStatus, got.Status)
			}
			if tc.wantRecovered {
				if got.Error != "interrupted by service restart" {
					t.Fatalf("expected error 'interrupted by service restart', got %q", got.Error)
				}
				if len(logs) == 0 {
					t.Fatal("expected recovery log messages")
				}
			}
		})
	}
}

func TestRecoverStaleFixesMultipleRepos(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)

	// Save three states: one stale, one done, one failed.
	stale := &FixJobState{
		RepoID: "repo-stale", Status: FixFixing, Step: 3,
		Output: []string{"doing work"}, StartedAt: time.Now(),
	}
	done := &FixJobState{
		RepoID: "repo-done", Status: FixDone, Step: 7,
		Output: []string{"done"}, StartedAt: time.Now(),
	}
	failed := &FixJobState{
		RepoID: "repo-failed", Status: FixFailed, Step: 2,
		Output: []string{"failed"}, Error: "original error", StartedAt: time.Now(),
	}

	for _, s := range []*FixJobState{stale, done, failed} {
		if err := store.SaveFixState(s); err != nil {
			t.Fatalf("SaveFixState(%s): %v", s.RepoID, err)
		}
	}

	f := NewFixer(scanner, store, nil)
	f.RecoverStaleFixes(nil)

	// Only the stale one should be marked as failed.
	gotStale, _ := store.GetFixState("repo-stale")
	if gotStale == nil {
		t.Fatal("expected stale state to exist")
		return
	}
	if gotStale.Status != FixFailed {
		t.Fatalf("stale: expected FixFailed, got %q", gotStale.Status)
	}
	if gotStale.Error != "interrupted by service restart" {
		t.Fatalf("stale: expected restart error, got %q", gotStale.Error)
	}

	// Done/failed should be unchanged.
	gotDone, _ := store.GetFixState("repo-done")
	if gotDone == nil {
		t.Fatal("expected done state to exist")
		return
	}
	if gotDone.Status != FixDone {
		t.Fatalf("done: expected FixDone, got %q", gotDone.Status)
	}

	gotFailed, _ := store.GetFixState("repo-failed")
	if gotFailed == nil {
		t.Fatal("expected failed state to exist")
		return
	}
	if gotFailed.Status != FixFailed {
		t.Fatalf("failed: expected FixFailed, got %q", gotFailed.Status)
	}
	if gotFailed.Error != "original error" {
		t.Fatalf("failed: expected original error preserved, got %q", gotFailed.Error)
	}
}

func TestRecoverStaleFixesPreservesWorktree(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	repoDir := t.TempDir()
	worktreeDir := filepath.Join(repoDir, "repo-security-fix")
	if err := os.MkdirAll(worktreeDir, 0o755); err != nil {
		t.Fatalf("creating fake worktree: %v", err)
	}

	state := &FixJobState{
		RepoID:       "stale-with-worktree",
		RepoPath:     repoDir,
		Status:       FixFixing,
		Step:         3,
		WorktreePath: worktreeDir,
		BranchName:   "security/fix-cves-12345",
		Output:       []string{"some output"},
		StartedAt:    time.Now(),
	}
	if err := store.SaveFixState(state); err != nil {
		t.Fatalf("SaveFixState: %v", err)
	}

	f := NewFixer(scanner, store, nil)
	f.RecoverStaleFixes(nil)

	// State should be marked failed.
	got, err := store.GetFixState("stale-with-worktree")
	if err != nil {
		t.Fatalf("GetFixState: %v", err)
	}
	if got == nil {
		t.Fatal("expected state to exist")
		return
	}
	if got.Status != FixFailed {
		t.Fatalf("expected FixFailed, got %q", got.Status)
	}

	// Worktree directory should still exist (preserved for resume).
	if _, err := os.Stat(worktreeDir); os.IsNotExist(err) {
		t.Fatal("expected worktree directory to be preserved, but it was deleted")
	}
}
