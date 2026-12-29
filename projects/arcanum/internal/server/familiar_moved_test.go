package server

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/testenv/gitfixture"
)

// Only the repository a session is in is listed again, also when the session is
// in a worktree that nothing has listed yet.
func TestReposOf(t *testing.T) {
	first, second, untracked := gitfixture.Repo(t, 1), gitfixture.Repo(t, 0), gitfixture.Repo(t, 0)
	s := newFamServer(t, defaultGitService{}, &fakeSource{})
	s.cfg.Repos = []config.RepoEntry{{Path: first}, {Path: second}}
	paths := s.RepoPaths()
	s.loadMissingWorktrees(t.Context(), paths)

	linked := filepath.Join(filepath.Dir(first), "worktree-0")
	outside := filepath.Join(t.TempDir(), "new")
	gitfixture.Git(t, second, "worktree", "add", "--quiet", "--detach", outside)
	inside := filepath.Join(first, ".claude", "worktrees", "new")
	gitfixture.Git(t, first, "worktree", "add", "--quiet", "--detach", inside)
	nested := filepath.Join(first, "vendor", "untracked")
	gitfixture.Git(t, first, "init", "--quiet", nested)
	broken := filepath.Join(t.TempDir(), "broken")
	if err := os.MkdirAll(filepath.Join(broken, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		dir  string
		want []string
	}{
		{"main checkout", second, []string{second}},
		{"directory in a linked worktree", filepath.Join(linked, "src"), []string{first}},
		{"new worktree elsewhere", outside, []string{second}},
		{"new worktree inside its repository", inside, []string{first}},
		{"removed directory of a repository", filepath.Join(first, "gone", "deep"), []string{first}},
		{"untracked repository", untracked, nil},
		{"untracked repository inside a tracked one", nested, []string{first}},
		{"repository git cannot read", broken, nil},
		{"no repository", t.TempDir(), nil},
		{"unknown", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.reposOf(t.Context(), paths, tt.dir)
			slices.Sort(got)
			if got = slices.Compact(got); !slices.Equal(got, tt.want) {
				t.Errorf("reposOf = %v, want %v", got, tt.want)
			}
		})
	}
}

// The poll itself runs no git, and the directories are resolved once.
func TestRequestMoved(t *testing.T) {
	g := newFamGit()
	s := newFamServer(t, g, &fakeSource{})
	s.loadMissingWorktrees(t.Context(), s.RepoPaths())
	before := g.listings()

	s.requestMoved([]string{famTree, famOutside})
	s.requestMoved([]string{famTree})
	if g.listings() != before || len(s.takeRequested()) != 0 {
		t.Error("requestMoved did the work of the background goroutine")
	}
	dirs := s.takeMoved()
	if !slices.Equal(dirs, []string{famTree, famOutside}) {
		t.Errorf("moved = %v", dirs)
	}
	if again := s.takeMoved(); len(again) != 0 {
		t.Errorf("moved a second time: %v", again)
	}
	s.markReposOf(t.Context(), dirs)
	if got := s.takeRequested(); !slices.Equal(got, []string{famRepo}) {
		t.Errorf("requested %v", got)
	}
}

func TestSessionStartListsOneRepository(t *testing.T) {
	const otherRepo = "/srv/demo/other"
	source := &fakeSource{}
	g := newFamGit()
	listed := make(chan string, 16)
	g.listWorktrees = func(path string) ([]git.WorktreeInfo, error) {
		listed <- path
		return []git.WorktreeInfo{{Path: path, IsMain: true}}, nil
	}
	s := newFamServer(t, g, source)
	s.cfg.Repos = append(s.cfg.Repos, config.RepoEntry{Path: otherRepo})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.StartFamiliarWatcher(ctx)
	startup := []string{receive(t, listed), receive(t, listed)}
	slices.Sort(startup)
	if !slices.Equal(startup, []string{famRepo, otherRepo}) {
		t.Fatalf("listed %v at startup", startup)
	}
	watcher := s.familiars.watcher.Load()
	if err := watcher.Poll(); err != nil {
		t.Fatal(err)
	}

	// Were every repository listed, the first two would include famRepo.
	for _, id := range []string{"one", "two"} {
		source.set(famSession(id, otherRepo, familiar.StatusBusy))
		if err := watcher.Poll(); err != nil {
			t.Fatal(err)
		}
		if got := receive(t, listed); got != otherRepo {
			t.Errorf("session %s listed %s", id, got)
		}
	}
	s.Close()
	if len(listed) != 0 {
		t.Errorf("also listed %s", <-listed)
	}
}

// The listing after a move keeps what the pull request badges need to know of
// the remote, also for a host alias that no name can be read from.
func TestMovedListingKnowsTheRemote(t *testing.T) {
	repo := gitfixture.Repo(t, 0)
	gitfixture.Git(t, repo, "remote", "set-url", "origin", "git@github.com-work:example-org/fixture.git")
	s := newFamServer(t, defaultGitService{}, &fakeSource{})
	s.cfg.Repos = []config.RepoEntry{{Path: repo}}
	cache := s.familiars.cache
	cache.Store(repo, cache.Ticket(), familiar.RepoState{Worktrees: []git.WorktreeInfo{{Path: repo, IsMain: true}}})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.listRequestedWorktrees(ctx)
	}()
	s.requestMoved([]string{repo})
	deadline := time.Now().Add(famWait)
	state, _ := cache.Get(repo)
	for !state.IsGitHub && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		state, _ = cache.Get(repo)
	}
	cancel()
	<-done
	if !state.IsGitHub || len(state.Worktrees) != 1 || state.Worktrees[0].Head == "" {
		t.Errorf("state after the listing = %+v", state)
	}
}
