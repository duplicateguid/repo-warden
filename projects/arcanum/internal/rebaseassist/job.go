package rebaseassist

import (
	"context"
	"slices"
	"time"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/git"
)

// Status is how far the job of a repository has got.
type Status string

const (
	// StatusQueued is a job that waits for the agent of another repository.
	StatusQueued Status = "queued"
	// StatusResolving is a job whose agent is at work.
	StatusResolving Status = "resolving"
	// StatusEnded is a job whose agent exited without an error, or that had
	// none, since no rebase was under way any more. That says nothing of the
	// rebase: KeptRebase.Accept is what looks at it.
	StatusEnded Status = "ended"
	// StatusFailed is a job whose agent could not be run, exited with an error
	// or took longer than it had, or that found another rebase, or a merge or
	// the like, under way.
	StatusFailed Status = "failed"
	// StatusStopped is a job that was cancelled, or that a stop of the process
	// cut off.
	StatusStopped Status = "stopped"
)

// active reports whether the agent of the job has yet to end.
func (s Status) active() bool {
	switch s {
	case StatusQueued, StatusResolving:
		return true
	case StatusEnded, StatusFailed, StatusStopped:
		return false
	}
	return false
}

// Agent names the AI CLI, and the model it should use, for one job.
type Agent struct {
	CLI   agentcli.CLI
	Model string
}

// Job is what is known of the job of a repository. It is a copy: it does not
// change once it has been returned.
type Job struct {
	RepoID string `json:"repoId"`
	Status Status `json:"status"`
	Branch string `json:"branch"`
	// Files are those that were in conflict when the rebase was handed over.
	Files []string `json:"files"`
	// AgentCLI is empty until the agent has started.
	AgentCLI agentcli.CLI `json:"agentCli"`
	Model    string       `json:"model"`
	// Output is the end of what the agent wrote.
	Output []string `json:"output"`
	// Error is why the status is failed or stopped.
	Error     string    `json:"error"`
	StartedAt time.Time `json:"startedAt"`
	// Kept is the rebase, to accept or roll back.
	Kept *git.KeptRebase `json:"-"`
}

// entry is the job of a repository as the Resolver holds it. The Resolver's
// mutex guards it.
type entry struct {
	job    Job
	cancel context.CancelCauseFunc
	// settled is set once the rebase was accepted or rolled back.
	settled bool
	// cutOff marks a job read from disk that has not been handed to Settle.
	cutOff bool
}

// newEntry returns the entry of a job for the kept rebase.
func newEntry(repoID string, kept *git.KeptRebase, status Status, startedAt time.Time) *entry {
	return &entry{job: Job{
		RepoID: repoID, Status: status, Branch: kept.Branch, Kept: kept, StartedAt: startedAt,
		Files: append([]string{}, kept.Files...), Output: []string{},
	}}
}

// snapshot returns a copy of the job that shares no slice with it.
func (e *entry) snapshot() Job {
	job := e.job
	job.Files = slices.Clone(job.Files)
	job.Output = slices.Clone(job.Output)
	return job
}

// appendOutput keeps the last maxOutputLines lines.
func (e *entry) appendOutput(line string) {
	e.job.Output = append(e.job.Output, line)
	if excess := len(e.job.Output) - maxOutputLines; excess > 0 {
		e.job.Output = e.job.Output[excess:]
	}
}

// Cancelled reports whether the user cancelled the job.
func (j Job) Cancelled() bool {
	return j.Status == StatusStopped && j.Error == errCancelled.Error()
}
