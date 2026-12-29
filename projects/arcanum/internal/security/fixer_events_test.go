package security

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"udit.ca/arcanum/internal/notification"
)

func TestFixer_SetEventBus(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	bus := notification.NewEventBus()

	f.SetEventBus(bus)

	f.mu.Lock()
	got := f.eventBus
	f.mu.Unlock()

	if got != bus {
		t.Fatal("expected eventBus to be set")
	}
}

func TestFixer_EmitsFixCompleteEvent(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	bus := notification.NewEventBus()
	f.SetEventBus(bus)

	var received []notification.Event
	var mu sync.Mutex

	unsub := bus.Subscribe(notification.SubscribeFilter{
		EventTypes: []notification.EventType{notification.EventSecurityFixComplete},
	}, func(e notification.Event) {
		mu.Lock()
		received = append(received, e)
		mu.Unlock()
	})
	defer unsub()

	job := &FixJob{
		status: FixDone,
		prURL:  "https://github.com/user/repo/pull/42",
	}
	f.emitFixCompleteEvent(job, "my-repo")

	unsub() // returns once the handler has had every event

	mu.Lock()
	defer mu.Unlock()

	if len(received) != 1 {
		t.Fatalf("expected 1 fix.complete event, got %d", len(received))
	}
	e := received[0]
	if e.Notification.Severity != notification.SeveritySuccess {
		t.Errorf("expected success severity, got %q", e.Notification.Severity)
	}
	if !strings.Contains(e.Notification.Title, "my-repo") {
		t.Errorf("expected title to contain repo name, got %q", e.Notification.Title)
	}
	if e.Notification.Metadata["prUrl"] != "https://github.com/user/repo/pull/42" {
		t.Errorf("expected prUrl metadata, got %q", e.Notification.Metadata["prUrl"])
	}
	if e.Notification.RepoID != "my-repo" {
		t.Errorf("expected repoID, got %q", e.Notification.RepoID)
	}
}

func TestFixer_EmitsFixCompleteEventNoPR(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	bus := notification.NewEventBus()
	f.SetEventBus(bus)

	var received []notification.Event
	var mu sync.Mutex

	unsub := bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) {
		mu.Lock()
		received = append(received, e)
		mu.Unlock()
	})
	defer unsub()

	job := &FixJob{status: FixDone, prURL: ""}
	f.emitFixCompleteEvent(job, "my-repo")

	unsub() // returns once the handler has had every event

	mu.Lock()
	defer mu.Unlock()

	if len(received) == 0 {
		t.Fatal("expected event")
	}
	// prUrl should not be in metadata when empty.
	if _, ok := received[0].Notification.Metadata["prUrl"]; ok {
		t.Error("expected no prUrl metadata when PR URL is empty")
	}
}

func TestFixer_EmitsFixFailedEvent(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	bus := notification.NewEventBus()
	f.SetEventBus(bus)

	var received []notification.Event
	var mu sync.Mutex

	unsub := bus.Subscribe(notification.SubscribeFilter{
		EventTypes: []notification.EventType{notification.EventSecurityFixFailed},
	}, func(e notification.Event) {
		mu.Lock()
		received = append(received, e)
		mu.Unlock()
	})
	defer unsub()

	f.emitFixFailedEvent("my-repo", "copilot crashed")

	unsub() // returns once the handler has had every event

	mu.Lock()
	defer mu.Unlock()

	if len(received) != 1 {
		t.Fatalf("expected 1 fix.failed event, got %d", len(received))
	}
	e := received[0]
	if e.Notification.Severity != notification.SeverityError {
		t.Errorf("expected error severity, got %q", e.Notification.Severity)
	}
	if e.Notification.Detail != "copilot crashed" {
		t.Errorf("expected detail, got %q", e.Notification.Detail)
	}
	if e.Notification.RepoID != "my-repo" {
		t.Errorf("expected repoID, got %q", e.Notification.RepoID)
	}
}

func TestFixer_NilEventBusNoPanic(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	// No SetEventBus — eventBus is nil.

	job := &FixJob{status: FixDone, prURL: "https://example.com"}
	// Should not panic.
	f.emitFixCompleteEvent(job, "my-repo")
	f.emitFixFailedEvent("my-repo", "error")
}

func TestFixer_FailJobEmitsEvent(t *testing.T) {
	store := tempSecurityStore(t)
	scanner := NewScanner(store, nil)
	f := NewFixer(scanner, store, nil)
	bus := notification.NewEventBus()
	f.SetEventBus(bus)

	var received []notification.Event
	var mu sync.Mutex

	unsub := bus.Subscribe(notification.SubscribeFilter{
		EventTypes: []notification.EventType{notification.EventSecurityFixFailed},
	}, func(e notification.Event) {
		mu.Lock()
		received = append(received, e)
		mu.Unlock()
	})
	defer unsub()

	job := &FixJob{status: FixFixing, step: 3, output: []string{}}
	f.failJob(job, "my-repo", 3, fmt.Errorf("worktree creation failed"))

	unsub() // returns once the handler has had every event

	mu.Lock()
	defer mu.Unlock()

	if len(received) != 1 {
		t.Fatalf("expected 1 fix.failed event, got %d", len(received))
	}
	if received[0].Notification.Detail != "worktree creation failed" {
		t.Errorf("unexpected detail: %q", received[0].Notification.Detail)
	}

	// Verify job state was also updated.
	if job.GetStatus() != FixFailed {
		t.Errorf("expected job status FixFailed, got %q", job.GetStatus())
	}
}
