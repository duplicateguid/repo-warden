package daemon

import (
	"os"
	"time"
)

// How long each step of the daemon's end may take. The steps follow each other,
// and systemd kills what is left after stopTimeout.
const (
	// DrainTimeout is for a sync that is under way to finish by itself.
	DrainTimeout = 30 * time.Second
	// StopTimeout is for what was stopped after that to end. A sync then still
	// takes back a rebase, and an AI agent has 10 seconds to stop its tools.
	StopTimeout = 30 * time.Second
	// CloseTimeout is for the server: open requests, terminals and files.
	CloseTimeout = 15 * time.Second

	exitMargin  = 15 * time.Second
	stopTimeout = DrainTimeout + StopTimeout + CloseTimeout + exitMargin
)

// restartRequestTimeout is for systemd to accept a restart, not to do it.
const restartRequestTimeout = 30 * time.Second

// RequestRestart asks systemd to restart the service and returns once it has
// accepted, for the service itself: Restart would wait for the end of the
// process that called it, which in turn waits for that call.
func RequestRestart() error {
	return runBounded(restartRequestTimeout, os.Stdout, os.Stderr,
		systemctlName, userScope, "--no-block", "restart", ServiceName)
}
