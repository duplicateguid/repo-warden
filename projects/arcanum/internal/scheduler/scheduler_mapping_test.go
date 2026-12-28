package scheduler

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/refresh"
)

func TestSchedulerSetLastResult(t *testing.T) {
	s := New(mockRunner{}, nil)
	finished := time.Now().Add(-time.Minute).Truncate(time.Second)
	summary := &refresh.Summary{FinishedAt: finished, TotalRepos: 2}

	s.SetLastResult(summary)

	if !s.LastRefreshed().Equal(finished) {
		t.Fatalf("LastRefreshed() = %v, want %v", s.LastRefreshed(), finished)
	}
	if s.LastResult() != summary {
		t.Fatalf("LastResult() did not return summary")
	}
}

func TestSyncResultToRepoResult(t *testing.T) {
	repoPath := filepath.Join(t.TempDir(), "repo")
	tests := []struct {
		name       string
		result     *git.SyncResult
		err        error
		wantStatus refresh.BranchStatus
		wantError  bool
	}{
		{name: "error", err: errors.New("boom"), wantError: true},
		{name: "nil result", wantError: true},
		{name: "synced", result: &git.SyncResult{Status: git.SyncStatusSynced}, wantStatus: refresh.StatusUpdated},
		{name: "cleaned", result: &git.SyncResult{Status: git.SyncStatusCleaned}, wantStatus: refresh.StatusUpdated},
		{name: "skipped", result: &git.SyncResult{Status: git.SyncStatusSkipped}, wantStatus: refresh.StatusSkipped},
		{name: "unrestored", result: &git.SyncResult{Status: git.SyncStatusUnrestored, Detail: "in stash 5a5"}, wantStatus: refresh.StatusUnrestored, wantError: true},
		{name: "failed", result: &git.SyncResult{Status: git.SyncStatusFailed, Detail: "bad"}, wantStatus: refresh.StatusError, wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := syncResultToRepoResult(repoPath, tt.result, tt.err)
			if tt.wantError {
				if got.Error == "" {
					t.Fatalf("Error = empty")
				}
				return
			}
			if got.Error != "" {
				t.Fatalf("Error = %q", got.Error)
			}
			if len(got.Branches) != 1 {
				t.Fatalf("Branches len = %d, want 1", len(got.Branches))
			}
			if got.Branches[0].Status != tt.wantStatus {
				t.Fatalf("Status = %v, want %v", got.Branches[0].Status, tt.wantStatus)
			}
		})
	}
}
