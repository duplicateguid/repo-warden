package server

import (
	"errors"
	"net/http"
	"os"
	"slices"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/safepath"
)

const errJobNotFound = "job not found"

// defaultJobQueue is Arcanum's own pueue, whose tasks run this program.
func defaultJobQueue() jobs.Queue {
	// Without a path no job can be added, which says why.
	path, _ := os.Executable()
	return pueue.New(path)
}

// WatchJobs looks after the background jobs until the server is stopped, those
// that an earlier daemon started included. The jobs go on after that. Call it
// once, from the daemon that has the port.
func (s *Server) WatchJobs() { s.startBG(s.jobs.Watch) }

// tracksRepo reports whether the repository at path is in the configuration.
func (s *Server) tracksRepo(path string) bool { return slices.Contains(s.RepoPaths(), path) }

// handleJobChanged is for the process that runs a job, to say that it has
// changed the job's record. The request carries nothing else: the record is read
// from its file.
func (s *Server) handleJobChanged(w http.ResponseWriter, r *http.Request) {
	err := s.jobs.Changed(chi.URLParam(r, "id"))
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, jobs.ErrNotFound), errors.Is(err, safepath.ErrInvalidName):
		writeJSON(w, http.StatusNotFound, errorBody(errJobNotFound))
	default:
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
	}
}
