package cmd

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/scheduler"
)

func boolPtr(b bool) *bool { return &b }

func TestSetupForegroundTLSDisabled(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{TLS: config.TLSConfig{Enabled: boolPtr(false)}}
	var log strings.Builder

	got := setupForegroundTLS(cfg, &log)

	if got.enabled {
		t.Fatalf("expected TLS disabled, got enabled=%v", got.enabled)
	}
	if got.certFile != "" || got.keyFile != "" {
		t.Fatalf("expected empty cert/key paths when disabled, got cert=%q key=%q", got.certFile, got.keyFile)
	}
}

func TestPrintForegroundStartup(t *testing.T) {
	t.Parallel()

	var log strings.Builder
	printForegroundStartup(&log, "https://arcanum", "0123456789abcdef")

	out := log.String()
	for _, want := range []string{"https://arcanum", "Dashboard", "Auth token", "01234567"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected startup output to contain %q, got %q", want, out)
		}
	}
}

func TestStopDaemonForForegroundRunningAsService(t *testing.T) {
	t.Parallel()

	var log strings.Builder
	// When running as a systemd service we must never stop the daemon.
	if stopDaemonForForeground(&log, true) {
		t.Fatal("expected false (no stop) when running as a service")
	}
	if log.String() != "" {
		t.Fatalf("expected no log output when running as a service, got %q", log.String())
	}
}

func TestRestoreDaemonAfterForegroundNotRunning(t *testing.T) {
	t.Parallel()

	var log strings.Builder
	// wasRunning=false must be a no-op (the daemon was not stopped by us).
	restoreDaemonAfterForeground(&log, false)
	if log.String() != "" {
		t.Fatalf("expected no log output when daemon was not running, got %q", log.String())
	}
}

func TestOpenDashboardAsServiceNoop(t *testing.T) {
	t.Parallel()

	// Running as a service must not attempt to spawn a browser.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("openDashboard panicked: %v", r)
		}
	}()
	openDashboard("https://arcanum", true)
}

func TestNewForegroundServer(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{}
	var log strings.Builder

	srv := newForegroundServer(cfg, "token-1234", &log)
	if srv == nil {
		t.Fatal("expected non-nil server")
	}
}

func TestStartForegroundAutoRefreshDisabled(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{RefreshInterval: 0}
	var log strings.Builder
	sched := scheduler.New(git.DefaultRunner(), &log)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startForegroundAutoRefresh(ctx, cfg, sched, func(string) bool { return false }, &log)

	if !strings.Contains(log.String(), "disabled") {
		t.Fatalf("expected auto-refresh disabled message, got %q", log.String())
	}
}

func TestStartForegroundZellijReaperDisabled(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{ZellijReapIntervalMinutes: 0}
	var log strings.Builder
	srv := newForegroundServer(&config.Config{}, "token-1234", &log)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startForegroundZellijReaper(ctx, cfg, srv, &log)

	if !strings.Contains(log.String(), "disabled") {
		t.Fatalf("expected zellij reaper disabled message, got %q", log.String())
	}
}

func TestRunForegroundHTTPServerCancelledContext(t *testing.T) {
	t.Parallel()

	var log strings.Builder
	sched := scheduler.New(git.DefaultRunner(), &log)

	updateDone := make(chan struct{})
	close(updateDone)

	httpServer := &http.Server{Addr: "127.0.0.1:0"}

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // pre-cancelled: the shutdown goroutine fires immediately.

	errCh := make(chan error, 1)
	go func() {
		errCh <- runForegroundHTTPServer(ctx, httpServer, sched, foregroundTLSConfig{enabled: false}, updateDone)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("expected nil on graceful shutdown, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runForegroundHTTPServer did not return after context cancellation")
	}
}

func TestStartForegroundBackgroundWorkAllDisabled(t *testing.T) {
	t.Parallel()

	disabled := false
	cfg := &config.Config{
		AutoUpdate:                &disabled,
		RefreshInterval:           0,
		ZellijReapIntervalMinutes: 0,
	}
	var log strings.Builder
	srv := newForegroundServer(&config.Config{}, "token-1234", &log)
	sched := scheduler.New(git.DefaultRunner(), &log)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	updateDone := startForegroundBackgroundWork(ctx, cfg, srv, sched, &log, false)

	// With auto-update disabled, the returned channel is already closed.
	select {
	case <-updateDone:
	case <-time.After(2 * time.Second):
		t.Fatal("expected closed updateDone channel when auto-update is disabled")
	}

	out := log.String()
	for _, want := range []string{"Auto-refresh", "Auto-update", "Zellij reaper"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected background-work log to contain %q, got %q", want, out)
		}
	}
}
