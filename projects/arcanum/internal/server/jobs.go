package server

import (
	"fmt"
	"net/http"
	"os"
	"slices"
	"time"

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

// jobEndEvent is the event that the end of a job raises, or empty for none. A
// job that was cancelled raises none: the user asked for that. A command and a
// cantrip that ran long are worth saying, and a cantrip also when it did not
// succeed. A fix has events of its own, and a job of any other kind is always
// worth saying.
func jobEndEvent(kind jobs.Kind, state jobs.State, ran time.Duration) notification.EventType {
	if state == jobs.StateCancelled {
		return ""
	}
	long := ran >= longCommandThreshold
	switch kind {
	case jobs.KindCommand:
		if !long {
			return ""
		}
		return notification.EventCommandComplete
	case jobs.KindCantrip:
		if state == jobs.StateDone && !long {
			return ""
		}
	case jobs.KindSession:
		// Said however it ended.
	case jobs.KindFix:
		if state == jobs.StateDone {
			return notification.EventSecurityFixComplete
		}
		return notification.EventSecurityFixFailed
	}
	return notification.EventJobEnded
}

// jobRanFor is how long a job ran, zero for one that never started.
func jobRanFor(job jobs.Job) time.Duration {
	if job.StartedAt.IsZero() {
		return 0
	}
	return job.FinishedAt.Sub(job.StartedAt)
}

// publishJobEnded says that a background job has ended, if that is worth saying:
// see jobEndEvent.
func (s *Server) publishJobEnded(job jobs.Job) {
	if job.Kind == jobs.KindCantrip {
		s.recordCantripJob(job)
	}
	if job.Kind == jobs.KindSession {
		// The agent may have changed them.
		s.requestInstructions(s.RepoPaths())
	}
	ran := jobRanFor(job)
	switch event := jobEndEvent(job.Kind, job.State, ran); event {
	case notification.EventCommandComplete:
		// The label of a command job is the command.
		s.emitCommandCompleteEvent(job.Label, job.RepoID, jobExitCode(&job), ran)
	case notification.EventSecurityFixComplete, notification.EventSecurityFixFailed:
		s.publishFixEnded(job)
	case notification.EventJobEnded:
		s.publishJobEndedEvent(job)
	}
}

func (s *Server) publishJobEndedEvent(job jobs.Job) {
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
		// A cancel raises nothing, and the others are not ends.
	}
	return notification.SeverityInfo
}
