package cmd

import (
	"context"
	"fmt"
	"io"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/scheduler"
	"udit.ca/arcanum/internal/server"
	"udit.ca/arcanum/internal/ui"
)

// startForegroundBackgroundWork starts what the daemon does without being asked.
// All of it but the periodic refresh ends with ctx. The channel it returns is
// closed when the update loop has ended.
func startForegroundBackgroundWork(
	ctx context.Context,
	cfg *config.Config,
	sched *scheduler.Scheduler,
	life *lifecycle,
) <-chan struct{} {
	srv, logWriter := life.srv, life.logWriter
	startForegroundAutoRefresh(ctx, cfg, sched, srv.IsAutoSyncExcluded, logWriter, srv.RepoPaths)
	updateDone := startUpdateLoop(ctx, cfg, life)
	startForegroundZellijReaper(ctx, cfg, srv, logWriter)
	srv.StartFamiliarWatcher(ctx)
	// It ends when the server is stopped, and queues nothing once it drains.
	srv.StartDailyScan()
	return updateDone
}

// startForegroundAutoRefresh schedules the periodic refresh. The scheduler is
// started even when the refresh is off, so that the server can turn it on when
// refresh_interval changes (see server.Server.SetScheduler). livePaths is the
// server's locked view of the tracked repositories, which a reload or a request
// may rewrite while the scheduler runs; without it cfg is read directly, which
// is only safe for a config nothing else writes.
//
// The end of ctx does not end it, since that would stop a sync which is under
// way: the server stops the scheduler once that had its time (see
// server.Server.Drain).
func startForegroundAutoRefresh(ctx context.Context, cfg *config.Config, sched *scheduler.Scheduler, isExcluded func(id string) bool, logWriter io.Writer, livePaths ...func() []string) {
	sched.SetExcludeFunc(func(repoPath string) bool {
		return isExcluded(git.PathToID(repoPath))
	})
	sched.Start(context.WithoutCancel(ctx), cfg.RefreshEvery(), repoPathsSource(cfg, livePaths))
	if cfg.RefreshInterval > 0 {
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
	// The server waits for it when it is closed.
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
