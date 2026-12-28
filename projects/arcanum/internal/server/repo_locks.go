package server

import (
	"context"
	"errors"
	"net/http"

	"udit.ca/arcanum/internal/repolock"
)

// whileHeld runs change with the repository at repoPath held. The error is
// repolock.ErrBusy, and change does not run, when it is being changed already.
//
// A request that has to wait its turn gives up when it ends, and change does not
// run then either. Once change runs, it does not end with the request. It is
// repolock.ErrClosed when the server is about to stop.
func (s *Server) whileHeld(r *http.Request, repoPath string, change func(ctx context.Context) error) error {
	release, err := s.locks.Acquire(r.Context(), repoPath)
	if err != nil {
		return err
	}
	defer release()
	return change(s.changeContext())
}

// writeChangeError answers a change to a repository that failed, or that did not
// start because the repository is busy.
func writeChangeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, repolock.ErrBusy):
		status = http.StatusConflict
	case errors.Is(err, repolock.ErrClosed):
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, errorBody(err.Error()))
}
