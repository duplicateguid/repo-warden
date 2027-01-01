package pass

import (
	"context"
	"errors"
	"slices"
	"time"

	"udit.ca/arcanum/internal/instructions"
)

// Kind is what a pass does.
type Kind string

// KindTighten makes the text of one file shorter and keeps its rules.
const KindTighten Kind = "tighten"

// Status is how far a pass has come.
type Status string

// The statuses of a pass.
const (
	StatusRunning Status = "running"
	// StatusSucceeded made a proposal.
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	// StatusStopped was cancelled, or cut off when Arcanum stopped.
	StatusStopped Status = "stopped"
)

var (
	// ErrKind reports a kind of pass that there is not.
	ErrKind = errors.New("unknown kind of pass")
	// ErrNotOffered reports a file that no pass is made on.
	ErrNotOffered = errors.New("no pass can be made on this file")
	// ErrBusy reports that another pass is running.
	ErrBusy = errors.New("another pass is running")
	// ErrNoCLI reports that no agent is installed.
	ErrNoCLI = errors.New("neither the Claude nor the Copilot CLI was found")
	// ErrStopping reports that Arcanum is about to end.
	ErrStopping = errors.New("Arcanum is stopping or restarting")

	errCancelled = errors.New("cancelled")
)

// Pass is one run of an agent. It is a copy: it does not change once returned.
type Pass struct {
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	// FileID is the file it works on, and RepoID the repository of that, or empty
	// for one of the user's own.
	FileID string `json:"fileId"`
	RepoID string `json:"repoId"`
	// Tool is the agent that runs.
	Tool      instructions.Tool `json:"tool"`
	Status    Status            `json:"status"`
	StartedAt time.Time         `json:"startedAt"`
	// Output is the end of what the agent wrote, which for most is nothing until
	// it is done.
	Output []string `json:"output"`
	// Error says why the status is failed or stopped, and is empty otherwise.
	Error string `json:"error"`
	// ProposalID is the proposal it made, once it has succeeded.
	ProposalID string `json:"proposalId"`
}

// The most of an agent's output that is kept to be shown.
const (
	maxOutputLines = 200
	maxOutputBytes = 64 << 10
	maxOutputLine  = 4 << 10
)

// job is a Pass as the Runner holds it, whose mutex guards it.
type job struct {
	pass        Pass
	outputBytes int
	// stop ends with the job's context, which cancel ends.
	stop   context.Context
	cancel context.CancelCauseFunc
}

func (j *job) snapshot() Pass {
	p := j.pass
	p.Output = slices.Clone(p.Output)
	return p
}

// appendOutput keeps the end of the output.
func (j *job) appendOutput(line string) {
	j.pass.Output = append(j.pass.Output, line)
	j.outputBytes += len(line)
	for len(j.pass.Output) > maxOutputLines || j.outputBytes > maxOutputBytes {
		j.outputBytes -= len(j.pass.Output[0])
		j.pass.Output = j.pass.Output[1:]
	}
}
