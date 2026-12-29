package refresh

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/repolock"
	"udit.ca/arcanum/internal/syncstate"
)

const syncedPath = "/repos/repo"

func TestSyncAllReportsEachRepository(t *testing.T) {
	boom := errors.New("boom")
	results := map[string]*git.SyncResult{
		"/updated": {Status: git.SyncStatusSynced, Changed: true},
		"/current": {Status: git.SyncStatusUnchanged},
	}
	errs := map[string]error{"/broken": boom, "/busy": repolock.ErrBusy, "/late": fmt.Errorf("held: %w", repolock.ErrClosed)}
	paths := []string{"/updated", "/frozen", "/broken", "/busy", "/current", "/late", "/silent"}

	got := SyncAll(paths, func(path string) bool { return path == "/frozen" }, func(path string) (*git.SyncResult, error) {
		if path == "/frozen" {
			t.Error("synced an excluded repository")
		}
		return results[path], errs[path]
	})

	want := []struct {
		status, detail string
		err            error
		attempted      bool
		failed         bool
	}{
		{status: git.SyncStatusSynced, attempted: true},
		{status: git.SyncStatusSkipped, detail: config.AutoSyncExcludedDetail},
		{err: boom, attempted: true, failed: true},
		{status: git.SyncStatusSkipped, detail: repolock.ErrBusy.Error()},
		{status: git.SyncStatusUnchanged, attempted: true},
		{status: git.SyncStatusSkipped, detail: errs["/late"].Error()},
		{err: errNoResult, attempted: true, failed: true},
	}
	for i, repo := range got {
		w := want[i]
		if repo.Path != paths[i] || !errors.Is(repo.Err, w.err) || repo.Attempted() != w.attempted || repo.Failed() != w.failed {
			t.Errorf("%s = %+v, want %+v", paths[i], repo, w)
		}
		if (repo.Result == nil) != (w.err != nil) {
			t.Fatalf("%s: result %+v with error %v", repo.Path, repo.Result, repo.Err)
		}
		if repo.Result != nil && (repo.Result.Status != w.status || repo.Result.Detail != w.detail) {
			t.Errorf("%s: result = %+v, want %+v", repo.Path, repo.Result, w)
		}
	}
	if changed := ChangedPaths(got); !slices.Equal(changed, []string{"/updated"}) {
		t.Errorf("ChangedPaths() = %v", changed)
	}
}

// TestSyncAllIsBounded syncs more repositories than may be under way at once. It
// needs several to be under way to get on.
func TestSyncAllIsBounded(t *testing.T) {
	const limit = 16
	var running, peak atomic.Int64
	full := make(chan struct{})
	SyncAll(make([]string, 5*limit), nil, func(string) (*git.SyncResult, error) {
		now := running.Add(1)
		defer running.Add(-1)
		for old := peak.Load(); now > old && !peak.CompareAndSwap(old, now); old = peak.Load() {
		}
		if now == limit {
			select {
			case <-full:
			default:
				close(full)
			}
		}
		<-full
		return &git.SyncResult{Status: git.SyncStatusUnchanged}, nil
	})
	if peak.Load() != limit {
		t.Errorf("%d under way at once, want %d", peak.Load(), limit)
	}
}

func TestSyncHeld(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name         string
		result       *git.SyncResult
		err          error
		wantNotified bool
	}{
		{name: "synced", result: &git.SyncResult{Status: git.SyncStatusSynced}},
		{name: "changes in a stash", result: &git.SyncResult{Status: git.SyncStatusUnrestored, Detail: "in stash 5a5"}, wantNotified: true},
		{name: "error", err: boom},
		{name: "no result"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, locks, bus := t.TempDir(), repolock.New(), notification.NewEventBus()
			var notified []notification.Notification
			unsubscribe := bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) { notified = append(notified, e.Notification) })

			result, err := SyncHeld(t.Context(), locks, bus, syncstate.NewStoreWithDir(t.TempDir()), repo, func() (*git.SyncResult, error) {
				if _, err := locks.Acquire(t.Context(), repo); !errors.Is(err, repolock.ErrBusy) {
					t.Errorf("Acquire() during the sync = %v, want it held", err)
				}
				return tt.result, tt.err
			})
			unsubscribe()

			if result != tt.result || !errors.Is(err, tt.err) {
				t.Errorf("SyncHeld() = %+v, %v", result, err)
			}
			if (len(notified) == 1) != tt.wantNotified {
				t.Fatalf("notifications = %+v", notified)
			}
			if tt.wantNotified && (notified[0].Type != notification.EventRefreshUnrestored || !strings.Contains(notified[0].Detail, tt.result.Detail)) {
				t.Errorf("notification = %+v", notified[0])
			}
			if release, err := locks.Acquire(t.Context(), repo); err != nil {
				t.Errorf("still held after the sync: %v", err)
			} else {
				release()
			}
		})
	}
}

func TestSyncHeldOfABusyRepository(t *testing.T) {
	repo, locks := t.TempDir(), repolock.New()
	release, err := locks.Acquire(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	_, err = SyncHeld(t.Context(), locks, nil, syncstate.NewStoreWithDir(t.TempDir()), repo, func() (*git.SyncResult, error) {
		t.Error("synced a repository that someone else holds")
		return nil, nil
	})
	if !errors.Is(err, repolock.ErrBusy) {
		t.Errorf("SyncHeld() = %v, want ErrBusy", err)
	}
}

func TestSummarizeSyncs(t *testing.T) {
	of := func(status string) SyncedRepo {
		return SyncedRepo{Path: syncedPath, Result: &git.SyncResult{Status: status, Detail: "why"}}
	}
	tests := []struct {
		name   string
		synced []SyncedRepo
		want   Summary
	}{
		{name: "none"},
		{name: "synced", synced: []SyncedRepo{of(git.SyncStatusSynced)}, want: Summary{TotalUpdated: 1}},
		{name: "cleaned", synced: []SyncedRepo{of(git.SyncStatusCleaned)}, want: Summary{TotalUpdated: 1}},
		{name: "unchanged", synced: []SyncedRepo{of(git.SyncStatusUnchanged)}, want: Summary{TotalUpToDate: 1}},
		{name: "skipped", synced: []SyncedRepo{of(git.SyncStatusSkipped)}, want: Summary{TotalSkipped: 1}},
		{name: "failed", synced: []SyncedRepo{of(git.SyncStatusFailed)}, want: Summary{TotalErrors: 1}},
		{name: "unrestored", synced: []SyncedRepo{of(git.SyncStatusUnrestored)}, want: Summary{TotalErrors: 1}},
		{name: "not run", synced: []SyncedRepo{{Path: syncedPath, Err: errors.New("boom")}}, want: Summary{TotalErrors: 1}},
		{name: "two failed", synced: []SyncedRepo{of(git.SyncStatusFailed), of(git.SyncStatusFailed)}, want: Summary{TotalErrors: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SummarizeSyncs(tt.synced)
			if got.TotalUpdated != tt.want.TotalUpdated || got.TotalUpToDate != tt.want.TotalUpToDate ||
				got.TotalSkipped != tt.want.TotalSkipped || got.TotalErrors != tt.want.TotalErrors {
				t.Errorf("SummarizeSyncs() = %+v, want %+v", got, tt.want)
			}
			if got.TotalRepos != len(tt.synced) || len(got.Repos) != len(tt.synced) || got.FinishedAt.IsZero() {
				t.Errorf("SummarizeSyncs() = %+v, want %d repositories", got, len(tt.synced))
			}
			for _, repo := range got.Repos {
				if (repo.Error != "") != (tt.want.TotalErrors > 0) {
					t.Errorf("Error = %q with %d errors", repo.Error, tt.want.TotalErrors)
				}
			}
		})
	}
}

func TestSummarizeSyncsNamesTheDivergedBranch(t *testing.T) {
	tests := []struct {
		name         string
		result       *git.SyncResult
		wantName     string
		wantDiverged bool
	}{
		{
			name:         "diverged",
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
			branch := SummarizeSyncs([]SyncedRepo{{Path: syncedPath, Result: tt.result}}).Repos[0].Branches[0]
			if branch.Name != tt.wantName || branch.Diverged != tt.wantDiverged || branch.Status != StatusSkipped {
				t.Errorf("branch = %+v, want %q diverged=%v", branch, tt.wantName, tt.wantDiverged)
			}
		})
	}
}
