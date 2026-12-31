package jobs

import (
	"encoding/json"
	"slices"
	"time"
)

// Kind says what a job does, and so which code runs it.
type Kind string

const (
	// KindCommand is one command run in a repository.
	KindCommand Kind = "command"
)

// State is where a job, or one of its steps, is in its life.
type State string

const (
	// StateQueued is made and not started yet.
	StateQueued State = "queued"
	// StateRunning has been started by its runner.
	StateRunning State = "running"
	// StateDone ended with success.
	StateDone State = "done"
	// StateFailed ended with an error.
	StateFailed State = "failed"
	// StateCancelled was stopped by the user.
	StateCancelled State = "cancelled"
	// StateInterrupted vanished before its runner could say how it ended.
	StateInterrupted State = "interrupted"
)

// Finished reports whether the state is one that a job ends in.
func (s State) Finished() bool {
	switch s {
	case StateDone, StateFailed, StateCancelled, StateInterrupted:
		return true
	case StateQueued, StateRunning:
		return false
	}
	// A state this build does not know: a job is only pruned or dismissed when
	// it is known to have ended.
	return false
}

// Step is one part of a job, in the order in which the parts run.
type Step struct {
	Name       string    `json:"name"`
	State      State     `json:"state"`
	StartedAt  time.Time `json:"startedAt,omitzero"`
	FinishedAt time.Time `json:"finishedAt,omitzero"`
}

// Job is what the API says about one job.
type Job struct {
	// ID is made by Store.Create and says nothing about the job.
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	// RepoID is the repository the job works on, empty for a job without one.
	RepoID string `json:"repoId,omitempty"`
	Label  string `json:"label"`
	State  State  `json:"state"`
	// Steps is empty, never null, for a job with no parts.
	Steps      []Step    `json:"steps"`
	CreatedAt  time.Time `json:"createdAt"`
	StartedAt  time.Time `json:"startedAt,omitzero"`
	FinishedAt time.Time `json:"finishedAt,omitzero"`
	// TaskID is the job's task in pueue, absent until the task is added. Zero is
	// a task id.
	TaskID *int `json:"taskId,omitempty"`
	// ExitCode is that of the job's program, absent if it did not exit.
	ExitCode *int `json:"exitCode,omitempty"`
}

// Record is a job as its file holds it: what the API says, and what only the
// process that runs the job needs, which is never sent to a client.
type Record struct {
	Job
	// RepoPath is the directory of the repository RepoID names.
	RepoPath string `json:"repoPath,omitempty"`
	// Input is what to run, in the form that the job's kind reads.
	Input json.RawMessage `json:"input,omitempty"`
}

// ListResponse is the answer to a request for jobs.
type ListResponse struct {
	// Jobs is newest first, and empty rather than null.
	Jobs []Job `json:"jobs"`
}

// Filter picks jobs. A field left empty picks every job.
type Filter struct {
	States []State
	RepoID string
}

func (f Filter) matches(job Job) bool {
	if len(f.States) > 0 && !slices.Contains(f.States, job.State) {
		return false
	}
	return f.RepoID == "" || f.RepoID == job.RepoID
}
