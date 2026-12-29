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

// TestSyncReportsUnrestoredChanges checks that a scheduled sync whose changes did
// not go back is neither counted as updated nor pruned, and is notified once.
func TestSyncReportsUnrestoredChanges(t *testing.T) {
	git.SetRunner(realRunner)
	t.Cleanup(func() { git.SetRunner(nil) })
	repo := newConflictingRepo(t)
	bus := notification.NewEventBus()
	events := make(chan notification.Notification, 10)
	defer bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) { events <- e.Notification })()
	s := New(nil, io.Discard)
	s.SetEventBus(bus)

	synced := s.syncAllRepos(t.Context(), []string{repo}, nil)
	summary := refresh.SummarizeSyncs(synced)
	s.emitRefreshEvents(bus, summary)

	if summary.TotalUpdated != 0 || summary.TotalErrors != 1 {
		t.Errorf("summary = %+v, want one error and nothing updated", summary)
	}
	// The update itself is done, so the repository has changed.
	if got := splitSynced(synced); len(got.OK) != 0 || !slices.Equal(got.Failed, []string{repo}) || !slices.Equal(got.Changed, []string{repo}) {
		t.Errorf("splitSynced() = %+v, want it changed, and kept from the prune", got)
	}
	unrestored, complete := <-events, <-events
	sha := runGit(t, repo, "rev-parse", "refs/stash")
	if unrestored.Type != notification.EventRefreshUnrestored || unrestored.RepoID != git.PathToID(repo) || !strings.Contains(unrestored.Detail, sha) {
		t.Errorf("notification = %+v, want it to name stash %s", unrestored, sha)
	}
	if complete.Type != notification.EventRefreshComplete || len(events) != 0 {
		t.Errorf("then %+v and %d more, want only the end of the run", complete, len(events))
	}
}
