package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/safepath"
)

const (
	routeJobs = "/jobs"
	routeJob  = routeJobs + "/{id}"

	errJobNotFound    = "job not found"
	errBadOutputStart = "from must be an offset within the job's output"

	// The events of a job's output stream.
	sseOutput = "output"
	sseDone   = "done"
	sseError  = "error"

	// sseHeartbeat is a comment, which a client passes over. It shows that a
	// quiet stream is still there.
	sseHeartbeat = ": heartbeat\n\n"
)

var (
	// jobOutputPoll is how often a job is looked at for more output, and
	// jobHeartbeat how long its stream may be quiet. They are variables only
	// for tests.
	jobOutputPoll = 250 * time.Millisecond
	jobHeartbeat  = 15 * time.Second
)

// handleListJobs sends the jobs that are unfinished and those that ended
// recently, newest first: all of them, or those of the repository whose id is
// in ?repo=.
func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	list, err := s.jobs.List(r.URL.Query().Get("repo"))
	if err != nil {
		writeJobError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, jobs.ListResponse{Jobs: list})
}

func (s *Server) handleJobRuntime(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.jobs.Runtime(r.Context()))
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	s.writeJob(w, chi.URLParam(r, "id"))
}

func (s *Server) writeJob(w http.ResponseWriter, id string) {
	job, err := s.jobs.Get(id)
	if err != nil {
		writeJobError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

// handleCancelJob ends a job and answers with it as it ended.
func (s *Server) handleCancelJob(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	// Not under the request: a cancel that is given up after it was recorded
	// leaves the job without its signal.
	if err := s.jobs.Cancel(s.changeContext(), id); err != nil {
		writeJobError(w, err)
		return
	}
	s.writeJob(w, id)
}

// handleDeleteJob dismisses a job that has ended, with its output.
func (s *Server) handleDeleteJob(w http.ResponseWriter, r *http.Request) {
	if err := s.jobs.Delete(s.changeContext(), chi.URLParam(r, "id")); err != nil {
		writeJobError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeJobError answers with the status that fits an error about a job. An id
// that cannot be one is that of no job.
func writeJobError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, jobs.ErrNotFound), errors.Is(err, safepath.ErrInvalidName):
		writeJSON(w, http.StatusNotFound, errorBody(errJobNotFound))
	case errors.Is(err, jobs.ErrFinished):
		writeJSON(w, http.StatusConflict, errorBody(jobs.ErrFinished.Error()))
	case errors.Is(err, jobs.ErrUnfinished):
		writeJSON(w, http.StatusConflict, errorBody(jobs.ErrUnfinished.Error()))
	case errors.Is(err, pueue.ErrBadOffset):
		writeJSON(w, http.StatusBadRequest, errorBody(errBadOutputStart))
	default:
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
	}
}

// handleJobOutput streams what a job prints, from the byte offset in ?from=,
// until the job ends or the request does.
func (s *Server) handleJobOutput(w http.ResponseWriter, r *http.Request) {
	from, ok := outputStart(r.URL.Query().Get("from"))
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorBody(errBadOutputStart))
		return
	}
	output, err := s.jobs.Output(r.Context(), chi.URLParam(r, "id"), from)
	if err != nil {
		writeJobError(w, err)
		return
	}
	defer output.Close()
	flusher, ok := setupCommandSSE(w)
	if !ok {
		return
	}
	// The headers go now: a job may be quiet, or wait, for long.
	flusher.Flush()
	streamJobOutput(r.Context(), w, flusher, output, jobEvents{
		output: func(line jobs.OutputLine) any { return line },
		done:   func(job *jobs.Job) any { return job },
	})
}

// outputStart reads ?from=, zero if it is not there.
func outputStart(value string) (int64, bool) {
	if value == "" {
		return 0, true
	}
	from, err := strconv.ParseInt(value, 10, 64)
	return from, err == nil && from >= 0
}

// jobOutput is what streamJobOutput reads: see jobs.Output.
type jobOutput interface {
	Read(ctx context.Context) ([]jobs.OutputLine, *jobs.Job, error)
}

// jobEvents makes the data of the events of an output stream.
type jobEvents struct {
	output func(jobs.OutputLine) any
	done   func(*jobs.Job) any
}

// streamJobOutput sends an event for each line of output, and one when the job
// has ended. It runs in the handler's goroutine and returns when ctx ends: with
// a client that leaves, and with the server, in which case the stream has no
// last event and the client can go on from the last offset it has.
func streamJobOutput(ctx context.Context, w http.ResponseWriter, flusher http.Flusher, output jobOutput, events jobEvents) {
	ticker := time.NewTicker(jobOutputPoll)
	defer ticker.Stop()
	sent := time.Now()
	for ctx.Err() == nil {
		lines, ended, err := output.Read(ctx)
		for _, line := range lines {
			writeSSEEvent(w, sseOutput, events.output(line))
		}
		switch {
		case err != nil && ctx.Err() != nil:
			return // whatever failed with it, the job goes on
		case err != nil:
			sendSSEEvent(w, flusher, sseError, map[string]string{jsonKeyMessage: err.Error()})
			return
		case ended != nil:
			sendSSEEvent(w, flusher, sseDone, events.done(ended))
			return
		case len(lines) > 0:
			flusher.Flush()
			sent = time.Now()
			continue // there may be more already
		case time.Since(sent) >= jobHeartbeat:
			_, _ = fmt.Fprint(w, sseHeartbeat)
			flusher.Flush()
			sent = time.Now()
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}
