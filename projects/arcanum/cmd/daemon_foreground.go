package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/auth"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/daemon"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/health"
	"udit.ca/arcanum/internal/hostsetup"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/scheduler"
	"udit.ca/arcanum/internal/server"
	arctls "udit.ca/arcanum/internal/tls"
	"udit.ca/arcanum/internal/ui"
	"udit.ca/arcanum/internal/updater"
)

// daemonForegroundCmd runs the web dashboard in the foreground. It is used
// both by the systemd service (`ExecStart … daemon foreground`) and for manual
// testing. When run interactively while the daemon is active, it stops the
// daemon, serves in the foreground, and restores the daemon on exit.
func daemonForegroundCmd() *cobra.Command {
	var port int

	cmd := &cobra.Command{
		Use:   "foreground",
		Short: "Run the web dashboard in the foreground (manual testing / systemd)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDaemonForeground(port)
		},
	}

	cmd.Flags().IntVarP(&port, "port", "p", 0, "Port to serve on (default: from config, or 8420)")
	return cmd
}

type foregroundTLSConfig struct {
	enabled  bool
	certFile string
	keyFile  string
}

func runDaemonForeground(port int) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf(config.ErrLoadFmt, err)
	}

	logCloser, logWriter := setupLogWriter()
	if logCloser != nil {
		defer func() { _ = logCloser.Close() }()
	}

	runningAsService := os.Getenv("INVOCATION_ID") != ""
	wasRunning := stopDaemonForForeground(logWriter, runningAsService)

	// The old daemon may have saved config while shutting down; reload so the
	// migration below writes the current file, not the copy read before the stop.
	cfg, err = config.Load()
	if err != nil {
		return fmt.Errorf(config.ErrLoadFmt, err)
	}
	port = foregroundPort(port, cfg)

	_, _ = fmt.Fprintln(logWriter, ui.Banner())
	_, _ = fmt.Fprintln(logWriter)

	authToken, err := auth.GenerateToken()
	if err != nil {
		return fmt.Errorf("generating auth token: %w", err)
	}

	addr := foregroundListenAddress(cfg)
	tlsConfig := setupForegroundTLS(cfg, logWriter)
	hostResult := setupForegroundHostname(tlsConfig.enabled, logWriter)
	// Bind the optional low port before advertising a URL: if it is taken we
	// must not send the user to a bare URL that another service answers.
	bareListener, hostResult := bindPrivilegedListener(addr, port, hostResult, logWriter)
	urlHost := hostResult
	if !bareNameServed(cfg, tlsConfig.enabled) {
		urlHost.CanBindPrivileged = false
	}
	dashboardURL := foregroundDashboardURL(foregroundScheme(tlsConfig.enabled), addr, port, urlHost)
	printForegroundStartup(logWriter, dashboardURL, authToken)
	warnIfNetworkExposed(logWriter, addr, tlsConfig.enabled)
	openDashboard(dashboardURL, runningAsService)

	err = serveForeground(foregroundServeConfig{
		cfg:              cfg,
		addr:             addr,
		port:             port,
		authToken:        authToken,
		tls:              tlsConfig,
		logWriter:        logWriter,
		runningAsService: runningAsService,
		bareListener:     bareListener,
		hostsPinned:      hostResult.HostsEntryPresent && !isWSLFn(),
	})
	restoreDaemonAfterForeground(logWriter, wasRunning)
	return err
}

func foregroundPort(port int, cfg *config.Config) int {
	if port == 0 {
		return cfg.ServerPort
	}
	return port
}

func stopDaemonForForeground(logWriter io.Writer, runningAsService bool) bool {
	wasRunning := !runningAsService && daemon.IsActive()
	if !wasRunning {
		return false
	}
	_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
		ui.Dim.Render(serviceLabel),
		ui.Warning.Render("stopping daemon for foreground mode..."))
	if stopErr := daemon.Stop(); stopErr != nil {
		_, _ = fmt.Fprintf(logWriter, "  %s could not stop service: %v\n",
			ui.Warning.Render("⚠"), stopErr)
	}
	return true
}

func foregroundListenAddress(cfg *config.Config) string {
	if cfg.ListenAddress == "" {
		return "127.0.0.1"
	}
	return cfg.ListenAddress
}

func setupForegroundTLS(cfg *config.Config, logWriter io.Writer) foregroundTLSConfig {
	tlsConfig := foregroundTLSConfig{enabled: cfg.TLS.ResolveEnabled(isWSLFn())}
	if !tlsConfig.enabled {
		_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
			ui.Dim.Render("TLS:"),
			ui.Warning.Render(tlsDisabledReason(cfg)))
		return tlsConfig
	}
	certPaths, tlsErr := arctls.EnsureCerts(config.TLSDir())
	if tlsErr != nil {
		_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
			ui.Dim.Render("TLS:"),
			ui.Warning.Render(fmt.Sprintf("cert generation failed: %v", tlsErr)))
		tlsConfig.enabled = false
		return tlsConfig
	}
	tlsConfig.certFile = certPaths.ServerCert
	tlsConfig.keyFile = certPaths.ServerKey
	if cfg.TLS.CertFile != "" {
		tlsConfig.certFile = cfg.TLS.CertFile
	}
	if cfg.TLS.KeyFile != "" {
		tlsConfig.keyFile = cfg.TLS.KeyFile
	}
	_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
		ui.Dim.Render("TLS:"),
		ui.Success.Render("enabled"))
	return tlsConfig
}

// isWSLFn is a test seam over the WSL probe.
var isWSLFn = arctls.IsWSL

// tlsDisabledReason says why the dashboard is served over plain HTTP.
func tlsDisabledReason(cfg *config.Config) string {
	if cfg.TLS.Enabled != nil {
		return "disabled by config (tls.enabled: false) — serving plain HTTP"
	}
	return "disabled (default under WSL) — serving plain HTTP"
}

// bareNameServed reports whether the daemon answers the bare dashboard
// hostname, so that it is only advertised when it works. Under WSL the browser
// runs on Windows, where this machine's hosts file does not pin the name, so
// plain HTTP needs the origin to be listed.
func bareNameServed(cfg *config.Config, tlsEnabled bool) bool {
	return tlsEnabled || !isWSLFn() || auth.NamesDashboardHost(cfg.AllowedOrigins)
}

// setupForegroundHostname reports whether a bare arcanum URL will work and,
// when it will not, prints the one-time root commands that would fix it. It
// never runs sudo: the daemon is an unprivileged user service and may well be
// running on a host where this user is not a sudoer at all.
func setupForegroundHostname(tlsEnabled bool, logWriter io.Writer) hostsetup.Result {
	result := hostCheckFn(tlsEnabled)
	if result.Ready() {
		return result
	}
	_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
		ui.Dim.Render("Hostname setup:"),
		ui.Warning.Render(fmt.Sprintf("incomplete — serving on the configured port only")))
	for _, step := range result.ManualSteps {
		_, _ = fmt.Fprintf(logWriter, "      %s\n", ui.CyanText.Render(step))
	}
	return result
}

func foregroundScheme(tlsEnabled bool) string {
	if tlsEnabled {
		return "https"
	}
	return "http"
}

func foregroundDashboardURL(scheme, addr string, port int, host hostsetup.Result) string {
	if host.Ready() {
		return fmt.Sprintf("%s://arcanum", scheme)
	}
	return fmt.Sprintf("%s://%s:%d", scheme, addr, port)
}

func printForegroundStartup(logWriter io.Writer, dashboardURL, authToken string) {
	_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
		ui.Dim.Render("Dashboard →"),
		ui.CyanText.Bold(true).Render(dashboardURL))
	_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
		ui.Dim.Render("Auth token:"),
		ui.Dim.Render(authToken[:8]+"…"))
	_, _ = fmt.Fprintf(logWriter, bannerLineFormat, ui.Dim.Render("Press Ctrl+C to stop"))
}

// warnIfNetworkExposed tells the user that a non-loopback listen address hands
// the auth token, and with it a shell, to anyone who can reach the port.
func warnIfNetworkExposed(logWriter io.Writer, addr string, tlsEnabled bool) {
	if auth.IsLoopbackHost(addr) {
		return
	}
	cleartext := ""
	if !tlsEnabled {
		cleartext = " TLS is off, so the token travels unencrypted across the network."
	}
	_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
		ui.Dim.Render("Network:"),
		ui.Warning.Render(fmt.Sprintf(
			"WARNING: listening on %s, not loopback — anyone who can reach this port can read the auth token and open a terminal as you.%s Set listen_address to 127.0.0.1 and use an SSH tunnel instead.", addr, cleartext)))
}

func openDashboard(dashboardURL string, runningAsService bool) {
	if runningAsService {
		return
	}
	_ = exec.Command("xdg-open", dashboardURL).Start()
}

// foregroundServeConfig bundles the parameters serveForeground needs. They are
// grouped into a struct rather than passed positionally because the list had
// grown long enough that call sites became order-sensitive and unreadable.
type foregroundServeConfig struct {
	cfg              *config.Config
	addr             string
	port             int
	authToken        string
	tls              foregroundTLSConfig
	logWriter        io.Writer
	runningAsService bool
	bareListener     net.Listener
	hostsPinned      bool
}

func serveForeground(opts foregroundServeConfig) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := newForegroundServer(opts.cfg, opts.authToken, opts.logWriter,
		server.WithHostsPinned(opts.hostsPinned))
	sched := scheduler.New(git.DefaultRunner(), opts.logWriter)
	srv.SetScheduler(sched)
	srv.SetUpdateApplied(func(tag string) {
		restartAfterUpdate(ctx, srv, opts.logWriter, opts.runningAsService, tag)
	})
	updateDone := startForegroundBackgroundWork(
		ctx, opts.cfg, srv, sched, opts.logWriter, opts.runningAsService)

	httpServer := &http.Server{
		Addr:    fmt.Sprintf("%s:%d", opts.addr, opts.port),
		Handler: srv.Handler(),
	}
	defer srv.Close()
	startPrivilegedListener(httpServer, opts.bareListener, opts.tls)
	return runForegroundHTTPServer(ctx, httpServer, sched, opts.tls, updateDone)
}

// bindPrivilegedListener attempts the optional :80/:443 bind that makes a bare
// http(s)://arcanum URL work, when the kernel allows this unprivileged user to
// bind it. It runs before the dashboard URL is chosen so that a failed bind —
// typically the low port already being served by something else — downgrades
// the advertised URL to the configured high port instead of pointing the user
// at a dead or foreign service.
//
// Failures are non-fatal: the returned listener is nil, and the returned Result
// reports the bare URL as unavailable.
//
// When the configured port already *is* the privileged port there is nothing
// to pre-bind: the main server binds it, and binding it here too would take the
// address out from under it. The Result is returned unchanged so the bare URL
// is still advertised — it is served, just by the primary listener.
//
// A listen address that does not cover loopback disables the bare URL outright,
// whether or not the low port could be bound. The hosts entry resolves arcanum
// to 127.0.0.1, so a daemon listening only on a specific LAN address is simply
// not there, and advertising the bare URL would send the user to a closed port.
func bindPrivilegedListener(
	addr string,
	port int,
	host hostsetup.Result,
	logWriter io.Writer,
) (net.Listener, hostsetup.Result) {
	if !host.Ready() {
		return nil, host
	}
	if !health.ServesLoopback(addr) {
		_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
			ui.Dim.Render("Bare URL:"),
			ui.Warning.Render(fmt.Sprintf(
				"unavailable — arcanum resolves to 127.0.0.1 but the daemon listens on %s", addr)))
		host.CanBindPrivileged = false
		return nil, host
	}
	if port == host.PrivilegedPort {
		return nil, host
	}
	ln, err := listenFn("tcp", fmt.Sprintf("%s:%d", addr, host.PrivilegedPort))
	if err != nil {
		_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
			ui.Dim.Render("Bare URL:"),
			ui.Warning.Render(fmt.Sprintf("could not bind :%d (%v) — using the configured port",
				host.PrivilegedPort, err)))
		host.CanBindPrivileged = false
		return nil, host
	}
	return ln, host
}

// listenFn is a test seam over net.Listen so tests never bind a real
// privileged port.
var listenFn = net.Listen

// startPrivilegedListener additionally serves the already-bound low-port
// listener, so a bare http(s)://arcanum URL works without any port suffix. The
// configured high port keeps listening either way, so existing bookmarks and
// API clients are unaffected. A nil listener means the bare URL is unavailable
// and only the configured port is served.
func startPrivilegedListener(httpServer *http.Server, ln net.Listener, tlsConfig foregroundTLSConfig) {
	if ln == nil {
		return
	}
	go func() {
		if tlsConfig.enabled {
			_ = httpServer.ServeTLS(ln, tlsConfig.certFile, tlsConfig.keyFile)
			return
		}
		_ = httpServer.Serve(ln)
	}()
}

func newForegroundServer(cfg *config.Config, authToken string, logWriter io.Writer, extra ...server.ServerOption) *server.Server {
	opts := []server.ServerOption{
		server.WithAuthToken(authToken),
		server.WithAllowedOrigins(cfg.AllowedOrigins),
	}
	return server.New(cfg, logWriter, Version, append(opts, extra...)...)
}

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

func runForegroundHTTPServer(
	ctx context.Context,
	httpServer *http.Server,
	sched *scheduler.Scheduler,
	tlsConfig foregroundTLSConfig,
	updateDone <-chan struct{},
) error {
	go func() {
		<-ctx.Done()
		sched.Stop()
		<-updateDone
		// ctx is already cancelled here, so detach cancellation (keeping any
		// values) to let the server drain in-flight requests gracefully.
		_ = httpServer.Shutdown(context.WithoutCancel(ctx))
	}()

	var err error
	if tlsConfig.enabled {
		err = httpServer.ListenAndServeTLS(tlsConfig.certFile, tlsConfig.keyFile)
	} else {
		err = httpServer.ListenAndServe()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func restoreDaemonAfterForeground(logWriter io.Writer, wasRunning bool) {
	if !wasRunning {
		return
	}
	_, _ = fmt.Fprintf(logWriter, "\n  %s %s\n",
		ui.Dim.Render(serviceLabel),
		ui.Info.Render("restoring daemon..."))
	if startErr := daemon.Start(); startErr != nil {
		_, _ = fmt.Fprintf(logWriter, "  %s could not restart service: %v\n",
			ui.Warning.Render("⚠"), startErr)
		return
	}
	_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
		ui.Dim.Render(serviceLabel),
		ui.Success.Render("daemon restored"))
}

// setupLogWriter opens the daemon log and returns a writer that tees to both
// stdout and the file. The file writer rotates in-process, since the daemon
// now logs under the user's XDG state directory where logrotate does not
// reach. Falls back to stdout-only if the file cannot be opened.
func setupLogWriter() (io.Closer, io.Writer) {
	path := daemon.LogPath()
	w, err := daemon.NewRotatingWriter(path)
	if err != nil {
		if home, homeErr := os.UserHomeDir(); homeErr == nil {
			_ = daemon.EnsureLogDir(home)
			w, err = daemon.NewRotatingWriter(path)
		}
	}
	if err != nil {
		fmt.Printf("  %s Could not open log file %s: %v\n", ui.Warning.Render("⚠"), path, err)
		return nil, os.Stdout
	}

	return w, io.MultiWriter(os.Stdout, w)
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
	tag, err := updater.CheckAndUpdate(Version)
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
