package server

import (
	"context"
	"errors"
	"net/http"

	"udit.ca/arcanum/internal/repolock"
)

// whileHeld runs change with the repository at repoPath held. The error is
// repolock.ErrBusy, and change does not run, when it is being changed already.
func (s *Server) whileHeld(ctx context.Context, repoPath string, change func() error) error {
	release, err := s.locks.Acquire(ctx, repoPath)
	if err != nil {
		return err
	}
	defer release()
	return change()
}

// writeChangeError answers a change to a repository that failed, or that did not
// start because the repository is busy.
func writeChangeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, repolock.ErrBusy) {
		status = http.StatusConflict
	}
	writeJSON(w, status, errorBody(err.Error()))
}
