package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"udit.ca/arcanum/internal/background"
)

// errStopping is why what still ran when the server was stopped has ended.
var errStopping = errors.New("Arcanum is stopping or restarting")

// BaseContext is for http.Server: every request ends when the server is stopped.
func (s *Server) BaseContext(net.Listener) context.Context { return s.workContext() }

// workContext ends when the server is stopped, and with nothing else.
func (s *Server) workContext() context.Context {
	if s.work == nil { // a Server that a test made without newServer
		return context.Background()
	}
	return s.work.Context()
}

// refuseWhileDraining answers a request that would change something with 503
// once the server is about to stop. What only reads goes on until it does.
func (s *Server) refuseWhileDraining(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
		if !reads && s.draining.Load() {
			writeJSON(w, http.StatusServiceUnavailable, errorBody(errStopping.Error()))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Drain prepares the server for the end of the process. It takes no more
// changes, stops the rebase agents and waits up to grace for their rebases to be
// rolled back, and gives the changes to repositories that are under way, such as
// a sync, until patience is over or hurry ends to finish, which is counted from
// the start of Drain. Then it stops everything that still runs. Last, it waits up to grace for those changes, the scheduler,
// scans and fixes to have ended, which for a sync includes taking back a rebase,
// and reports whether they did.
//
// Requests, the commands they run and other background work are stopped too, but
// not waited for: http.Server.Shutdown and Close do that. The server still answers
// requests that need no more than its own memory; Close is the end of it.
func (s *Server) Drain(hurry context.Context, patience, grace time.Duration) bool {
	s.draining.Store(true)
	// From here, so that the wait for the rollbacks does not add to the time that
	// the daemon has to stop.
	finishing, cancel := context.WithTimeout(hurry, patience)
	defer cancel()
	// Before the locks close, since a rollback holds its repository.
	s.stopRebaseAgents(grace)
	unheld := s.locks.Close()
	if !background.Wait(expired, unheld) {
		s.logf("Waiting up to %s for a running sync to finish\n", patience)
		if !background.Wait(finishing, unheld) {
			s.logf("Stopping the sync that is still running\n")
		}
	}

	ended := append(s.stop(), unheld)
	stopping, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if !background.Wait(stopping, ended...) {
		s.logf("WARNING: some work did not end within %s of being stopped\n", grace)
		return false
	}
	return true
}

// expired is a context that has ended, for a Wait that only looks.
var expired = func() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}()

// stop ends what runs, and returns the channels that are closed once the
// scheduler, the scans, the fixes and the rebase agents have ended. Close waits
// for the rest.
func (s *Server) stop() []<-chan struct{} {
	s.work.Stop(errStopping)
	ended := []<-chan struct{}{s.securityScanner.Stop(), s.securityFixer.Stop()}
	if s.assist.resolver != nil {
		ended = append(ended, s.assist.resolver.Stop())
	}
	if s.scheduler != nil {
		ended = append(ended, s.scheduler.Stop())
	}
	return ended
}

// CloseWithin is Close for a caller that cannot wait for longer than ctx. It
// reports whether Close was done by then.
func (s *Server) CloseWithin(ctx context.Context) bool {
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		s.Close()
	}()
	return background.Wait(ctx, closed)
}

// Close stops what still runs, waits for it to end, and shuts down the server's
// resources (terminal sessions, etc.). Only the first call does anything; others
// wait for it.
func (s *Server) Close() { s.closeOnce.Do(s.close) }

func (s *Server) close() {
	ended := s.stop()
	s.stopFamiliarWatcher()
	if s.terminals != nil {
		s.terminals.CloseAll()
	}
	if s.docs != nil {
		s.docs.Stop()
	}
	if s.notifDigester != nil {
		s.notifDigester.Stop()
	}
	if s.notifHub != nil {
		s.notifHub.Stop()
	}
	// Refuse new background work, then wait for what runs (e.g. session
	// persistence), so that it doesn't write into storage dirs after shutdown.
	background.Wait(context.Background(), append(ended, s.work.Close())...)
	// Last, so that events published by the work above are still persisted.
	// Each call drains its subscriber and waits for the handler to return, so
	// nothing writes into the notification store after Close.
	for _, unsubscribe := range s.notifUnsubscribe {
		unsubscribe()
	}
}

// startBG runs fn in a background goroutine that Close waits for, and reports
// whether it does: once Close has begun, nothing is started. ctx ends when the
// server is stopped, which can be before fn runs.
func (s *Server) startBG(fn func(ctx context.Context)) bool {
	return s.work.Go(fn)
}
