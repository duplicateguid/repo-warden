package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/daemon"
	"udit.ca/arcanum/internal/health"
	"udit.ca/arcanum/internal/hostsetup"
	"udit.ca/arcanum/internal/platform"
	arctls "udit.ca/arcanum/internal/tls"
	"udit.ca/arcanum/internal/ui"
)

// Help text of `arc daemon`, which depends on whether the platform has the
// service commands.
const (
	daemonServiceShort = "Manage the arcanum background service"
	daemonServiceLong  = "Install, remove, start, stop, restart the arcanum systemd service, or view its logs."
	daemonOnlyShort    = "Run the arcanum server"
	daemonOnlyLong     = "Run the arcanum server in the foreground. " +
		"The service commands are not available on this platform."
)

// daemonCmd builds `arc daemon`. The service commands drive systemd, so they
// are registered only on a platform with service management.
func daemonCmd(caps platform.Capabilities) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "daemon",
		Short: daemonOnlyShort,
		Long:  daemonOnlyLong,
	}
	cmd.AddCommand(daemonForegroundCmd(caps))

	if caps.ServiceManagement {
		cmd.Short, cmd.Long = daemonServiceShort, daemonServiceLong
		cmd.AddCommand(daemonServiceCmds()...)
		return cmd
	}

	// A command that cannot run prints its help and succeeds whatever follows
	// it, so a script that calls a missing service command would carry on.
	cmd.Args = cobra.NoArgs
	cmd.RunE = func(c *cobra.Command, _ []string) error { return c.Help() }

	return cmd
}

// daemonServiceCmds are the commands that control the background service.
func daemonServiceCmds() []*cobra.Command {
	return []*cobra.Command{
		daemonInstallCmd(),
		daemonRemoveCmd(),
		daemonStartCmd(),
		daemonStopCmd(),
		daemonRestartCmd(),
		daemonRefreshEnvCmd(),
		daemonLogsCmd(),
	}
}

func daemonInstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Install and start the arcanum service",
		Long: `Install the arcanum systemd service, capturing the current shell's
environment so the daemon has access to all your env variables
(KUBECONFIG, DOCKER_HOST, custom paths, etc.).

Re-run this command to refresh the captured environment.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Set up TLS trust first, while we are interactive and can prompt
			// for sudo, so HTTPS "just works" in every browser with no
			// follow-up commands. Skipped when TLS is disabled (e.g. on WSL).
			setupTLSTrust()

			fmt.Printf("%s Installing arcanum service...\n", ui.Dim.Render("›"))
			// A failed migration is a user-actionable runtime condition, not
			// a usage error, so do not dump the command's help text over the
			// instructions we just printed.
			cmd.SilenceUsage = true
			migration, err := daemon.Install()
			reportMigration(migration)
			if err != nil {
				return fmt.Errorf("installing service: %w", err)
			}
			fmt.Printf("%s Service installed, enabled, and started.\n", ui.Success.Render("✓"))
			reportLinger()
			fmt.Printf(twoColumnRowFormat, ui.Dim.Render("Env captured →"), "~/.config/arcanum/daemon.env")
			fmt.Printf(twoColumnRowFormat, ui.Dim.Render("Logs →"), daemon.LogPath())
			fmt.Printf(twoColumnRowFormat, ui.Dim.Render("Status →"), "systemctl --user status arcanum")
			reportHostSetup()

			// Open the dashboard in the default browser.
			dashboardURL := daemonDashboardURL()
			fmt.Printf(twoColumnRowFormat, ui.Dim.Render("Dashboard →"), ui.CyanText.Bold(true).Render(dashboardURL))
			openURL(platform.Current().OS, dashboardURL)

			return nil
		},
	}
}

func daemonRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove",
		Short: "Stop and remove the arcanum service",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Printf("%s Removing arcanum service...\n", ui.Dim.Render("›"))
			if err := daemon.Remove(); err != nil {
				return fmt.Errorf("removing service: %w", err)
			}
			fmt.Printf("%s Service stopped and removed.\n", ui.Success.Render("✓"))
			return nil
		},
	}
}

func daemonStartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "Start the arcanum service",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := daemon.Start(); err != nil {
				return fmt.Errorf("starting service: %w", err)
			}
			fmt.Printf("%s Service started.\n", ui.Success.Render("✓"))
			return nil
		},
	}
}

func daemonStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the arcanum service",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := daemon.Stop(); err != nil {
				return fmt.Errorf("stopping service: %w", err)
			}
			fmt.Printf("%s Service stopped.\n", ui.Success.Render("✓"))
			return nil
		},
	}
}

func daemonRestartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restart",
		Short: "Restart the arcanum service",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := daemon.Restart(); err != nil {
				return fmt.Errorf("restarting service: %w", err)
			}
			fmt.Printf("%s Service restarted.\n", ui.Success.Render("✓"))
			return nil
		},
	}
}

func daemonRefreshEnvCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "refresh-env",
		Short: "Recapture the current shell environment for the daemon",
		Long: `Snapshots all environment variables from the current shell into the
daemon env file (~/.config/arcanum/daemon.env). Restart the service
afterwards for the changes to take effect.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := daemon.RefreshEnv()
			if err != nil {
				return fmt.Errorf("capturing environment: %w", err)
			}
			fmt.Printf("%s Environment captured to %s\n", ui.Success.Render("✓"), path)
			fmt.Printf("  %s run 'arc daemon restart' for changes to take effect\n", ui.Dim.Render("›"))
			return nil
		},
	}
}

func daemonLogsCmd() *cobra.Command {
	var follow bool
	var lines int

	cmd := &cobra.Command{
		Use:   "logs",
		Short: "View arcanum service logs",
		RunE: func(cmd *cobra.Command, args []string) error {
			logPath := daemon.LogPath()
			_, err := os.Stat(logPath)
			if os.IsNotExist(err) {
				return fmt.Errorf("log file not found: %s", logPath)
			}

			tailArgs := []string{"-n", strconv.Itoa(lines)}
			if follow {
				tailArgs = append(tailArgs, "-f")
			}
			tailArgs = append(tailArgs, logPath)

			tailCmd := exec.Command("tail", tailArgs...)
			tailCmd.Stdout = os.Stdout
			tailCmd.Stderr = os.Stderr
			tailCmd.Stdin = os.Stdin
			return tailCmd.Run()
		},
	}

	cmd.Flags().BoolVarP(&follow, "follow", "f", false, "Follow log output")
	cmd.Flags().IntVarP(&lines, "lines", "n", 50, "Number of lines to show")

	return cmd
}

// hostCheckFn is a test seam over hostsetup.Check, which probes real machine
// state (/etc/hosts and the kernel's privileged-port threshold).
var hostCheckFn = hostsetup.Check

// bareURLUnsupportedMessage is printed where the platform has no bare URL.
const bareURLUnsupportedMessage = "the bare URL is not available on this platform"

const hostnameLabel = "Hostname:"

const (
	// bareURLProbeBudget is how long the probe keeps retrying. systemd has
	// only just started the unit, so the first attempt can land before the
	// listener is up.
	bareURLProbeBudget = health.Budget
)

// probeArcanumFn is a test seam over the bare-URL health probe.
var probeArcanumFn = probeArcanum

// daemonDashboardURL returns the URL to advertise after the service starts.
//
// The bare arcanum URL is only used once this daemon has been confirmed to be
// the thing answering on the privileged port. hostsetup.Check alone is not
// enough: it proves the name resolves and that the kernel would let an
// unprivileged process bind :80/:443, not that this daemon won that bind. If
// another service already owns the port, the daemon quietly falls back to its
// configured port, and advertising the bare URL would send the user to that
// unrelated service. Anything short of a confirmed arcanum health response
// therefore falls back to the explicit host:port URL, which the daemon always
// serves.
func daemonDashboardURL() string {
	cfg, err := config.Load()
	if err != nil {
		return unloadedDashboardURL()
	}

	scheme := daemonScheme(cfg)
	fallback := fmt.Sprintf("%s://%s:%d", scheme, daemonDashboardHost(cfg), cfg.ServerPort)
	if !hostCheckFn(cfg.TLS.ResolveEnabled(arctls.IsWSL())).Ready() {
		return fallback
	}
	bare := fmt.Sprintf("%s://arcanum", scheme)
	if !probeArcanumFn(cfg, bare) {
		return fallback
	}
	return bare
}

// unloadedDashboardURL is the URL to advertise when the config cannot be read.
func unloadedDashboardURL() string {
	if hostCheckFn(true).Unsupported {
		return fmt.Sprintf("https://localhost:%d", config.DefaultServerPort)
	}
	return "https://arcanum"
}

// daemonDashboardHost maps the configured listen address onto a host usable in
// a URL.
func daemonDashboardHost(cfg *config.Config) string { return health.Host(cfg) }

// probeArcanum reports whether this daemon is what answers baseURL, by asking
// its unauthenticated health endpoint. It retries for a short budget because
// the unit has only just been started.
func probeArcanum(cfg *config.Config, baseURL string) bool { return health.Probe(cfg, baseURL) }

// setupTLSTrust runs the interactive TLS bootstrap (mkcert install + CA trust)
// when TLS is enabled, so the dashboard is served over HTTPS that every browser
// trusts. It is best-effort: failures are reported but do not block service
// installation.
func setupTLSTrust() {
	cfg, err := config.Load()
	if err != nil || !cfg.TLS.ResolveEnabled(arctls.IsWSL()) {
		if arctls.IsWSL() {
			fmt.Printf(twoColumnRowFormat, ui.Dim.Render("TLS:"),
				ui.Dim.Render("disabled on WSL (serving over HTTP)"))
		}
		return
	}

	fmt.Printf("%s Setting up trusted HTTPS certificates...\n", ui.Dim.Render("›"))
	res, bErr := arctls.Bootstrap(config.TLSDir())
	if bErr != nil {
		fmt.Printf(twoColumnRowFormat, ui.Warning.Render("⚠"),
			fmt.Sprintf("TLS setup failed: %v (the dashboard may show a browser warning)", bErr))
		return
	}
	printTLSBootstrapResult(res)
}

// printTLSBootstrapResult renders the outcome of the install-time TLS bootstrap.
func printTLSBootstrapResult(res *arctls.BootstrapResult) {
	if res == nil {
		return
	}
	if res.MkcertInstalled {
		fmt.Printf(twoColumnRowFormat, ui.Success.Render("✓"), "Installed mkcert")
	}
	if res.Trust != nil && res.Trust.LinuxTrusted {
		fmt.Printf(twoColumnRowFormat, ui.Success.Render("✓"),
			"CA installed into system and browser trust stores")
	}
	if !res.UsedMkcert {
		fmt.Printf(twoColumnRowFormat, ui.Warning.Render("⚠"),
			"mkcert unavailable — Firefox/Chromium may show a warning; run 'arc tls trust'")
	}
}

// reportMigration explains what happened to a pre-existing system-scope
// install, including any root commands the user must still run themselves.
func reportMigration(m *daemon.MigrationResult) {
	if m == nil {
		return
	}
	if m.Stopped {
		fmt.Printf(twoColumnRowFormat, ui.Dim.Render("Migration:"),
			ui.Success.Render("legacy system service stopped and disabled"))
	} else if m.LegacyRestored {
		fmt.Printf(twoColumnRowFormat, ui.Warning.Render("⚠"),
			ui.Warning.Render("the user service could not start; the legacy system service was restored"))
	} else {
		fmt.Printf(twoColumnRowFormat, ui.Warning.Render("⚠"),
			ui.Warning.Render("a system-wide arcanum service is installed but could not be removed automatically"))
	}
	if m.LogsCopiedTo != "" {
		fmt.Printf(twoColumnRowFormat, ui.Dim.Render("Logs migrated →"), m.LogsCopiedTo)
	}
	printManualSteps("Run these once, then re-run 'arc daemon install':", m.ManualSteps)
}

// reportLinger tells the user whether the service will survive logout.
func reportLinger() {
	if daemon.EnableLinger() {
		fmt.Printf(twoColumnRowFormat, ui.Dim.Render("Linger:"),
			ui.Success.Render("enabled (starts at boot, survives logout)"))
		return
	}
	fmt.Printf(twoColumnRowFormat, ui.Warning.Render("⚠"),
		ui.Warning.Render("could not enable lingering; the service will stop when you log out"))
	printManualSteps("Enable it with:", []string{"sudo loginctl enable-linger $USER"})
}

// reportHostSetup shows whether a bare http(s)://arcanum URL will work, and
// what one-time root commands are outstanding if not.
func reportHostSetup() {
	cfg, err := config.Load()
	if err != nil {
		return
	}
	result := hostCheckFn(cfg.TLS.ResolveEnabled(arctls.IsWSL()))
	if result.Unsupported {
		fmt.Printf(twoColumnRowFormat, ui.Dim.Render(hostnameLabel),
			ui.Warning.Render(bareURLUnsupportedMessage))
		return
	}
	if result.Ready() {
		fmt.Printf(twoColumnRowFormat, ui.Dim.Render(hostnameLabel),
			ui.Success.Render("arcanum resolves and :"+strconv.Itoa(result.PrivilegedPort)+" is bindable"))
		return
	}
	printManualSteps(
		fmt.Sprintf("To reach the dashboard at a bare %s://arcanum URL, run these once:",
			daemonScheme(cfg)),
		result.ManualSteps)
}

func daemonScheme(cfg *config.Config) string {
	if cfg.TLS.ResolveEnabled(arctls.IsWSL()) {
		return "https"
	}
	return "http"
}

// printManualSteps renders commands the user must run with root privileges.
func printManualSteps(intro string, steps []string) {
	if len(steps) == 0 {
		return
	}
	fmt.Printf("\n  %s %s\n", ui.Dim.Render("›"), intro)
	for _, step := range steps {
		fmt.Printf("      %s\n", ui.CyanText.Render(step))
	}
	fmt.Println()
}
