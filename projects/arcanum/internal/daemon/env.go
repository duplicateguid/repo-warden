package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// envSkipVars lists environment variables that should not be persisted
// into the daemon environment file because they are session-transient.
var envSkipVars = map[string]bool{
	"_":              true,
	"SHLVL":          true,
	"PWD":            true,
	"OLDPWD":         true,
	"TERM":           true,
	"COLUMNS":        true,
	"LINES":          true,
	"SSH_CLIENT":     true,
	"SSH_CONNECTION": true,
	"SSH_TTY":        true,
	"WINDOWID":       true,
	"INVOCATION_ID":  true,
	"MANAGERPID":     true,
	"JOURNAL_STREAM": true,
}

// EnvFilePath returns the path to the daemon environment file.
func EnvFilePath(home string) string {
	return filepath.Join(home, ".config", "arcanum", "daemon.env")
}

// CaptureEnv writes the current process environment to a file that
// the systemd service loads via EnvironmentFile=. Call this from the
// user's interactive shell (e.g., "arc daemon install") so that the
// full environment is captured.
func CaptureEnv(home string) (string, error) {
	envPath := EnvFilePath(home)
	dir := filepath.Dir(envPath)
	if err := mkdirAllFn(dir, 0o755); err != nil {
		return "", fmt.Errorf("creating env dir: %w", err)
	}

	var lines []string
	lines = append(lines, "# Captured by 'arc daemon install'. Re-run to refresh.")
	for _, e := range environFn() {
		k, v, ok := strings.Cut(e, "=")
		if !ok {
			continue
		}
		if shouldSkipEnvVar(k) {
			continue
		}
		if strings.ContainsAny(v, "\n\r") {
			continue
		}
		lines = append(lines, k+"="+quoteEnvValue(v))
	}

	content := strings.Join(lines, "\n") + "\n"
	if err := writeFileFn(envPath, []byte(content), 0o600); err != nil {
		return "", fmt.Errorf("writing env file: %w", err)
	}
	return envPath, nil
}

// shouldSkipEnvVar returns true for variables that are session-transient
// and should not be persisted to the daemon env file.
func shouldSkipEnvVar(key string) bool {
	if envSkipVars[key] {
		return true
	}
	if strings.HasPrefix(key, "BASH_FUNC_") {
		return true
	}
	return false
}

// quoteEnvValue wraps a value in double quotes for systemd EnvironmentFile
// format, escaping backslashes and double quotes (C-style).
func quoteEnvValue(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	return `"` + v + `"`
}

// Dependency injection points for testing.
var (
	environFn   = os.Environ
	mkdirAllFn  = os.MkdirAll
	writeFileFn = os.WriteFile
)
