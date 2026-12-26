package server

import (
	"cmp"
	"fmt"
	"os/exec"
	"time"
)

const (
	defaultTerminalEmulator = "ghostty"

	errTerminalNotFoundFmt = "terminal emulator %q not found in PATH"
	errTerminalFailedFmt   = "failed to open terminal: %w"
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

	expandedPath := buildExpandedPath()
	path, err := lookPathFn(terminal, expandedPath)
	if err != nil {
		return "", fmt.Errorf(errTerminalNotFoundFmt, terminal)
	}
	args := []string{"--working-directory=" + dir}
	if len(argv) > 0 {
		args = append(append(args, "-e"), argv...)
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = dir
	cmd.Env = buildCmdEnv(expandedPath)
	if err := startWindow(cmd); err != nil {
		return "", fmt.Errorf(errTerminalFailedFmt, err)
	}
	return terminal, nil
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
