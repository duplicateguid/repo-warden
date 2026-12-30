package scheduler

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/refresh"
)

// ---------------------------------------------------------------------------
// Scheduler event bus tests
// ---------------------------------------------------------------------------

func TestScheduler_EmitsRefreshCompleteEvent(t *testing.T) {
	installMockRunner(t)
	bus := notification.NewEventBus()
	var received []notification.Event
	var mu sync.Mutex

	unsub := bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) {
		mu.Lock()
		received = append(received, e)
		mu.Unlock()
	})
	defer unsub()

	s := New(mockRunner{}, &syncWriter{})
	s.SetEventBus(bus)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	s.Start(ctx, 1*time.Hour, func() []string { return []string{"/test/repo"} })
	defer s.Stop()

	s.doRefresh(t.Context())
	time.Sleep(300 * time.Millisecond) // subscribers are delivered asynchronously

	mu.Lock()
	defer mu.Unlock()

	// Must have at least the refresh.complete event.
	found := false
	for _, e := range received {
		if e.Notification.Type == notification.EventRefreshComplete {
			found = true
			if e.Notification.Severity != notification.SeverityInfo {
				t.Errorf("expected info severity, got %q", e.Notification.Severity)
			}
			if !strings.Contains(e.Notification.Title, "Auto-") {
				t.Errorf("expected title to contain 'Auto-', got %q", e.Notification.Title)
			}
			if e.Notification.Metadata["totalRepos"] != "1" {
				t.Errorf("expected totalRepos=1, got %q", e.Notification.Metadata["totalRepos"])
			}
		}
	}
	if !found {
		t.Fatal("expected refresh.complete event to be emitted")
	}
}

func TestScheduler_EmitsRefreshErrorEvent(t *testing.T) {
	bus := notification.NewEventBus()
	var received []notification.Event
	var mu sync.Mutex

	unsub := bus.Subscribe(notification.SubscribeFilter{
		EventTypes: []notification.EventType{notification.EventRefreshError},
	}, func(e notification.Event) {
		mu.Lock()
		received = append(received, e)
		mu.Unlock()
	})
	defer unsub()

	// Test emitRefreshEvents directly with a summary that has errors.
	s := New(mockRunner{}, nil)
	s.SetEventBus(bus)

	summary := &refresh.Summary{
		Repos: []refresh.RepoResult{
			{
				Path:  "/repos/failing-repo",
				Error: "fetch failed: network error",
			},
		},
		TotalRepos:  1,
		TotalErrors: 1,
	}

	s.mu.RLock()
	eb := s.eventBus
	s.mu.RUnlock()
	s.emitRefreshEvents(eb, summary)

	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if len(received) == 0 {
		t.Fatal("expected refresh.error event to be emitted")
	}
	e := received[0]
	if e.Notification.Severity != notification.SeverityError {
		t.Errorf("expected error severity, got %q", e.Notification.Severity)
	}
	if !strings.Contains(e.Notification.Title, "failing-repo") {
		t.Errorf("expected title to contain repo name, got %q", e.Notification.Title)
	}
	if e.Notification.Detail != "fetch failed: network error" {
		t.Errorf("expected detail to contain error, got %q", e.Notification.Detail)
	}
	if e.Notification.RepoID != git.PathToID("/repos/failing-repo") {
		t.Errorf("expected repoID, got %q", e.Notification.RepoID)
	}
}

func TestScheduler_EmitsRefreshDivergedEvent(t *testing.T) {
	bus := notification.NewEventBus()
	var received []notification.Event
	var mu sync.Mutex

	unsub := bus.Subscribe(notification.SubscribeFilter{
		EventTypes: []notification.EventType{notification.EventRefreshDiverged},
	}, func(e notification.Event) {
		mu.Lock()
		received = append(received, e)
		mu.Unlock()
	})
	defer unsub()

	s := New(mockRunner{}, nil)
	s.SetEventBus(bus)

	summary := &refresh.Summary{
		Repos: []refresh.RepoResult{
			{
				Path: "/repos/my-repo",
				Branches: []refresh.BranchResult{
					{Name: "feature-a", Status: refresh.StatusUpdated},
					{Name: "feature-b", Status: refresh.StatusSkipped, Diverged: true, DivergedFrom: "origin/main"},
					{Name: "feature-c", Status: refresh.StatusSkipped},
				},
			},
		},
		TotalRepos:   1,
		TotalSkipped: 2,
	}

	s.mu.RLock()
	eb := s.eventBus
	s.mu.RUnlock()
	s.emitRefreshEvents(eb, summary)

	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if len(received) != 1 {
		t.Fatalf("expected 1 diverged event, got %d", len(received))
	}
	e := received[0]
	if e.Notification.Severity != notification.SeverityWarning {
		t.Errorf("expected warning severity, got %q", e.Notification.Severity)
	}
	if want := "Branch feature-b diverged from origin/main in my-repo"; e.Notification.Title != want {
		t.Errorf("title = %q, want %q", e.Notification.Title, want)
	}
	if e.Notification.Metadata["branch"] != "feature-b" {
		t.Errorf("expected branch metadata, got %q", e.Notification.Metadata["branch"])
	}
	if want := git.PathToID("/repos/my-repo"); e.Notification.RepoID != want {
		t.Errorf("RepoID = %q, want %q", e.Notification.RepoID, want)
	}
}

func TestScheduler_NilEventBusNoPanic(t *testing.T) {
	installMockRunner(t)
	s := New(mockRunner{}, &syncWriter{})
	// No SetEventBus — eventBus is nil.

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	s.Start(ctx, 1*time.Hour, func() []string { return []string{"/test/repo"} })
	defer s.Stop()

	s.doRefresh(t.Context())

	if s.LastResult() == nil {
		t.Fatal("expected refresh to have completed")
	}
}

func TestScheduler_EmitRefreshEventsNilSummary(t *testing.T) {
	bus := notification.NewEventBus()
	s := New(mockRunner{}, nil)
	// Should not panic with nil summary.
	s.emitRefreshEvents(bus, nil)
}

func TestEmitRepoEventsNamesTheUpstreamByDefault(t *testing.T) {
	bus := notification.NewEventBus()
	titles := make(chan string, 1)
	defer bus.Subscribe(notification.SubscribeFilter{
		EventTypes: []notification.EventType{notification.EventRefreshDiverged},
	}, func(e notification.Event) { titles <- e.Notification.Title })()

	New(mockRunner{}, nil).emitRepoEvents(bus, &refresh.RepoResult{
		Path:     "/repos/my-repo",
		Branches: []refresh.BranchResult{{Name: "main", Status: refresh.StatusSkipped, Diverged: true}},
	})

	select {
	case got := <-titles:
		if want := "Branch main diverged from upstream in my-repo"; got != want {
			t.Errorf("title = %q, want %q", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no diverged event")
	}
}
