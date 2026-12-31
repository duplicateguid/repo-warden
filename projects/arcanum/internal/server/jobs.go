package server

import (
	"fmt"
	"net/http"
	"os"
	"slices"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/jobs"
	"udit.ca/arcanum/internal/jobs/pueue"
	"udit.ca/arcanum/internal/notification"
)

const (
	// jobNameLength is how much of a job's label its notification has.
	jobNameLength = 50
	metaJobID     = "jobId"
	metaJobState  = "state"
)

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
	if err := s.jobs.Changed(chi.URLParam(r, "id")); err != nil {
		writeJobError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// publishJobEnded says that a background job has ended. A command is reported
// as one that runs under its request is, and not as a job as well.
func (s *Server) publishJobEnded(job jobs.Job) {
	if job.Kind == jobs.KindCommand {
		s.publishCommandJobEnded(job)
		return
	}
	if job.Kind == jobs.KindCantrip {
		s.recordCantripJob(job)
	}
	name := job.Label
	if name == "" {
		name = string(job.Kind)
	}
	notification.PublishIfBus(s.eventBus, notification.New(
		notification.EventJobEnded,
		jobSeverity(job.State),
		fmt.Sprintf("Job %s: %s", job.State, truncateCommand(name, jobNameLength)),
		notification.WithRepoID(job.RepoID),
		notification.WithMetadata(metaJobID, job.ID),
		notification.WithMetadata(metaJobState, string(job.State)),
	))
}

// publishCommandJobEnded says that a command that ran as a job has ended, if it
// ran long enough to be worth saying. The label of its job is the command.
func (s *Server) publishCommandJobEnded(job jobs.Job) {
	// One that never started ran nothing.
	if job.StartedAt.IsZero() {
		return
	}
	duration := job.FinishedAt.Sub(job.StartedAt)
	if duration < longCommandThreshold {
		return
	}
	exitCode := exitCodeStopped
	if job.ExitCode != nil {
		exitCode = *job.ExitCode
	}
	s.emitCommandCompleteEvent(job.Label, job.RepoID, exitCode, duration)
}

// jobSeverity is how serious the end of a job is.
func jobSeverity(state jobs.State) notification.Severity {
	switch state {
	case jobs.StateDone:
		return notification.SeveritySuccess
	case jobs.StateFailed:
		return notification.SeverityError
	case jobs.StateInterrupted:
		return notification.SeverityWarning
	case jobs.StateCancelled, jobs.StateQueued, jobs.StateRunning:
		// The user asked for a cancel; the others are not ends.
	}
	return notification.SeverityInfo
}
