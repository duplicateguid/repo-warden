package cmd

import (
	"context"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/server"
)

const testUpdateVersion = "v1.2.3"

func TestUpdateStartLoopDisabled(t *testing.T) {
	t.Parallel()

	disabled := false
	cfg := &config.Config{AutoUpdate: &disabled}
	var log strings.Builder

	done := startUpdateLoop(context.Background(), cfg, &server.Server{}, &log, false)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("expected disabled auto-update loop to return a closed channel")
	}

	if !strings.Contains(log.String(), "disabled") {
		t.Fatalf("expected disabled log message, got %q", log.String())
	}
}

func TestUpdateEmitNotificationNilBus(t *testing.T) {
	t.Parallel()

	srv := &server.Server{}

	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("emitUpdateNotification panicked with nil bus: %v", recovered)
		}
	}()

	emitUpdateNotification(srv, testUpdateVersion)
}

func TestUpdateEmitNotificationPublishesSystemUpdate(t *testing.T) {
	t.Parallel()

	bus := notification.NewEventBus()
	srv := &server.Server{}
	srv.SetEventBus(bus)

	events := make(chan notification.Event, 1)
	unsubscribe := bus.Subscribe(notification.SubscribeFilter{EventTypes: []notification.EventType{notification.EventSystemUpdate}}, func(event notification.Event) {
		events <- event
	})
	defer unsubscribe()

	emitUpdateNotification(srv, testUpdateVersion)

	select {
	case event := <-events:
		if event.Notification.Type != notification.EventSystemUpdate {
			t.Fatalf("notification type = %q, want %q", event.Notification.Type, notification.EventSystemUpdate)
		}
	case <-time.After(time.Second):
		t.Fatal("expected system.update notification to be published")
	}
}
