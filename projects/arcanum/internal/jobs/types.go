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
	// KindCantrip is one cantrip run in one repository.
	KindCantrip Kind = "cantrip"
	// KindSession is one agent session that the user drives in a terminal.
	KindSession Kind = "session"
	// KindFix is one fix of a repository's vulnerabilities.
	KindFix Kind = "fix"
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
	// StateCancelled was stopped before it finished, after the user asked for
	// that.
	StateCancelled State = "cancelled"
	// StateInterrupted was stopped before it finished although nobody asked for
	// that, as by a logout, or vanished before its runner could say how it ended.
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
	// Session is there for a job of kind "session" only.
	Session *Session `json:"session,omitempty"`
	// Fix is there for a job of kind "fix" only.
	Fix *Fix `json:"fix,omitempty"`
}

// Record is a job as its file holds it: what the API says, and what only the
// process that runs the job needs, which is never sent to a client.
type Record struct {
	// Removing says, to what saves the job, that it is about to be removed.
	Removing bool `json:"-"`
	Job
	// RepoPath is the directory of the repository RepoID names.
	RepoPath string `json:"repoPath,omitempty"`
	// Input is what to run, in the form that the job's kind reads.
	Input json.RawMessage `json:"input,omitempty"`
	// Runner is the process that runs the job, once it does.
	Runner *Process `json:"runner,omitempty"`
	// Groups are the programs that the runner started. Each leads a process
	// group of its own, which can outlive a runner that was killed.
	Groups []Process `json:"groups,omitempty"`
	// CancelAskedAt is when a running job was asked to stop. It then has
	// stopGrace to do so. The daemon saves it before it signals the runner, and
	// without it a job that is stopped counts as interrupted, not cancelled.
	CancelAskedAt time.Time `json:"cancelAskedAt,omitzero"`
	// Saved is set once what is kept of the job elsewhere, such as in the history
	// of commands, has been written.
	Saved bool `json:"saved,omitempty"`
	// Announced is set once the daemon has said that the job ended, so that it
	// does not say it again after a restart.
	Announced bool `json:"announced,omitempty"`
}

// finishedStates are those that a job ends in.
var finishedStates = []State{StateDone, StateFailed, StateCancelled, StateInterrupted}

// stoppedState is the state of a job that was stopped before it finished. It
// has to be asked of the record as it is when the end is written, inside
// Store.Update, so that no request to cancel is missed.
func (r *Record) stoppedState() State {
	if r.CancelAskedAt.IsZero() {
		return StateInterrupted
	}
	return StateCancelled
}

// end records that the job ended in state, along with the steps that ran.
func (r *Record) end(state State, now time.Time) {
	now = now.UTC()
	r.State, r.FinishedAt = state, now
	for i := range r.Steps {
		if r.Steps[i].State == StateRunning {
			r.Steps[i].State, r.Steps[i].FinishedAt = state, now
		}
	}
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
