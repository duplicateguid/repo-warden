package cmd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"udit.ca/arcanum/internal/background"
	"udit.ca/arcanum/internal/daemon"
	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/server"
)

// lifecycle takes a running daemon to its end. A signal and a restart after an
// update go the same way, and either can come while the other is under way:
//
//  1. drain: no more changes are taken, the rebase agents are stopped and their
//     rebases rolled back, a sync under way may finish, and what still runs after
//     that is stopped and waited for.
//  2. shutdown: the listeners, open requests and the server are closed.
//
// For an update, systemd is asked for the restart between the two, and its
// signal then starts the second.
type lifecycle struct {
	srv       *server.Server
	logWriter io.Writer
	isService bool
	// capabilities decides whether the daemon may update itself.
	capabilities platform.Capabilities
	// hurry ends when the user asks a second time to stop: a sync is then
	// stopped and not waited for.
	hurry context.Context
	// fail ends the daemon with an error.
	fail context.CancelCauseFunc

	drained sync.Once
}

// drain is done once. A second caller waits for the first.
func (l *lifecycle) drain() {
	l.drained.Do(func() { l.srv.Drain(l.hurry, daemon.DrainTimeout, daemon.StopTimeout) })
}

// requestsTimeout is the part of daemon.CloseTimeout that open requests get. The
// rest is for the server, which saves what they leave.
const requestsTimeout = daemon.CloseTimeout * 2 / 3

// shutdown ends the daemon in a bounded time. updateDone is closed when the
// update loop has ended, which it does with the context that the caller ended.
func (l *lifecycle) shutdown(httpServer *http.Server, updateDone <-chan struct{}) {
	_, _ = fmt.Fprintln(l.logWriter, "Stopping...")
	l.drain()

	closing, cancel := context.WithTimeout(context.Background(), daemon.CloseTimeout)
	defer cancel()
	requests, cancel := context.WithTimeout(closing, requestsTimeout)
	defer cancel()
	if err := httpServer.Shutdown(requests); err != nil {
		_, _ = fmt.Fprintf(l.logWriter, "WARNING: closing requests that did not end: %v\n", err)
		_ = httpServer.Close()
	}
	if !l.srv.CloseWithin(closing) || !background.Wait(closing, updateDone) {
		_, _ = fmt.Fprintf(l.logWriter, "WARNING: exiting although some work did not end within %s\n", daemon.CloseTimeout)
	}
}

// watchStopSignals returns a context that ends with parent or the first signal
// to stop, and one that ends with the second. The third signal ends the process
// as if it were not handled. release undoes it all.
func watchStopSignals(parent context.Context) (stopping, hurry context.Context, release func()) {
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, stopSignals(signal.Ignored(syscall.SIGHUP))...)
	return onStopSignals(parent, signals, func() { signal.Stop(signals) })
}

// stopSignals are the signals that stop the daemon. Scans, fixes and commands
// have sessions of their own, so a closed terminal, which sends SIGHUP, does not
// end them: the daemon has to. Under nohup it stays ignored.
func stopSignals(hangupIgnored bool) []os.Signal {
	signals := []os.Signal{syscall.SIGINT, syscall.SIGTERM}
	if !hangupIgnored {
		signals = append(signals, syscall.SIGHUP)
	}
	return signals
}

func onStopSignals(parent context.Context, signals <-chan os.Signal, reset func()) (stopping, hurry context.Context, release func()) {
	stopping, stop := context.WithCancel(parent)
	hurry, hurryUp := context.WithCancel(context.Background())
	released := make(chan struct{})
	go func() {
		defer reset()
		for _, end := range []context.CancelFunc{stop, hurryUp} {
			select {
			case <-signals:
				end()
			case <-released:
				return
			}
		}
	}()
	return stopping, hurry, sync.OnceFunc(func() {
		close(released)
		stop()
		hurryUp()
	})
}
