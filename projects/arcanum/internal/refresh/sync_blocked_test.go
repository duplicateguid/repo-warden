package refresh

import (
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/repolock"
	"udit.ca/arcanum/internal/syncstate"
)

func blockedResult() *git.SyncResult {
	return &git.SyncResult{
		Status: git.SyncStatusBlocked, Detail: "uncommitted changes",
		Blocked: git.NewSyncBlock(git.SyncBlockUncommitted, "work", "uncommitted changes", []string{"a.go"}),
	}
}

// syncHeldWith runs one sync that returns each of results in turn, and returns
// what was published.
func syncHeldWith(t *testing.T, states *syncstate.Store, results ...*git.SyncResult) []notification.Notification {
	t.Helper()
	repo, locks, bus := t.TempDir(), repolock.New(), notification.NewEventBus()
	var published []notification.Notification
	unsubscribe := bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) {
		published = append(published, e.Notification)
	})
	for _, result := range results {
		if _, err := SyncHeld(t.Context(), locks, bus, states, repo, func() (*git.SyncResult, error) {
			return result, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	unsubscribe()
	return published
}

func TestSyncHeldNotifiesWhenARepositoryBecomesBlocked(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	synced := func() *git.SyncResult { return &git.SyncResult{Status: git.SyncStatusSynced} }
	failed := func() *git.SyncResult { return &git.SyncResult{Status: git.SyncStatusFailed} }
	tests := []struct {
		name    string
		dir     string
		results []*git.SyncResult
		want    int
	}{
		{name: "blocked twice", results: []*git.SyncResult{blockedResult(), blockedResult()}, want: 1},
		{name: "blocked, failed, blocked", results: []*git.SyncResult{blockedResult(), failed(), blockedResult()}, want: 1},
		{name: "blocked, synced, blocked", results: []*git.SyncResult{blockedResult(), blockedResult(), synced(), blockedResult()}, want: 2},
		{name: "a store that cannot be written", dir: filepath.Join(file, "sync"), results: []*git.SyncResult{blockedResult(), blockedResult()}, want: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := tt.dir
			if dir == "" {
				dir = t.TempDir()
			}
			states := syncstate.NewStoreWithDir(dir)
			states.SetLogger(t.Logf)
			published := syncHeldWith(t, states, tt.results...)
			if len(published) != tt.want {
				t.Fatalf("published %+v, want %d", published, tt.want)
			}
			for _, n := range published {
				if n.Type != notification.EventRefreshBlocked || n.Severity != notification.SeverityError {
					t.Errorf("published %+v", n)
				}
			}
		})
	}
}

func TestSummaryOfABlockedRepository(t *testing.T) {
	repo := SyncedRepo{Path: "/r/app", Result: blockedResult()}
	if !repo.Failed() || !repo.Attempted() {
		t.Errorf("Failed() = %v, Attempted() = %v", repo.Failed(), repo.Attempted())
	}
	summary := SummarizeSyncs([]SyncedRepo{repo})
	if summary.TotalErrors != 1 || summary.TotalUpdated != 0 || summary.TotalSkipped != 0 {
		t.Errorf("summary = %+v", summary)
	}
	got := summary.Repos[0]
	if got.Error != repo.Result.Detail || len(got.Branches) != 1 || got.Branches[0].Status != StatusBlocked {
		t.Errorf("result = %+v", got)
	}
	if changed := ChangedPaths([]SyncedRepo{repo}); len(changed) != 0 {
		t.Errorf("changed = %v", changed)
	}
}
