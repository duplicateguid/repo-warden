package cmd

import (
	"context"
	"io"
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

func TestRestartAfterUpdate(t *testing.T) {
	originalRestart, originalWait := restartDaemonFn, updateGraceWait
	t.Cleanup(func() { restartDaemonFn, updateGraceWait = originalRestart, originalWait })
	updateGraceWait = time.Millisecond

	testCases := []struct {
		name         string
		isService    bool
		wantRestarts int
	}{
		{name: "restarts the service", isService: true, wantRestarts: 1},
		{name: "leaves a foreground run alone", isService: false, wantRestarts: 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			restarts := 0
			restartDaemonFn = func() error {
				restarts++
				return nil
			}

			bus := notification.NewEventBus()
			srv := &server.Server{}
			srv.SetEventBus(bus)
			events := make(chan notification.Event, 1)
			unsubscribe := bus.Subscribe(notification.SubscribeFilter{EventTypes: []notification.EventType{notification.EventSystemUpdate}}, func(event notification.Event) {
				events <- event
			})
			defer unsubscribe()

			var log strings.Builder
			restartAfterUpdate(context.Background(), srv, &log, tc.isService, testUpdateVersion)

			if restarts != tc.wantRestarts {
				t.Fatalf("restarts = %d, want %d", restarts, tc.wantRestarts)
			}
			if !strings.Contains(log.String(), testUpdateVersion) {
				t.Fatalf("log = %q, want it to name %q", log.String(), testUpdateVersion)
			}
			select {
			case <-events:
			case <-time.After(time.Second):
				t.Fatal("expected a system.update notification")
			}
		})
	}
}

func TestRestartAfterUpdateStopsWaitingWhenCancelled(t *testing.T) {
	originalRestart, originalWait := restartDaemonFn, updateGraceWait
	t.Cleanup(func() { restartDaemonFn, updateGraceWait = originalRestart, originalWait })
	updateGraceWait = time.Hour
	restartDaemonFn = func() error { return nil }

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		restartAfterUpdate(ctx, &server.Server{}, io.Discard, false, testUpdateVersion)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("restartAfterUpdate kept waiting after the context was cancelled")
	}
}
