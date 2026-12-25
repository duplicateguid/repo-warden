package daemon

import (
	"fmt"
	"os"
	"path/filepath"
)

// Legacy system-scope locations, kept so an existing install can be detected
// and migrated. Nothing writes to these any more.
const (
	legacySystemUnitPath = "/etc/systemd/system/arcanum.service"
	legacyLogrotatePath  = "/etc/logrotate.d/arcanum"
	legacyLogDir         = "/var/log/arcanum"
	legacyLogFile        = "/var/log/arcanum/arcanum.log"
)

// UnitPath returns the systemd user unit path for the given home directory.
// Systemd reads user units from $XDG_CONFIG_HOME/systemd/user, which defaults
// to ~/.config/systemd/user.
func UnitPath(home string) string {
	return filepath.Join(configHome(home), "systemd", "user", ServiceName+".service")
}

// LogDir returns the directory holding daemon logs. A user service cannot
// write to /var/log, so logs live under the XDG state directory, which is the
// spec's home for data that should persist between restarts but is not
// config.
func LogDir(home string) string {
	return filepath.Join(stateHome(home), "arcanum", "logs")
}

// LogFilePath returns the daemon log file path.
func LogFilePath(home string) string {
	return filepath.Join(LogDir(home), "arcanum.log")
}

// configHome resolves $XDG_CONFIG_HOME with the spec's ~/.config default.
func configHome(home string) string {
	return xdgDir("XDG_CONFIG_HOME", home, ".config")
}

// stateHome resolves $XDG_STATE_HOME with the spec's ~/.local/state default.
func stateHome(home string) string {
	return xdgDir("XDG_STATE_HOME", home, ".local", "state")
}

// xdgDir returns the absolute value of the named XDG variable, falling back to
// the given path under home. Relative values are ignored, as the spec requires.
func xdgDir(envVar, home string, fallback ...string) string {
	if v := getenvFn(envVar); filepath.IsAbs(v) {
		return v
	}
	return filepath.Join(append([]string{home}, fallback...)...)
}

// homeDir returns the user's home directory.
func homeDir() (string, error) {
	home, err := userHomeDir()
	if err != nil {
		return "", fmt.Errorf("determining home directory: %w", err)
	}
	return home, nil
}

// EnsureLogDir creates the daemon log directory. Unlike the old system-scope
// layout under /var/log, this needs no privileges.
func EnsureLogDir(home string) error {
	return mkdirAllFn(LogDir(home), 0o755)
}

// writeUserFile writes content to path, creating parent directories. Used for
// the unit file, which is plain user-owned config.
func writeUserFile(path, content string) error {
	if err := mkdirAllFn(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
	}
	return os.WriteFile(path, []byte(content), 0o644)
}
