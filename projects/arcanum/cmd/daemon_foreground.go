package cmd

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/auth"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/daemon"
	"udit.ca/arcanum/internal/health"
	"udit.ca/arcanum/internal/hostsetup"
	"udit.ca/arcanum/internal/platform"
	arctls "udit.ca/arcanum/internal/tls"
	"udit.ca/arcanum/internal/ui"
)

// daemonForegroundCmd runs the web dashboard in the foreground. It is used
// both by the systemd service (`ExecStart … daemon foreground`) and for manual
// testing. When run interactively while the daemon is active, it stops the
// daemon, serves in the foreground, and restores the daemon on exit.
func daemonForegroundCmd(caps platform.Capabilities) *cobra.Command {
	var port int

	cmd := &cobra.Command{
		Use:   "foreground",
		Short: foregroundShort(caps),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDaemonForeground(commandContext(cmd), port)
		},
	}

	cmd.Flags().IntVarP(&port, "port", "p", 0, "Port to serve on (default: from config, or 8420)")
	return cmd
}

// foregroundShort mentions systemd only where a service runs this command.
func foregroundShort(caps platform.Capabilities) string {
	const short = "Run the web dashboard in the foreground"
	if caps.ServiceManagement {
		return short + " (manual testing / systemd)"
	}
	return short
}

type foregroundTLSConfig struct {
	enabled  bool
	certFile string
	keyFile  string
}

func runDaemonForeground(ctx context.Context, port int) error {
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
	openDashboard(platform.Current().OS, dashboardURL, runningAsService)

	err = serveForeground(ctx, foregroundServeConfig{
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
// running on a host where this user is not a sudoer at all. A platform without
// a bare URL has no such commands and gets one line saying so.
func setupForegroundHostname(tlsEnabled bool, logWriter io.Writer) hostsetup.Result {
	result := hostCheckFn(tlsEnabled)
	if result.Unsupported {
		_, _ = fmt.Fprintf(logWriter, twoColumnRowFormat,
			ui.Dim.Render(hostnameLabel),
			ui.Warning.Render(bareURLUnsupportedMessage))
		return result
	}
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
			"WARNING: listening on %s, not loopback — anyone who can reach this port can read the auth token and open a terminal as you.%s Set listen_address to 127.0.0.1 instead.", addr, cleartext)))
}

// openDashboard opens the dashboard in the browser, unless the server runs as
// a service, where nobody is there to see it.
func openDashboard(goos, dashboardURL string, runningAsService bool) {
	if runningAsService {
		return
	}
	openURL(goos, dashboardURL)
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
