package config

import (
	"os"
	"path/filepath"
	"strings"
)

func defaultConfigPath() string {
	return filepath.Join(ConfigDir(), "config.yaml")
}

// ConfigDir returns the path to the arcanum configuration directory.
func ConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}

	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		configDir = filepath.Join(home, ".config")
	}
	return filepath.Join(configDir, "arcanum")
}

// RunesDir returns the path to the rune plugins directory.
func RunesDir() string {
	return filepath.Join(ConfigDir(), "runes")
}

// AspectsDir returns the path to the aspect plugins directory.
func AspectsDir() string {
	return filepath.Join(ConfigDir(), "aspects")
}

// TLSDir returns the path to the TLS certificate directory.
func TLSDir() string {
	return filepath.Join(ConfigDir(), "tls")
}

// JobsDir returns the path to the directory of background job records.
func JobsDir() string {
	return filepath.Join(ConfigDir(), "jobs")
}

// RunDir returns the path to the directory of the sockets of running processes.
// It is in the configuration directory, so that the daemon and its jobs, whose
// environments differ, find the same one.
func RunDir() string {
	return filepath.Join(ConfigDir(), "run")
}

// ExpandPath resolves a user-supplied filesystem path the way a shell would:
// a leading "~" becomes the home directory and the result is made absolute.
// Paths typed into the web UI never pass through a shell, so without this
// "~/Git" would be taken as a directory literally named "~".
func ExpandPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if path == "~" || strings.HasPrefix(path, "~"+string(filepath.Separator)) || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[1:])
		}
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}
