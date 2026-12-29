package cmd

import (
	"context"
	"errors"
	"fmt"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/daemon"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/server"
	"udit.ca/arcanum/internal/ui"
	"udit.ca/arcanum/internal/updater"
)

// updateCheckInterval is the time between automatic update checks.
const updateCheckInterval = 24 * time.Hour

// updateGracePeriod is how long to wait after notifying clients before restart.
const updateGracePeriod = 5 * time.Second

// startUpdateLoop launches a background goroutine that checks for updates
// on startup and then every 24 hours, unless automatic updates are off or the
// daemon cannot update itself on this platform. Returns a channel that is closed
// when the loop exits, or already closed if there is none.
func startUpdateLoop(ctx context.Context, cfg *config.Config, life *lifecycle) <-chan struct{} {
	logWriter := life.logWriter
	done := make(chan struct{})

	label := ui.Dim.Render("Auto-update:")

	if off := autoUpdateOffReason(cfg, life.capabilities); off != "" {
		_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat, label, ui.Dim.Render(off))
		close(done)
		return done
	}

	_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
		label,
		ui.Success.Render("enabled (checks every 24h)"))

	go func() {
		defer close(done)
		runUpdateLoop(ctx, life)
	}()

	return done
}

// autoUpdateOffReason says why the daemon does not update itself, or returns ""
// if it does.
func autoUpdateOffReason(cfg *config.Config, capabilities platform.Capabilities) string {
	if !capabilities.InAppUpdate {
		return "not available on this operating system (run `arc update`)"
	}
	if !cfg.IsAutoUpdateEnabled() {
		return "disabled"
	}
	return ""
}

// runUpdateLoop performs the periodic update check. On successful update,
// it emits a notification and triggers a daemon restart.
func runUpdateLoop(ctx context.Context, life *lifecycle) {
	// Initial check after a short delay (let the server finish starting).
	select {
	case <-ctx.Done():
		return
	case <-time.After(10 * time.Second):
	}

	if performUpdateCheck(ctx, life) {
		return
	}

	ticker := time.NewTicker(updateCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if performUpdateCheck(ctx, life) {
				return
			}
		}
	}
}

// performUpdateCheck runs a single update check. Returns true if an update
// was applied and the daemon should restart.
func performUpdateCheck(ctx context.Context, life *lifecycle) bool {
	tag, err := updater.CheckAndUpdate(ctx, Version)
	if err == nil || !errors.Is(err, updater.ErrUpdateApplied) {
		return false
	}

	life.restartAfterUpdate(ctx, tag)
	return true
}

// Test seams over the request to restart the service, the wait before it, and
// the wait for it to happen.
var (
	requestRestartFn = daemon.RequestRestart
	updateGraceWait  = updateGracePeriod
	restartWait      = time.Minute
)

// errNotRestarted ends a daemon that systemd did not restart when asked.
var errNotRestarted = errors.New("the service was not restarted after an update")

// restartAfterUpdate tells connected clients that the binary was replaced with
// tag and, when running as the service, has it restarted so the new binary is the
// one serving. Both the periodic check and the dashboard's update use it. ctx
// ends when the daemon is stopping anyway.
//
// The daemon is drained first, because a service that was installed by an older
// version is stopped with a signal to its git processes too. It cannot go on
// after that, so if the restart does not come it fails, on which systemd starts
// it again.
func (l *lifecycle) restartAfterUpdate(ctx context.Context, tag string) {
	_, _ = fmt.Fprintf(l.logWriter, "\n  %s Updated to %s — restarting...\n",
		ui.Success.Render("✓"), tag)

	// Emit system.update notification so connected WebSocket clients know.
	emitUpdateNotification(l.srv, tag)
	if !l.isService {
		return
	}

	// Grace period: let WebSocket clients receive the notification.
	if endsWithin(ctx, updateGraceWait) {
		return
	}
	l.drain()
	if ctx.Err() != nil {
		return // stopped meanwhile, perhaps not to be started again
	}
	if err := requestRestartFn(); err != nil {
		l.fail(fmt.Errorf("%w: %w", errNotRestarted, err))
		return
	}
	if !endsWithin(ctx, restartWait) {
		l.fail(errNotRestarted)
	}
}

// endsWithin waits for ctx to end, for no longer than wait, and reports whether
// it did.
func endsWithin(ctx context.Context, wait time.Duration) bool {
	select {
	case <-ctx.Done():
		return true
	case <-time.After(wait):
		return false
	}
}

// emitUpdateNotification publishes a system.update event to the notification bus.
func emitUpdateNotification(srv *server.Server, newVersion string) {
	bus := srv.EventBus()
	if bus == nil {
		return
	}
	n := notification.New(
		notification.EventSystemUpdate,
		notification.SeverityInfo,
		fmt.Sprintf("Arcanum updated to %s", newVersion),
		notification.WithDetail("The server will restart shortly. Refresh your browser to load the new version."),
	)
	notification.PublishIfBus(bus, n)
}
