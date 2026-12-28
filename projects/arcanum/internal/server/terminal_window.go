package server

import (
	"cmp"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/shellenv"
)

const (
	defaultTerminalEmulator = "ghostty"

	errTerminalNotFoundFmt = "terminal emulator %q not found in PATH"
	errTerminalFailedFmt   = "failed to open terminal: %w"

	cmdSystemdRun = "systemd-run"
	// envInvocationID is set by systemd in every process of a service.
	envInvocationID = "INVOCATION_ID"
	// flagNoExpand stops systemd-run from rewriting "$$" and "${NAME}" in the
	// arguments. systemd before 254 does not know it, and does not rewrite.
	flagNoExpand = "--expand-environment=no"
)

// terminalStartGrace is how long a terminal emulator is watched for a failure
// to start, such as having no display. One that is still running by then, or
// that handed the window to a running instance and exited cleanly, has opened.
var terminalStartGrace = 300 * time.Millisecond

// openTerminalWindow opens a window of the configured terminal emulator in dir
// and returns the emulator's name. The window runs argv, or the user's shell
// without one. dir and argv reach the emulator as arguments of their own, never
// as a shell string. dir must be absolute.
func (s *Server) openTerminalWindow(dir string, argv ...string) (terminal string, err error) {
	s.readConfig(func() { terminal = s.cfg.TerminalEmulator })
	terminal = cmp.Or(terminal, defaultTerminalEmulator)

	expandedPath := shellenv.ExpandedPath()
	path, err := lookPathFn(terminal, expandedPath)
	if err != nil {
		return "", fmt.Errorf(errTerminalNotFoundFmt, terminal)
	}
	args := []string{"--working-directory=" + dir}
	if len(argv) > 0 {
		args = append(append(args, "-e"), argv...)
	}
	name, args := outsideService(path, args, expandedPath)
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = shellenv.CommandEnv(expandedPath)
	if err := startWindow(cmd); err != nil {
		return "", fmt.Errorf(errTerminalFailedFmt, err)
	}
	return terminal, nil
}

// outsideService is the command line that starts path. A child of a systemd
// service stays in the service's cgroup, so stopping or restarting the service
// would kill the window and all that runs in it. There it is started in a scope
// of its own, which keeps its directory, environment and exit status. Without
// systemd-run it is started directly.
func outsideService(path string, args []string, expandedPath string) (string, []string) {
	if os.Getenv(envInvocationID) == "" {
		return path, args
	}
	systemdRun, err := lookPathFn(cmdSystemdRun, expandedPath)
	if err != nil {
		return path, args
	}
	wrapped := []string{"--user", "--scope", "--collect", "--quiet"}
	hasDollar := func(arg string) bool { return strings.Contains(arg, "$") }
	if slices.ContainsFunc(append([]string{path}, args...), hasDollar) {
		wrapped = append(wrapped, flagNoExpand)
	}
	return systemdRun, append(append(wrapped, "--", path), args...)
}

// startWindow starts cmd and reports a failure within terminalStartGrace.
func startWindow(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		return err
	case <-time.After(terminalStartGrace):
		return nil
	}
}

// handleRepoTerminal opens a terminal in a repository, or in the worktree of
// it that the request names.
func (s *Server) handleRepoTerminal(w http.ResponseWriter, r *http.Request) {
	repo := s.findRepoByID(chi.URLParam(r, "id"))
	if repo == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}
	// From here on repoPath is the directory to open: the repository, or a
	// worktree out of its own list.
	repoPath, status, msg := s.terminalDir(repo, r)
	if msg != "" {
		writeJSON(w, status, errorBody(msg))
		return
	}

	terminal, err := s.openTerminalWindow(repoPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, familiar.TerminalResponse{Method: familiar.MethodTerminal, Terminal: terminal})
}
