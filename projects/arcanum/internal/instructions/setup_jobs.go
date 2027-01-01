package instructions

import (
	"context"
	"strings"
)

// JobRuntime is the pueue that Arcanum runs background jobs in, as the setup
// needs it. This package cannot import the one that runs it.
type JobRuntime struct {
	// Look says how it is, and starts nothing.
	Look func(ctx context.Context) JobRuntimeState
	// Start has Arcanum's own pueued running.
	Start func(ctx context.Context) error
}

// JobRuntimeState is how the job runtime is.
type JobRuntimeState struct {
	// Installed says that pueue and pueued are there, and Supported that Arcanum
	// can use them.
	Installed, Supported bool
	// Running says that Arcanum's own pueued answers.
	Running bool
	// Off says that the user has switched jobs off.
	Off     bool
	Version string
	// Reason is why jobs cannot be run, if that is known.
	Reason string
}

const (
	pueueName = "pueue"

	detailReady      = "ready"
	detailNotRunning = "not running"
	detailSwitched   = "switched off in Settings"
)

// pueuePart reports on the job runtime. Arcanum does not install pueue, which
// comes from the network, but starts its own pueued when that does not run.
func (o SetupOptions) pueuePart(ctx context.Context) setupPart {
	if o.Jobs == nil {
		return setupPart{SetupRow: o.toolRow(ctx, pueueName, pueueName, installPueue)}
	}
	state := o.Jobs.Look(ctx)
	present := func(detail string) setupPart {
		return presentPart(pueueName, pueueName, strings.TrimPrefix(state.Version+", "+detail, ", "))
	}
	switch {
	case !state.Installed:
		return missingPart(pueueName, pueueName, detailNotFound, installPueue, nil)
	case !state.Supported:
		return missingPart(pueueName, pueueName, state.Reason, installPueue, nil)
	case state.Off:
		return present(detailSwitched)
	case state.Running:
		return present(detailReady)
	}
	detail := detailNotRunning
	if state.Reason != "" {
		detail += ": " + state.Reason
	}
	part := present(detail)
	part.Installable = true
	part.plan = &setupPlan{start: o.Jobs.Start}
	return part
}
