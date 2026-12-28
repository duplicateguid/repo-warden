package server

// Close shuts down server resources (terminal sessions, etc.).
func (s *Server) Close() {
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
	// Stop accepting new background work, then wait for in-flight work (e.g.
	// session persistence) to finish so it doesn't write into storage dirs
	// after shutdown.
	s.bgMu.Lock()
	s.bgClosing = true
	s.bgMu.Unlock()
	s.bgWG.Wait()
	// Last, so that events published by the work above are still persisted.
	// Each call drains its subscriber and waits for the handler to return, so
	// nothing writes into the notification store after Close.
	for _, unsubscribe := range s.notifUnsubscribe {
		unsubscribe()
	}
}

// startBG runs fn in a tracked background goroutine. It becomes a no-op once
// Close has begun, so a handler can never call bgWG.Add concurrently with the
// bgWG.Wait in Close (which would be a WaitGroup misuse).
func (s *Server) startBG(fn func()) {
	s.bgMu.Lock()
	if s.bgClosing {
		s.bgMu.Unlock()
		return
	}
	s.bgWG.Add(1)
	s.bgMu.Unlock()
	go func() {
		defer s.bgWG.Done()
		fn()
	}()
}
