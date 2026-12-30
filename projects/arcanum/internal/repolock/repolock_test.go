package repolock

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Run(m) }

// commonDirRunner answers what a lock asks of git. The repository of a path is
// its parent directory, so that two paths beside each other are two worktrees of
// one repository.
type commonDirRunner struct{}

func (commonDirRunner) Run(_ context.Context, repoPath string, _ ...string) (string, error) {
	return filepath.Join(filepath.Dir(repoPath), ".git"), nil
}

func fakeGit(t *testing.T) {
	t.Helper()
	git.SetRunner(commonDirRunner{})
	t.Cleanup(func() { git.SetRunner(nil) })
}

func acquire(t *testing.T, l *Locks, path string) func() {
	t.Helper()
	release, err := l.Acquire(t.Context(), path)
	if err != nil {
		t.Fatalf("Acquire(%s): %v", path, err)
	}
	return release
}

func TestAcquireRefusesAHeldCheckout(t *testing.T) {
	fakeGit(t)
	root := t.TempDir()
	checkout := filepath.Join(root, "repo")
	if err := os.Mkdir(checkout, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(checkout, alias); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		path string
	}{
		{name: "the same path", path: checkout},
		{name: "another spelling", path: checkout + "/."},
		{name: "a symlink to it", path: alias},
	}
	l := New()
	release := acquire(t, l, checkout)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := l.Acquire(t.Context(), tt.path); !errors.Is(err, ErrBusy) || got != nil {
				t.Errorf("Acquire() = %v, want ErrBusy", err)
			}
		})
	}
	release()
	// A second call must not free what someone else holds by now.
	again := acquire(t, l, alias)
	release()
	if _, err := l.Acquire(t.Context(), checkout); !errors.Is(err, ErrBusy) {
		t.Errorf("Acquire() after a repeated release = %v, want ErrBusy", err)
	}
	again()
}

func TestAcquireDoesNotWaitForOtherRepositories(t *testing.T) {
	fakeGit(t)
	l := New()
	defer acquire(t, l, "/one/repo")()
	defer acquire(t, l, "/two/repo")()
}

func TestAcquireWaitsForAnotherWorktree(t *testing.T) {
	fakeGit(t)
	synctest.Test(t, func(t *testing.T) {
		l := New()
		release := acquire(t, l, "/repo/main")
		got := make(chan func(), 1)
		go func() { got <- acquire(t, l, "/repo/linked") }()
		synctest.Wait()
		if len(got) != 0 {
			t.Fatal("the second worktree did not wait")
		}
		// The one that waits counts as held: no third sync joins the queue.
		if _, err := l.Acquire(t.Context(), "/repo/linked"); !errors.Is(err, ErrBusy) {
			t.Errorf("Acquire() of a waiting checkout = %v, want ErrBusy", err)
		}
		release()
		(<-got)()
	})
}

func TestAcquireStopsWaitingWhenTheContextEnds(t *testing.T) {
	fakeGit(t)
	synctest.Test(t, func(t *testing.T) {
		l := New()
		release := acquire(t, l, "/repo/main")
		ctx, cancel := context.WithCancel(t.Context())
		got := make(chan error, 1)
		go func() {
			_, err := l.Acquire(ctx, "/repo/linked")
			got <- err
		}()
		synctest.Wait()
		cancel()
		if err := <-got; !errors.Is(err, context.Canceled) {
			t.Errorf("Acquire() = %v, want the context's error", err)
		}
		release()
		acquire(t, l, "/repo/linked")()
	})
}

// endedRunner answers like git, which does not start under a context that has
// ended.
type endedRunner struct{ commonDirRunner }

func (r endedRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return r.commonDirRunner.Run(ctx, repoPath, args...)
}

func TestAcquireWithAnEndedContext(t *testing.T) {
	git.SetRunner(endedRunner{})
	t.Cleanup(func() { git.SetRunner(nil) })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	l := New()

	release, err := l.Acquire(ctx, "/repo/main")
	if err != nil {
		t.Fatalf("Acquire() of a free repository = %v, want it had", err)
	}
	defer release()
	// Its sibling still has to wait, and so gives up.
	if _, err := l.Acquire(ctx, "/repo/linked"); !errors.Is(err, context.Canceled) {
		t.Errorf("Acquire() of a sibling = %v, want the context's error", err)
	}
}

func isIdle(idle <-chan struct{}) bool {
	select {
	case <-idle:
		return true
	default:
		return false
	}
}

func TestCloseWithNothingHeld(t *testing.T) {
	fakeGit(t)
	l := New()
	acquire(t, l, "/repo/main")()
	if l.Closed() {
		t.Error("closed before Close")
	}
	if !isIdle(l.Close()) || !isIdle(l.Close()) {
		t.Error("Close() does not say that nothing is held")
	}
	if release, err := l.Acquire(t.Context(), "/repo/main"); !errors.Is(err, ErrClosed) || release != nil {
		t.Errorf("Acquire() after Close = %v, want ErrClosed", err)
	}
}

func TestCloseWaitsForTheHolderAndRefusesTheRest(t *testing.T) {
	fakeGit(t)
	synctest.Test(t, func(t *testing.T) {
		l := New()
		release := acquire(t, l, "/repo/main")
		waiting := make(chan error, 1)
		go func() {
			_, err := l.Acquire(t.Context(), "/repo/linked")
			waiting <- err
		}()
		synctest.Wait()

		idle := l.Close()
		if err := <-waiting; !errors.Is(err, ErrClosed) {
			t.Errorf("Acquire() of a sibling that waited = %v, want ErrClosed", err)
		}
		if _, err := l.Acquire(t.Context(), "/repo/main"); !errors.Is(err, ErrClosed) {
			t.Errorf("Acquire() of the held checkout = %v, want ErrClosed", err)
		}
		if isIdle(idle) {
			t.Fatal("idle while a checkout is held")
		}
		release()
		if !isIdle(idle) {
			t.Error("not idle after the last release")
		}
	})
}

// TestAcquireWorktree has one worktree held for a change made from the
// repository at /repo/main. It lies elsewhere, as one whose directory is gone
// cannot be asked for its repository.
func TestAcquireWorktree(t *testing.T) {
	fakeGit(t)
	const (
		repo = "/repo/main"
		tree = "/elsewhere/tree"
	)
	ended, end := context.WithCancel(t.Context())
	end()

	tests := []struct {
		name string
		path string
		want error
	}{
		{name: "the worktree is held", path: tree, want: ErrBusy},
		{name: "the repository it is changed from waits its turn", path: repo, want: context.Canceled},
		{name: "another checkout of that repository waits", path: "/repo/linked", want: context.Canceled},
		{name: "another repository does not", path: "/other/main"},
	}
	l := New()
	release, err := l.AcquireWorktree(t.Context(), repo, tree)
	if err != nil {
		t.Fatalf("AcquireWorktree(): %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := l.Acquire(ended, tt.path)
			if !errors.Is(err, tt.want) {
				t.Errorf("Acquire(%s) = %v, want %v", tt.path, err, tt.want)
			}
			if err == nil {
				got()
			}
		})
	}
	release()
	acquire(t, l, tree)()
	acquire(t, l, repo)()
}
