package cmd

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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

	done := startUpdateLoop(context.Background(), cfg, &lifecycle{srv: &server.Server{}, logWriter: &log})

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

// updateSeams replaces the request for a restart, and the waits around it.
func updateSeams(t *testing.T, grace, restart time.Duration, request func() error) {
	t.Helper()
	savedRequest, savedGrace, savedRestart := requestRestartFn, updateGraceWait, restartWait
	t.Cleanup(func() { requestRestartFn, updateGraceWait, restartWait = savedRequest, savedGrace, savedRestart })
	requestRestartFn, updateGraceWait, restartWait = request, grace, restart
}

// newTestLifecycle is a daemon that serves nothing. The context it returns is
// the one that fail ends.
func newTestLifecycle(t *testing.T, isService bool) (context.Context, *lifecycle, *lockedLog) {
	t.Helper()
	isolateUserDirs(t)
	log := &lockedLog{}
	ctx, fail := context.WithCancelCause(t.Context())
	srv := newForegroundServer(&config.Config{}, "token-1234", log)
	t.Cleanup(srv.Close)
	return ctx, &lifecycle{
		srv: srv, logWriter: log, isService: isService,
		hurry: t.Context(), fail: fail,
	}, log
}

func TestRestartAfterUpdate(t *testing.T) {
	refused := errors.New("no bus")
	testCases := []struct {
		name         string
		isService    bool
		request      error
		stops        bool // whether the restart ends the daemon, as systemd's signal does
		wantRestarts int
		wantCause    error
	}{
		{name: "restarts the service", isService: true, stops: true, wantRestarts: 1, wantCause: context.Canceled},
		{name: "fails when the restart is refused", isService: true, request: refused, wantRestarts: 1, wantCause: refused},
		{name: "fails when the restart does not come", isService: true, wantRestarts: 1, wantCause: errNotRestarted},
		{name: "leaves a foreground run alone"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, life, log := newTestLifecycle(t, tc.isService)
			restarts := 0
			updateSeams(t, time.Millisecond, 50*time.Millisecond, func() error {
				restarts++
				if got := postSync(life.srv); got != http.StatusServiceUnavailable {
					t.Errorf("a change during the request for a restart was answered with %d: not drained", got)
				}
				if tc.stops {
					life.fail(nil)
				}
				return tc.request
			})
			events := make(chan notification.Event, 1)
			unsubscribe := life.srv.EventBus().Subscribe(notification.SubscribeFilter{EventTypes: []notification.EventType{notification.EventSystemUpdate}}, func(event notification.Event) {
				events <- event
			})
			defer unsubscribe()

			life.restartAfterUpdate(ctx, testUpdateVersion)

			if restarts != tc.wantRestarts {
				t.Fatalf("restarts = %d, want %d", restarts, tc.wantRestarts)
			}
			if cause := context.Cause(ctx); !errors.Is(cause, tc.wantCause) {
				t.Errorf("the daemon ended with %v, want %v", cause, tc.wantCause)
			}
			if !strings.Contains(log.String(), testUpdateVersion) {
				t.Fatalf("log = %q, want it to name %q", log.String(), testUpdateVersion)
			}
			select {
			case <-events:
			case <-time.After(time.Second):
				t.Fatal("expected a system.update notification")
			}
			// Drained, the server takes no more changes; otherwise it goes on.
			wantStatus := http.StatusAccepted
			if tc.isService {
				wantStatus = http.StatusServiceUnavailable
			}
			if got := postSync(life.srv); got != wantStatus {
				t.Errorf("a change was answered with %d, want %d", got, wantStatus)
			}
		})
	}
}

// postSync asks srv for a change that does nothing, and returns the status.
func postSync(srv *server.Server) int {
	req := httptest.NewRequest(http.MethodPost, "/api/post-sync", strings.NewReader("{}"))
	req.Host = "localhost"
	req.Header.Set("Authorization", "Bearer token-1234")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec.Code
}

// TestRestartAfterUpdateGivesWayToAStop stops the daemon before and during the
// drain: a restart would start again what the user stopped.
func TestRestartAfterUpdateGivesWayToAStop(t *testing.T) {
	tests := []struct {
		name  string
		grace time.Duration
		stop  func(life *lifecycle)
	}{
		{name: "while clients are told", grace: time.Hour, stop: func(life *lifecycle) { life.fail(nil) }},
		{name: "while draining", grace: time.Millisecond, stop: func(life *lifecycle) {
			life.drained.Do(func() { life.fail(nil) })
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, life, _ := newTestLifecycle(t, true)
			updateSeams(t, tt.grace, time.Hour, func() error {
				t.Error("asked for a restart")
				return nil
			})
			tt.stop(life)
			done := make(chan struct{})
			go func() {
				defer close(done)
				life.restartAfterUpdate(ctx, testUpdateVersion)
			}()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("restartAfterUpdate kept waiting after the daemon was stopped")
			}
		})
	}
}
