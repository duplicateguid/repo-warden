package security

import (
	"strings"
	"sync"
	"testing"

	"udit.ca/arcanum/internal/notification"
)

func TestScanner_SetEventBus(t *testing.T) {
	store := tempSecurityStore(t)
	s := NewScanner(store, nil)
	bus := notification.NewEventBus()

	s.SetEventBus(bus)

	s.mu.Lock()
	got := s.eventBus
	s.mu.Unlock()

	if got != bus {
		t.Fatal("expected eventBus to be set")
	}
}

func TestScanner_EmitsScanCompleteEvent(t *testing.T) {
	store := tempSecurityStore(t)
	s := NewScanner(store, nil)
	bus := notification.NewEventBus()
	s.SetEventBus(bus)

	var received []notification.Event
	var mu sync.Mutex

	unsub := bus.Subscribe(notification.SubscribeFilter{
		EventTypes: []notification.EventType{notification.EventSecurityScanComplete},
	}, func(e notification.Event) {
		mu.Lock()
		received = append(received, e)
		mu.Unlock()
	})
	defer unsub()

	result := makeScanResult("test-repo", 5)
	result.RepoPath = "/home/user/test-repo"
	s.emitScanCompleteEvent(result)

	unsub() // returns once the handler has had every event

	mu.Lock()
	defer mu.Unlock()

	if len(received) != 1 {
		t.Fatalf("expected 1 scan.complete event, got %d", len(received))
	}
	e := received[0]
	if !strings.Contains(e.Notification.Title, "test-repo") {
		t.Errorf("expected title to contain repo name, got %q", e.Notification.Title)
	}
	if e.Notification.RepoID != "test-repo" {
		t.Errorf("expected repoID, got %q", e.Notification.RepoID)
	}
	if e.Notification.Metadata["total"] != "5" {
		t.Errorf("expected total=5, got %q", e.Notification.Metadata["total"])
	}
}

func TestScanner_ScanCompleteEventSeverity(t *testing.T) {
	tests := []struct {
		name    string
		vulns   int
		wantSev notification.Severity
	}{
		{"no vulns", 0, notification.SeverityInfo},
		{"has critical/high", 5, notification.SeverityWarning},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := tempSecurityStore(t)
			s := NewScanner(store, nil)
			bus := notification.NewEventBus()
			s.SetEventBus(bus)

			var received []notification.Event
			var mu sync.Mutex

			unsub := bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) {
				mu.Lock()
				received = append(received, e)
				mu.Unlock()
			})
			defer unsub()

			result := &ScanResult{
				RepoID:          "test-repo",
				RepoPath:        "/home/user/test-repo",
				Vulnerabilities: make([]Vulnerability, tc.vulns),
			}
			if tc.vulns > 0 {
				for i := range result.Vulnerabilities {
					result.Vulnerabilities[i] = Vulnerability{Severity: SeverityCritical}
				}
			}
			result.ComputeSummary()

			s.emitScanCompleteEvent(result)
			unsub() // returns once the handler has had every event

			mu.Lock()
			defer mu.Unlock()

			if len(received) == 0 {
				t.Fatal("expected event")
			}
			if received[0].Notification.Severity != tc.wantSev {
				t.Errorf("severity = %q, want %q", received[0].Notification.Severity, tc.wantSev)
			}
		})
	}
}

func TestScanner_EmitsScanFailedEvent(t *testing.T) {
	store := tempSecurityStore(t)
	s := NewScanner(store, nil)
	bus := notification.NewEventBus()
	s.SetEventBus(bus)

	var received []notification.Event
	var mu sync.Mutex

	unsub := bus.Subscribe(notification.SubscribeFilter{
		EventTypes: []notification.EventType{notification.EventSecurityScanFailed},
	}, func(e notification.Event) {
		mu.Lock()
		received = append(received, e)
		mu.Unlock()
	})
	defer unsub()

	s.emitScanFailedEvent("test-repo", "/home/user/test-repo", "scan cancelled")

	unsub() // returns once the handler has had every event

	mu.Lock()
	defer mu.Unlock()

	if len(received) != 1 {
		t.Fatalf("expected 1 scan.failed event, got %d", len(received))
	}
	e := received[0]
	if e.Notification.Severity != notification.SeverityError {
		t.Errorf("expected error severity, got %q", e.Notification.Severity)
	}
	if !strings.Contains(e.Notification.Title, "test-repo") {
		t.Errorf("expected title to contain repo name, got %q", e.Notification.Title)
	}
	if e.Notification.Detail != "scan cancelled" {
		t.Errorf("expected detail 'scan cancelled', got %q", e.Notification.Detail)
	}
	if e.Notification.RepoID != "test-repo" {
		t.Errorf("expected repoID, got %q", e.Notification.RepoID)
	}
}

func TestScanner_NilEventBusNoPanic(t *testing.T) {
	store := tempSecurityStore(t)
	s := NewScanner(store, nil)
	// No SetEventBus — eventBus is nil.

	result := makeScanResult("test-repo", 3)
	// Should not panic.
	s.emitScanCompleteEvent(result)
	s.emitScanFailedEvent("test-repo", "/path", "error")
}
