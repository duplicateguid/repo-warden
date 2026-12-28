package scheduler

import (
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/refresh"
)

func TestSyncResultToRepoResultDiverged(t *testing.T) {
	repoPath := filepath.Join(t.TempDir(), "repo")
	tests := []struct {
		name         string
		result       *git.SyncResult
		wantName     string
		wantDiverged bool
	}{
		{
			name:         "diverged names the branch",
			result:       &git.SyncResult{Status: git.SyncStatusSkipped, DivergedBranch: "feature/x"},
			wantName:     "feature/x",
			wantDiverged: true,
		},
		{
			name:     "skipped for another reason",
			result:   &git.SyncResult{Status: git.SyncStatusSkipped, Detail: "no upstream branch"},
			wantName: "repo",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			br := syncResultToRepoResult(repoPath, tt.result, nil).Branches[0]
			if br.Name != tt.wantName || br.Diverged != tt.wantDiverged || br.Status != refresh.StatusSkipped {
				t.Errorf("branch = %+v, want %q diverged=%v", br, tt.wantName, tt.wantDiverged)
			}
		})
	}
}

func TestSummarizeCountsAFailedSyncOnce(t *testing.T) {
	repoPath := filepath.Join(t.TempDir(), "repo")
	of := func(status string) refresh.RepoResult {
		return syncResultToRepoResult(repoPath, &git.SyncResult{Status: status, Detail: "why"}, nil)
	}
	tests := []struct {
		name    string
		results []refresh.RepoResult
		want    int
	}{
		{name: "failed", results: []refresh.RepoResult{of(git.SyncStatusFailed)}, want: 1},
		{name: "unrestored", results: []refresh.RepoResult{of(git.SyncStatusUnrestored)}, want: 1},
		{name: "not run", results: []refresh.RepoResult{syncResultToRepoResult(repoPath, nil, nil)}, want: 1},
		{name: "two failed", results: []refresh.RepoResult{of(git.SyncStatusFailed), of(git.SyncStatusFailed)}, want: 2},
		{name: "skipped", results: []refresh.RepoResult{of(git.SyncStatusSkipped)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := summarize(tt.results)
			if got.TotalErrors != tt.want || got.TotalRepos != len(tt.results) {
				t.Errorf("errors = %d of %d repos, want %d of %d", got.TotalErrors, got.TotalRepos, tt.want, len(tt.results))
			}
		})
	}
}
