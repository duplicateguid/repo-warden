package scheduler

import (
	"context"
	"testing"

	"udit.ca/arcanum/internal/git"
)

func TestSetSync(t *testing.T) {
	git.SetRunner(&syncFakeRunner{})
	t.Cleanup(func() { git.SetRunner(nil) })
	repo := t.TempDir()
	s := New(nil, nil)
	var synced []string
	s.SetSync(func(_ context.Context, repoPath string) (*git.SyncResult, error) {
		synced = append(synced, repoPath)
		return &git.SyncResult{Status: git.SyncStatusSkipped, Detail: "by the one that was set"}, nil
	})

	got := s.syncAllRepos(t.Context(), []string{repo}, nil)

	if len(synced) != 1 || synced[0] != repo {
		t.Errorf("synced %v, want %s", synced, repo)
	}
	if len(got) != 1 || got[0].Result == nil || got[0].Result.Detail != "by the one that was set" {
		t.Errorf("syncAllRepos() = %+v", got)
	}
}
