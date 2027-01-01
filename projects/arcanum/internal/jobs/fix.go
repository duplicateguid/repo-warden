package jobs

import (
	"context"
	"fmt"

	"udit.ca/arcanum/internal/jobs/pueue"
)

// Fix is what there is to know about the vulnerability fix of a KindFix job.
type Fix struct {
	// Step is the number of the step the fix is at, or ended in, as the security
	// page counts them. It is 0 before the first.
	Step int `json:"step"`
	// PRURL is the address of the pull request, absent until there is one.
	PRURL string `json:"prUrl,omitempty"`
}

// fixJobs is the kind of KindFix. Nothing runs such a job yet, so none can be
// made.
var fixJobs = kind{
	group:    pueue.GroupAgents,
	parallel: MaxAgents,
	perRepo:  1,
	check:    checkFix,
	run:      runFix,
}

func checkFix(*Record, FindCantrip) error {
	return fmt.Errorf("%w: vulnerability fixes do not run as jobs yet", ErrNotAllowed)
}

func runFix(_ context.Context, run *Run) error {
	return checkFix(run.rec, nil)
}
