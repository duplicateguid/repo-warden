package scheduler

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
)

// ---------------------------------------------------------------------------
// mockRunner for scheduler tests
// ---------------------------------------------------------------------------

type mockRunner struct{}

func (mockRunner) Run(_ context.Context, repoPath string, args ...string) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	switch args[0] {
	case "rev-list":
		// One commit behind the upstream.
		return "0\t1", nil
	case "symbolic-ref":
		return "refs/remotes/origin/main", nil
	case "rev-parse":
		if len(args) > 1 && args[1] == "--abbrev-ref" {
			return "main", nil
		}
		if len(args) > 1 && args[1] == "--git-dir" {
			return "/nonexistent", nil
		}
		return "abc123", nil
	case "fetch":
		return "", nil
	case "merge":
		return "Already up to date.", nil
	default:
		return "", nil
	}
}

// installMockRunner sets the git package-level runner for the duration of a test.
func installMockRunner(t *testing.T) {
	t.Helper()
	git.SetRunner(mockRunner{})
	t.Cleanup(func() { git.SetRunner(nil) })
}

// syncWriter is a thread-safe wrapper around bytes.Buffer for tests
// that share a writer with a background goroutine.
type syncWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (w *syncWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func (w *syncWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// ---------------------------------------------------------------------------
// Scheduler tests
// ---------------------------------------------------------------------------

func TestScheduler_StartStop(t *testing.T) {
	s := New(mockRunner{}, nil)

	repos := func() []string { return []string{"/test"} }
	ctx := context.Background()

	s.Start(ctx, 100*time.Millisecond, repos)
	if !s.IsRunning() {
		t.Fatal("expected scheduler to be running")
	}

	s.Stop()
	time.Sleep(20 * time.Millisecond)
	if s.IsRunning() {
		t.Fatal("expected scheduler to be stopped")
	}
}

func TestScheduler_DisabledWithZeroInterval(t *testing.T) {
	s := New(mockRunner{}, nil)
	ctx := context.Background()

	s.Start(ctx, 0, func() []string { return []string{"/test"} })
	if s.IsRunning() {
		t.Fatal("expected scheduler to NOT run with zero interval")
	}
}

func TestScheduler_DoRefresh(t *testing.T) {
	installMockRunner(t)
	w := &syncWriter{}
	s := New(mockRunner{}, w)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	repos := func() []string { return []string{"/test"} }
	s.Start(ctx, 1*time.Hour, repos) // Long interval — won't tick naturally
	defer s.Stop()

	s.doRefresh(t.Context())

	if s.LastRefreshed().IsZero() {
		t.Fatal("expected LastRefreshed to be set after a refresh")
	}
	if s.LastResult() == nil {
		t.Fatal("expected LastResult to be set after a refresh")
	}
	if !strings.Contains(w.String(), "Auto-sync") {
		t.Errorf("expected log output, got: %s", w.String())
	}
}

func TestScheduler_PeriodicRefresh(t *testing.T) {
	installMockRunner(t)
	w := &syncWriter{}
	s := New(mockRunner{}, w)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	repos := func() []string { return []string{"/test"} }
	s.Start(ctx, 100*time.Millisecond, repos)
	defer s.Stop()

	time.Sleep(350 * time.Millisecond)

	result := s.LastResult()
	if result == nil {
		t.Fatal("expected at least one refresh to have completed")
	}
	if result.TotalRepos != 1 {
		t.Errorf("expected 1 repo, got %d", result.TotalRepos)
	}
}

func TestScheduler_ContextCancellation(t *testing.T) {
	s := New(mockRunner{}, nil)
	ctx, cancel := context.WithCancel(context.Background())

	s.Start(ctx, 100*time.Millisecond, func() []string { return []string{"/test"} })

	if !s.IsRunning() {
		t.Fatal("expected running")
	}

	cancel()
	time.Sleep(200 * time.Millisecond)

	if s.IsRunning() {
		t.Fatal("expected scheduler to stop after context cancellation")
	}
}

func TestScheduler_Interval(t *testing.T) {
	s := New(mockRunner{}, nil)
	ctx := context.Background()

	s.Start(ctx, 5*time.Minute, func() []string { return nil })
	defer s.Stop()

	if s.Interval() != 5*time.Minute {
		t.Errorf("expected 5m interval, got %v", s.Interval())
	}
}
