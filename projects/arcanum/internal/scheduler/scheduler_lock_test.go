package scheduler

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/refresh"
	"udit.ca/arcanum/internal/repolock"
)

func TestSyncAllReposLeavesABusyRepository(t *testing.T) {
	fake := &syncFakeRunner{}
	installSyncFakeRunner(t, fake)
	busy, free := t.TempDir(), t.TempDir()
	locks := repolock.New()
	release, err := locks.Acquire(t.Context(), busy)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	s := New(nil, io.Discard)
	s.SetLocks(locks)
	bus := notification.NewEventBus()
	events := make(chan notification.Notification, 10)
	unsubscribe := bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) { events <- e.Notification })

	synced := s.syncAllRepos(t.Context(), []string{busy, free}, nil)
	summary := refresh.SummarizeSyncs(synced)
	s.emitRefreshEvents(bus, summary)
	unsubscribe()

	if summary.TotalSkipped != 1 || summary.TotalUpdated != 1 || summary.TotalErrors != 0 {
		t.Errorf("summary = %+v, want one skipped and one updated", summary)
	}
	if got := summary.Repos[0].Branches[0]; got.Status != refresh.StatusSkipped || got.Detail != repolock.ErrBusy.Error() {
		t.Errorf("result of the busy repository = %+v", got)
	}
	if got := splitSynced(synced); !slices.Equal(got.OK, []string{free}) || len(got.Failed) != 0 {
		t.Errorf("splitSynced() = %+v, want the busy one nowhere", got)
	}
	// Skipped for being busy is not divergence.
	if complete := <-events; complete.Type != notification.EventRefreshComplete || len(events) != 0 {
		t.Errorf("published %+v and %d more, want only the end of the run", complete, len(events))
	}
}

// newWorktrees makes a repository with a remote, and linked worktrees that are
// each on a pushed task branch behind the remote's main.
func newWorktrees(t *testing.T, linked int) []string {
	t.Helper()
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		t.Setenv(name, value)
	}
	root := t.TempDir()
	origin, repo := filepath.Join(root, "origin.git"), filepath.Join(root, "repo")
	runGit(t, root, "init", "--bare", "-b", "main", origin)
	runGit(t, root, "clone", origin, repo)
	runGit(t, repo, "commit", "--allow-empty", "-m", "first")
	runGit(t, repo, "push", "origin", "HEAD:main")
	runGit(t, repo, "remote", "set-head", "origin", "main")
	paths := []string{repo}
	for i := range linked {
		name := fmt.Sprintf("task-%d", i)
		worktree := filepath.Join(root, name)
		runGit(t, repo, "worktree", "add", "-b", name, worktree)
		runGit(t, worktree, "commit", "--allow-empty", "-m", name)
		runGit(t, worktree, "push", "-u", "origin", name)
		paths = append(paths, worktree)
	}
	other := filepath.Join(root, "other")
	runGit(t, root, "clone", origin, other)
	runGit(t, other, "commit", "--allow-empty", "-m", "second")
	runGit(t, other, "push", "origin", "HEAD:main")
	return paths
}

// TestSyncAllReposOfWorktreesOfOneRepository syncs them as one run does, in
// parallel. Git fails a fetch when another writes the same ref at once.
func TestSyncAllReposOfWorktreesOfOneRepository(t *testing.T) {
	git.SetRunner(realRunner)
	t.Cleanup(func() { git.SetRunner(nil) })
	paths := newWorktrees(t, 3)

	summary := refresh.SummarizeSyncs(New(nil, io.Discard).syncAllRepos(t.Context(), paths, nil))

	if summary.TotalUpdated != len(paths) || summary.TotalErrors != 0 {
		t.Errorf("summary = %+v, want every worktree synced", summary)
	}
}
