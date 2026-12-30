// Package daemon installs and controls the arcanum background service.
//
// The service is a systemd *user* unit (~/.config/systemd/user), not a system
// unit, so installing, starting, stopping and updating it never requires
// sudo. Lingering is enabled so the service still starts at boot and survives
// logout, which is the one behaviour a user unit does not get for free.
//
// Entry points: Install, Remove, Start, Stop and RequestRestart.
package daemon

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"text/template"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/health"
	"udit.ca/arcanum/internal/platform"
)

// ServiceName is the systemd unit name, without the .service suffix.
const ServiceName = "arcanum"

// The command that controls the user's service manager.
const (
	systemctlName = "systemctl"
	userScope     = "--user"
)

// How long a command to systemd or logind may take. They are variables only for
// tests.
var (
	// jobTimeout is for a command that sees a unit through a change, or that may
	// ask for a password. A stop or restart waits for the daemon to end, for
	// which systemd allows stopTimeout.
	jobTimeout = stopTimeout + 30*time.Second
	// queryTimeout is for a command that only asks a question.
	queryTimeout = 10 * time.Second
)

// Dependency injection points for testing.
var (
	userHomeDir   = os.UserHomeDir
	osExecutable  = os.Executable
	evalSymlinks  = filepath.EvalSymlinks
	getenvFn      = os.Getenv
	systemctlFn   = systemctlImpl
	lingerFn      = enableLingerImpl
	isActiveFn    = isActiveImpl
	healthyFn     = isServingImpl
	loadConfigFn  = config.Load
	healthProbeFn = health.ProbeLocal

	capabilitiesFn = platform.Current
)

// Install writes the systemd user unit, then enables and starts the service.
// It first migrates any legacy system-scope install so that running it on an
// existing machine is an upgrade rather than a second, competing service.
//
// The order matters: everything that can fail without consequence — resolving
// the binary, capturing the environment, writing and enabling the unit — is
// done *before* the legacy service is touched, and the legacy files are only
// deleted once the user service is confirmed up. A failure at any point
// therefore leaves a working service behind, either the new one or the old one.
func Install() (*MigrationResult, error) {
	home, err := homeDir()
	if err != nil {
		return nil, err
	}

	if err := stageUserService(home); err != nil {
		return nil, err
	}

	migration := migrateFromSystemService()
	if migration != nil && !migration.Stopped {
		// The staged unit is enabled but never started. Leaving it enabled
		// would let default.target start it at the next login while the legacy
		// system daemon is still running and enabled, so the two would fight
		// over the port — exactly what aborting here is meant to prevent.
		unstageUserService()
		return migration, ErrLegacyServiceRunning
	}
	// The log copy is attempted whether or not a legacy unit was found: the
	// host setup script removes the unit but deliberately leaves the old log
	// behind, so gating this on a migration result would skip it entirely. It
	// must happen before the new service starts, or the daemon creates the
	// destination first and the history is skipped forever after.
	if dest, logErr := migrateLegacyLogs(home); logErr == nil && migration != nil {
		migration.LogsCopiedTo = dest
	}

	if err := systemctlFn("start", ServiceName); err != nil {
		unstageUserService()
		restoreLegacyService(migration)
		return migration, fmt.Errorf("starting service: %w", err)
	}
	if !awaitServiceReady() {
		unstageUserService()
		restoreLegacyService(migration)
		return migration, ErrServiceNotReady
	}

	completeMigration(migration)
	return migration, nil
}

// unstageUserService undoes stageUserService's enable so that an install which
// could not finish leaves nothing behind that systemd might start later. The
// unit file itself is harmless once disabled — and is overwritten by the next
// attempt — so it is deliberately left in place. Best-effort: there is nothing
// useful a caller could do with a failure to undo a failure.
func unstageUserService() {
	_ = systemctlFn("disable", ServiceName)
	_ = systemctlFn("stop", ServiceName)
}

// ErrServiceNotReady is returned when the user service was started but never
// served a request. systemctl start returns as soon as the process is forked
// for a Type=simple unit, so a daemon that exits immediately — a port it cannot
// bind, a config it cannot read — would otherwise look like a successful
// install and take the legacy service down with it.
var ErrServiceNotReady = fmt.Errorf(
	"the arcanum user service started but never answered its health endpoint")

// awaitServiceReady reports whether the freshly started user service is serving.
// systemd calls a Type=simple unit active as soon as the process is forked, so
// the unit state only serves to fail fast. The verdict is the daemon's own answer
// on its health endpoint, which also proves that it is arcanum on that port.
func awaitServiceReady() bool {
	if !isActiveFn() {
		return false
	}
	return healthyFn()
}

// isServingImpl probes the daemon over the address it is configured to serve.
// A config that cannot be read is itself a reason the daemon would not be
// serving, so it counts as not ready.
func isServingImpl() bool {
	cfg, err := loadConfigFn()
	if err != nil {
		return false
	}
	return healthProbeFn(cfg)
}

// stageUserService writes the unit and enables it, but does not start it. Every
// step is either a no-op on failure or overwrites only user-scope state, so the
// legacy service keeps serving if any of them fails.
func stageUserService(home string) error {
	binaryPath, err := resolveBinaryPath()
	if err != nil {
		return err
	}

	if err := EnsureLogDir(home); err != nil {
		return fmt.Errorf("creating log directory: %w", err)
	}

	envPath, err := CaptureEnv(home)
	if err != nil {
		return fmt.Errorf("capturing environment: %w", err)
	}

	unit, err := renderTemplate(serviceTemplate, serviceData{
		BinaryPath: binaryPath,
		Home:       home,
		EnvFile:    envPath,

		StopSeconds: int(stopTimeout.Seconds()),
	})
	if err != nil {
		return fmt.Errorf("rendering service template: %w", err)
	}
	if err := writeUserFile(UnitPath(home), unit); err != nil {
		return fmt.Errorf("writing service file: %w", err)
	}

	if err := systemctlFn("daemon-reload"); err != nil {
		return fmt.Errorf("reloading systemd: %w", err)
	}
	if err := systemctlFn("enable", ServiceName); err != nil {
		return fmt.Errorf("enabling service: %w", err)
	}
	return nil
}

// resolveBinaryPath returns the absolute, symlink-free path of the running
// binary, which systemd needs for ExecStart.
func resolveBinaryPath() (string, error) {
	binaryPath, err := osExecutable()
	if err != nil {
		return "", fmt.Errorf("determining binary path: %w", err)
	}
	resolved, err := evalSymlinks(binaryPath)
	if err != nil {
		return "", fmt.Errorf("resolving binary path: %w", err)
	}
	return resolved, nil
}

// EnableLinger asks logind to keep the user's service manager running when no
// session is open, so the daemon starts at boot and survives logout. It
// returns false when logind refuses, which is not fatal: the service still
// works for the duration of a login session.
func EnableLinger() bool {
	return lingerFn() == nil
}

// Remove stops, disables, and deletes the user service.
func Remove() error {
	home, err := homeDir()
	if err != nil {
		return err
	}
	_ = systemctlFn("stop", ServiceName)
	_ = systemctlFn("disable", ServiceName)
	_ = os.Remove(UnitPath(home))
	_ = systemctlFn("daemon-reload")
	return nil
}

// Start starts the arcanum service.
func Start() error { return systemctlFn("start", ServiceName) }

// Stop stops the arcanum service.
func Stop() error { return systemctlFn("stop", ServiceName) }

// Restart restarts the arcanum service.
func Restart() error { return systemctlFn("restart", ServiceName) }

// IsActive reports whether the service is currently running. It is false, and
// systemctl is not run, on a platform without service management.
func IsActive() bool { return capabilitiesFn().ServiceManagement && isActiveFn() }

// LogPath returns the path to the daemon log file, falling back to the legacy
// system path when the home directory cannot be determined.
func LogPath() string {
	home, err := userHomeDir()
	if err != nil {
		return legacyLogFile
	}
	return LogFilePath(home)
}

// RefreshEnv captures the current user environment to the daemon env file.
// The service must be restarted for changes to take effect.
func RefreshEnv() (string, error) {
	home, err := homeDir()
	if err != nil {
		return "", err
	}
	return CaptureEnv(home)
}

// systemctlImpl runs systemctl in user scope. No sudo: the user's own service
// manager owns these units.
func systemctlImpl(args ...string) error {
	return runBounded(jobTimeout, os.Stdout, os.Stderr, systemctlName, append([]string{userScope}, args...)...)
}

// isActiveImpl counts no answer in time as not active.
func isActiveImpl() bool {
	return runBounded(queryTimeout, nil, nil, systemctlName, userScope, "is-active", "--quiet", ServiceName) == nil
}

func enableLingerImpl() error {
	return runBounded(jobTimeout, nil, nil, "loginctl", "enable-linger")
}

// runBounded runs a command for up to timeout. One that takes longer is asked to
// stop, and left behind if this process is not allowed to kill it, as with sudo.
// What systemd had already accepted from it still happens. The command stays in
// this process's session, so that it can ask for a password at the terminal, and
// sudo can look up there whether the user has authenticated.
func runBounded(timeout time.Duration, stdout, stderr io.Writer, name string, args ...string) error {
	ctx := context.Background()
	limited, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := boundedexec.Command(limited, name, args...).TerminateFirst()
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return boundedexec.StoppedAfter(ctx, timeout, cmd.RunOrAbandon())
}

func renderTemplate(tmpl string, data any) (string, error) {
	t, err := template.New("").Parse(tmpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
