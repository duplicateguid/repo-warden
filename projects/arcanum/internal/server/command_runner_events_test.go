package server

import (
	"testing"
	"time"

	"udit.ca/arcanum/internal/notification"
)

func TestTruncateCommand(t *testing.T) {
	tests := []struct {
		name    string
		command string
		maxLen  int
		want    string
	}{
		{"short command", "git status", 50, "git status"},
		{"exact length", "12345", 5, "12345"},
		{"long command", "gol validate security --all --format=json --output=sarif", 50, "gol validate security --all --format=json --output…"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := truncateCommand(tc.command, tc.maxLen)
			if got != tc.want {
				t.Errorf("truncateCommand(%q, %d) = %q, want %q", tc.command, tc.maxLen, got, tc.want)
			}
		})
	}
}

func TestEmitCommandCompleteEvent_Info(t *testing.T) {
	bus := notification.NewEventBus()
	received := make(chan notification.Event, 1)

	unsub := bus.Subscribe(notification.SubscribeFilter{
		EventTypes: []notification.EventType{notification.EventCommandComplete},
	}, func(e notification.Event) {
		received <- e
	})
	defer unsub()

	s := &Server{eventBus: bus}
	s.emitCommandCompleteEvent("gol build", "my-repo", 0, 45*time.Second)

	select {
	case e := <-received:
		if e.Notification.Severity != notification.SeverityInfo {
			t.Errorf("expected info severity, got %q", e.Notification.Severity)
		}
		if e.Notification.Metadata["exitCode"] != "0" {
			t.Errorf("expected exitCode=0, got %q", e.Notification.Metadata["exitCode"])
		}
		if e.Notification.RepoID != "my-repo" {
			t.Errorf("expected repoID, got %q", e.Notification.RepoID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for event")
	}
}

func TestEmitCommandCompleteEvent_Error(t *testing.T) {
	bus := notification.NewEventBus()
	received := make(chan notification.Event, 1)

	unsub := bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) {
		received <- e
	})
	defer unsub()

	s := &Server{eventBus: bus}
	s.emitCommandCompleteEvent("gol build", "my-repo", 1, 60*time.Second)

	select {
	case e := <-received:
		if e.Notification.Severity != notification.SeverityError {
			t.Errorf("expected error severity for non-zero exit, got %q", e.Notification.Severity)
		}
		if e.Notification.Metadata["exitCode"] != "1" {
			t.Errorf("expected exitCode=1, got %q", e.Notification.Metadata["exitCode"])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for event")
	}
}

func TestEmitCommandCompleteEvent_NilBusNoPanic(t *testing.T) {
	s := &Server{} // eventBus is nil
	// Should not panic.
	s.emitCommandCompleteEvent("gol build", "my-repo", 0, 45*time.Second)
}

func TestLongCommandThreshold(t *testing.T) {
	if longCommandThreshold != 30*time.Second {
		t.Errorf("expected threshold 30s, got %v", longCommandThreshold)
	}
}
