package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/daemon"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/scheduler"
	"udit.ca/arcanum/internal/server"
	"udit.ca/arcanum/internal/ui"
	"udit.ca/arcanum/internal/updater"
)

func startForegroundBackgroundWork(
	ctx context.Context,
	cfg *config.Config,
	srv *server.Server,
	sched *scheduler.Scheduler,
	logWriter io.Writer,
	runningAsService bool,
) <-chan struct{} {
	startForegroundAutoRefresh(ctx, cfg, sched, srv.IsAutoSyncExcluded, logWriter, srv.RepoPaths)
	updateDone := startUpdateLoop(ctx, cfg, srv, logWriter, runningAsService)
	startForegroundZellijReaper(ctx, cfg, srv, logWriter)
	srv.StartFamiliarWatcher(ctx)
	return updateDone
}

// startForegroundAutoRefresh schedules the periodic refresh. livePaths is the
// server's locked view of the tracked repositories, which a reload or a request
// may rewrite while the scheduler runs; without it cfg is read directly, which
// is only safe for a config nothing else writes.
func startForegroundAutoRefresh(ctx context.Context, cfg *config.Config, sched *scheduler.Scheduler, isExcluded func(id string) bool, logWriter io.Writer, livePaths ...func() []string) {
	if cfg.RefreshInterval > 0 {
		interval := time.Duration(cfg.RefreshInterval) * time.Minute
		sched.SetExcludeFunc(func(repoPath string) bool {
			return isExcluded(git.PathToID(repoPath))
		})
		sched.Start(ctx, interval, repoPathsSource(cfg, livePaths))
		_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
			ui.Dim.Render("Auto-refresh:"),
			ui.Success.Render(fmt.Sprintf("every %d minutes", cfg.RefreshInterval)))
		return
	}
	_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
		ui.Dim.Render("Auto-refresh:"),
		ui.Dim.Render("disabled (set refresh_interval > 0 to enable)"))
}

// repoPathsSource picks where the scheduler reads the repository list from.
func repoPathsSource(cfg *config.Config, livePaths []func() []string) func() []string {
	if len(livePaths) > 0 {
		return livePaths[0]
	}
	return cfg.RepoPaths
}

func startForegroundZellijReaper(ctx context.Context, cfg *config.Config, srv *server.Server, logWriter io.Writer) {
	reapInterval := time.Duration(cfg.ZellijReapIntervalMinutes) * time.Minute
	reapMinAge := time.Duration(cfg.ZellijReapMinAgeMinutes) * time.Minute
	// The completion channel is only of interest to a caller that waits for a
	// clean shutdown; the foreground server exits the process instead.
	_ = srv.StartZellijReaper(ctx, reapInterval, reapMinAge)
	if reapInterval > 0 {
		_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
			ui.Dim.Render("Zellij reaper:"),
			ui.Success.Render(fmt.Sprintf("every %s (min age %s)", reapInterval, reapMinAge)))
		return
	}
	_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
		ui.Dim.Render("Zellij reaper:"),
		ui.Dim.Render("disabled (set zellij_reap_interval_minutes > 0 to enable)"))
}

// updateCheckInterval is the time between automatic update checks.
const updateCheckInterval = 24 * time.Hour

// updateGracePeriod is how long to wait after notifying clients before restart.
const updateGracePeriod = 5 * time.Second

// startUpdateLoop launches a background goroutine that checks for updates
// on startup and then every 24 hours. Returns a channel that is closed when
// the loop exits.
func startUpdateLoop(ctx context.Context, cfg *config.Config, srv *server.Server, logWriter io.Writer, isService bool) <-chan struct{} {
	done := make(chan struct{})

	if !cfg.IsAutoUpdateEnabled() {
		_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
			ui.Dim.Render("Auto-update:"),
			ui.Dim.Render("disabled"))
		close(done)
		return done
	}

	_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
		ui.Dim.Render("Auto-update:"),
		ui.Success.Render("enabled (checks every 24h)"))

	go func() {
		defer close(done)
		runUpdateLoop(ctx, srv, logWriter, isService)
	}()

	return done
}

// runUpdateLoop performs the periodic update check. On successful update,
// it emits a notification and triggers a daemon restart.
func runUpdateLoop(ctx context.Context, srv *server.Server, logWriter io.Writer, isService bool) {
	// Initial check after a short delay (let the server finish starting).
	select {
	case <-ctx.Done():
		return
	case <-time.After(10 * time.Second):
	}

	if performUpdateCheck(ctx, srv, logWriter, isService) {
		return
	}

	ticker := time.NewTicker(updateCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if performUpdateCheck(ctx, srv, logWriter, isService) {
				return
			}
		}
	}
}

// performUpdateCheck runs a single update check. Returns true if an update
// was applied and the daemon should restart.
func performUpdateCheck(ctx context.Context, srv *server.Server, logWriter io.Writer, isService bool) bool {
	tag, err := updater.CheckAndUpdate(ctx, Version)
	if err == nil || !errors.Is(err, updater.ErrUpdateApplied) {
		return false
	}

	restartAfterUpdate(ctx, srv, logWriter, isService, tag)
	return true
}

// restartDaemonFn and updateGraceWait are test seams over the service restart
// and the wait that precedes it.
var (
	restartDaemonFn = daemon.Restart
	updateGraceWait = updateGracePeriod
)

// restartAfterUpdate tells connected clients that the binary was replaced with
// tag and, when running as the service, restarts it so the new binary is the
// one serving. Both the periodic check and the dashboard's update use it.
func restartAfterUpdate(ctx context.Context, srv *server.Server, logWriter io.Writer, isService bool, tag string) {
	_, _ = fmt.Fprintf(logWriter, "\n  %s Updated to %s — restarting...\n",
		ui.Success.Render("✓"), tag)

	// Emit system.update notification so connected WebSocket clients know.
	emitUpdateNotification(srv, tag)

	// Grace period: let WebSocket clients receive the notification.
	select {
	case <-ctx.Done():
	case <-time.After(updateGraceWait):
	}

	if isService {
		// Systemd will restart us automatically.
		_ = restartDaemonFn()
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
