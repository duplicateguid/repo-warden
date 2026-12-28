package notification

import (
	"testing"
	"time"
)

func TestPublishIfBus_NilBus(t *testing.T) {
	// Should not panic when bus is nil.
	PublishIfBus(nil, New(EventRefreshComplete, SeverityInfo, "test"))
}

func TestPublishIfBus_Delivers(t *testing.T) {
	bus := NewEventBus()
	received := make(chan Event, 1)

	unsub := bus.Subscribe(SubscribeFilter{}, func(e Event) {
		received <- e
	})
	defer unsub()

	n := New(EventRefreshComplete, SeverityInfo, "test title")
	PublishIfBus(bus, n)

	select {
	case e := <-received:
		if e.Notification.ID != n.ID {
			t.Errorf("received ID = %q, want %q", e.Notification.ID, n.ID)
		}
		if e.Notification.Title != "test title" {
			t.Errorf("received Title = %q, want %q", e.Notification.Title, "test title")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for event")
	}
}

func TestUnrestored(t *testing.T) {
	n := Unrestored("home-app", "app", "in stash 5a5")
	if n.Type != EventRefreshUnrestored || n.Severity != SeverityError || n.RepoID != "home-app" || n.Detail != "in stash 5a5" || n.Title != "Uncommitted changes of app are in a stash" {
		t.Errorf("Unrestored() = %+v", n)
	}
}
