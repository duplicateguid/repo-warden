package server

import (
	"errors"
	"net/http"
	"path/filepath"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/docserver"
	"udit.ca/arcanum/internal/shellenv"
)

// handleDocsStatus reports the docs server: which repository it serves, where,
// and whether it is starting, running, failed or stopped.
func (s *Server) handleDocsStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.docs.State())
}

// handleStartDocs serves the docs of one repository with `hugo serve`. Only
// one docs server runs at a time, so starting one stops any other.
func (s *Server) handleStartDocs(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	repoPath := s.findRepoByID(id)
	if repoPath == "" {
		writeJSON(w, http.StatusNotFound, errorBody(errRepoNotFound))
		return
	}

	state, err := s.docs.Start(id, filepath.Base(repoPath), repoPath, shellenv.CommandEnv(shellenv.ExpandedPath()))
	if errors.Is(err, docserver.ErrNoDocs) {
		writeJSON(w, http.StatusBadRequest, errorBody(err.Error()))
		return
	}
	// Any other failure is in the state itself, for the card to show.
	writeJSON(w, http.StatusOK, state)
}

// handleStopDocs stops the docs server, if one is running.
func (s *Server) handleStopDocs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.docs.Stop())
}
