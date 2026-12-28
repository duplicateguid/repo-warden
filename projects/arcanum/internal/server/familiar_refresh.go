package server

// A manual refresh of the familiars: what the watcher and the listing goroutine
// do on their own, done now.

import (
	"context"
	"net/http"
	"sync"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/parallel"
)

// refreshRun is one refresh under way. err is set before done is closed.
type refreshRun struct {
	done chan struct{}
	err  error
}

// refreshGate lets only one refresh run at a time.
type refreshGate struct {
	mu      sync.Mutex
	running *refreshRun
}

// join returns the run under way, starting one when there is none. leader is
// true for the caller that started it, who must call finish.
func (g *refreshGate) join() (run *refreshRun, leader bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running != nil {
		return g.running, false
	}
	g.running = &refreshRun{done: make(chan struct{})}
	return g.running, true
}

// finish ends run with err, releasing those who joined it.
func (g *refreshGate) finish(run *refreshRun, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.running = nil
	run.err = err
	close(run.done)
}

// do calls fn, or waits for the call already under way and returns its error.
func (g *refreshGate) do(fn func() error) (err error) {
	run, leader := g.join()
	if !leader {
		<-run.done
		return run.err
	}
	// Deferred, so that a panic in fn does not leave the gate shut.
	defer func() { g.finish(run, err) }()
	return fn()
}

// refreshFamiliars lists the worktrees of every tracked repository, reads the
// session registry and announces the result. The error is that of the registry;
// a repository that cannot be listed is logged and keeps its last read.
func (s *Server) refreshFamiliars(ctx context.Context) error {
	parallel.Map(s.RepoPaths(), func(_ int, repoPath string) struct{} {
		s.loadAndLog(ctx, repoPath)
		return struct{}{}
	})
	s.reloadLineage()
	// After the listing, so that the poll sees the new worktrees.
	err := s.familiars.watcher.Load().Poll()
	s.publishFamiliarChanged()
	return err
}

// handleRefreshFamiliars refreshes the familiars now, without fetching.
func (s *Server) handleRefreshFamiliars(w http.ResponseWriter, r *http.Request) {
	s.reloadConfigIfChanged()
	if !s.familiarsEnabled() {
		writeJSON(w, http.StatusNotFound, errorBody(errFamiliarsOff))
		return
	}
	// Requests that join this refresh wait for it, so it does not end with the
	// one that started it.
	ctx := context.WithoutCancel(r.Context())
	if err := s.familiars.refresh.do(func() error { return s.refreshFamiliars(ctx) }); err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(errReadSessions+err.Error()))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// stampReadTimes says in resp how old what it was joined from is.
func (s *Server) stampReadTimes(paths []string, resp *familiar.ListResponse) {
	if at, ok := s.familiars.watcher.Load().CheckedAt(); ok {
		resp.SessionsCheckedAt = &at
	}
	if at, ok := s.familiars.cache.OldestRead(paths); ok {
		resp.WorktreesReadAt = &at
	}
}
