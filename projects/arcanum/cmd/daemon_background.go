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
