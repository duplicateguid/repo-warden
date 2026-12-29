package scheduler

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/refresh"
	"udit.ca/arcanum/internal/syncstate"
)

// newConflictingRepo makes a repository on main in which the user changed the
// line that a new commit of its remote changes too.
func newConflictingRepo(t *testing.T) string {
	t.Helper()
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		t.Setenv(name, value)
	}
	root := t.TempDir()
	origin, repo := filepath.Join(root, "origin"), filepath.Join(root, "repo")
	write := func(dir, content string) {
		if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, root, "init", "-b", "main", origin)
	for _, version := range []string{"first\n", "second\n"} {
		write(origin, version)
		runGit(t, origin, "add", ".")
		runGit(t, origin, "commit", "-m", version)
		if version == "first\n" {
			runGit(t, root, "clone", origin, repo)
		}
	}
	write(repo, "mine\n")
	return repo
}

// TestScheduledSyncOfAnEditedFile checks that a scheduled sync that uncommitted
// changes block is neither counted as updated nor pruned, that it is notified once,
// and that the state ends with the next sync that succeeds.
func TestScheduledSyncOfAnEditedFile(t *testing.T) {
	git.SetRunner(realRunner)
	t.Cleanup(func() { git.SetRunner(nil) })
	repo := newConflictingRepo(t)
	id := git.PathToID(repo)
	bus := notification.NewEventBus()
	events := make(chan notification.Notification, 10)
	defer bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) { events <- e.Notification })()
	states := syncstate.NewStoreWithDir(t.TempDir())
	s := New(nil, io.Discard)
	s.SetEventBus(bus)
	s.SetSyncStates(states)

	for _, wantNotified := range []bool{true, false} {
		synced := s.syncAllRepos(t.Context(), []string{repo}, nil)
		summary := refresh.SummarizeSyncs(synced)
		s.emitRefreshEvents(bus, summary)

		if summary.TotalUpdated != 0 || summary.TotalErrors != 1 {
			t.Errorf("summary = %+v, want one error and nothing updated", summary)
		}
		if got := splitSynced(synced); len(got.OK) != 0 || !slices.Equal(got.Failed, []string{repo}) || len(got.Changed) != 0 {
			t.Errorf("splitSynced() = %+v, want it unchanged, and kept from the prune", got)
		}
		if wantNotified {
			if n := <-events; n.Type != notification.EventRefreshBlocked || n.RepoID != id || !strings.Contains(n.Detail, "file.txt") {
				t.Errorf("notification = %+v, want it to name the file", n)
			}
		}
		if n := <-events; n.Type != notification.EventRefreshComplete || len(events) != 0 {
			t.Errorf("then %+v and %d more, want only the end of the run", n, len(events))
		}
		if states.Get(id) == nil {
			t.Error("the repository is not recorded as blocked")
		}
	}

	runGit(t, repo, "checkout", "--", "file.txt")
	if got := refresh.SummarizeSyncs(s.syncAllRepos(t.Context(), []string{repo}, nil)); got.TotalUpdated != 1 {
		t.Errorf("summary = %+v, want it updated once the edit is gone", got)
	}
	if got := states.Get(id); got != nil {
		t.Errorf("record = %+v, want it gone", got)
	}
}
