// Package testenv keeps a test run away from the user's own files, agents,
// services and job queue.
//
// Arcanum resolves its configuration, state and cache from the home directory,
// which on a developer's machine is shared with the running daemon. Every test
// package therefore calls Run from its TestMain; TestEveryPackageIsIsolated
// fails for one that does not.
//
// Only tests may import it. Entry points: Run and Isolate.
package testenv

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	// realHomeEnv records the home directory the run started with. It is
	// inherited by helper processes, which keep the environment their parent
	// test gave them.
	realHomeEnv = "ARCANUM_TEST_REAL_HOME"
	homeEnv     = "HOME"
	profileEnv  = "USERPROFILE"
	pathEnv     = "PATH"
)

// xdgDirs maps each XDG base directory variable to its place under HOME.
var xdgDirs = map[string]string{
	"XDG_CONFIG_HOME": ".config",
	"XDG_STATE_HOME":  filepath.Join(".local", "state"),
	"XDG_CACHE_HOME":  ".cache",
	"XDG_DATA_HOME":   filepath.Join(".local", "share"),
}

// overrideEnv names variables that point at a user directory directly, or that
// would let a test reach the user's accounts.
var overrideEnv = []string{
	"GOLEM_CONFIG_DIR", "CLAUDE_CONFIG_DIR", "CODEX_HOME", "COPILOT_HOME", "GH_CONFIG_DIR",
	"GH_TOKEN", "GITHUB_TOKEN", "COPILOT_GITHUB_TOKEN", "APPDATA", "LOCALAPPDATA",
}

// blockedCommands are replaced by stand-ins that fail at once. A test that
// needs one to answer puts its own stand-in ahead of these.
var blockedCommands = []string{
	"gh", "copilot", "claude", "codex", "xdg-open", "open",
	"pueue", "pueued", "systemctl", "systemd-run",
}

// Run isolates the process, runs the package's tests and exits.
func Run(m *testing.M) {
	os.Exit(run(Isolate, m.Run))
}

// run returns the exit code of tests, which only start once isolated.
func run(isolate func() (func(), error), tests func() int) int {
	cleanup, err := isolate()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "test isolation: %v\n", err)
		return 1
	}
	defer cleanup()
	return tests()
}

// Isolate points HOME and the XDG directories at a new temporary directory and
// hides the commands that reach the user's accounts, desktop, services and job
// queue. The returned function removes the directory.
// It does nothing in a process started by an already isolated test.
func Isolate() (func(), error) {
	if os.Getenv(realHomeEnv) != "" {
		return func() {}, nil
	}
	realHome, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("finding the home directory: %w", err)
	}
	if err := pinGoDirs(); err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp("", "arcanum-test-home-")
	if err != nil {
		return nil, err
	}
	cleanup := func() { removeAll(root) }
	if err := redirect(root, realHome); err != nil {
		cleanup()
		return nil, err
	}
	return cleanup, nil
}

func redirect(root, realHome string) error {
	// ~/.local/bin is where the daemon's expanded PATH looks first.
	bin := filepath.Join(root, ".local", "bin")
	if err := writeStandIns(bin); err != nil {
		return err
	}
	env := map[string]string{
		realHomeEnv: realHome,
		homeEnv:     root,
		profileEnv:  root,
		pathEnv:     bin + string(os.PathListSeparator) + os.Getenv(pathEnv),
	}
	for name, dir := range xdgDirs {
		env[name] = filepath.Join(root, dir)
	}
	for _, name := range overrideEnv {
		if err := os.Unsetenv(name); err != nil {
			return err
		}
	}
	for name, value := range env {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	return nil
}

func writeStandIns(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range blockedCommands {
		script := "#!/bin/sh\necho '" + name + " is not available to tests' >&2\nexit 1\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil { //nolint:gosec // it has to be executable
			return err
		}
	}
	return nil
}

// pinGoDirs keeps the go tool, which some tests run, on the user's caches
// instead of filling a temporary home with them.
func pinGoDirs() error {
	if _, err := exec.LookPath("go"); err != nil {
		return nil
	}
	for _, name := range []string{"GOPATH", "GOCACHE", "GOMODCACHE"} {
		out, err := exec.Command("go", "env", name).Output() //nolint:gosec // fixed names
		if err != nil {
			return fmt.Errorf("go env %s: %w", name, err)
		}
		if err := os.Setenv(name, strings.TrimSpace(string(out))); err != nil {
			return err
		}
	}
	return nil
}

// removeAll deletes root, including read-only directories such as those of a
// module cache.
func removeAll(root string) {
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(path, 0o755) //nolint:gosec // our own temporary directory
		}
		return nil
	})
	_ = os.RemoveAll(root)
}
