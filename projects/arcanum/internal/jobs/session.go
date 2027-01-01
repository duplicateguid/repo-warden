package jobs

import (
	"context"
	"fmt"

	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/jobs/pueue"
)

// Session is what there is to know about the agent session of a KindSession job.
type Session struct {
	// Tool is the agent that runs.
	Tool instructions.Tool `json:"tool"`
	// Kind is what the session was started for, as the request named it.
	Kind string `json:"kind"`
	// ID is the tool's own id of the session, absent if it is not known.
	ID string `json:"id,omitempty"`
}

// sessionJobs is the kind of KindSession. Nothing runs such a job yet, so none
// can be made.
var sessionJobs = kind{
	group:    pueue.GroupAgents,
	parallel: MaxAgents,
	perRepo:  1,
	check:    checkSession,
	run:      runSession,
}

func checkSession(*Record, FindCantrip) error {
	return fmt.Errorf("%w: agent sessions do not run as jobs yet", ErrNotAllowed)
}

func runSession(_ context.Context, run *Run) error {
	return checkSession(run.rec, nil)
}
