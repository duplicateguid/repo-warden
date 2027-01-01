package server

import (
	"context"

	"udit.ca/arcanum/internal/instructions"
)

// jobsEnabled reports whether the user wants work to run in background jobs.
func (s *Server) jobsEnabled() (on bool) {
	s.readConfig(func() { on = s.cfg.Jobs.IsEnabled() })
	return on
}

// setupJobRuntime is what runs background jobs, for the row of pueue in the setup.
func (s *Server) setupJobRuntime() *instructions.JobRuntime {
	return &instructions.JobRuntime{
		Look: func(ctx context.Context) instructions.JobRuntimeState {
			runtime := s.jobs.Runtime(ctx)
			return instructions.JobRuntimeState{
				Installed: runtime.Present,
				Supported: runtime.Supported,
				Running:   runtime.Running,
				Off:       !s.jobsEnabled(),
				Version:   runtime.Version,
				Reason:    runtime.Reason,
			}
		},
		Start: s.jobs.StartRuntime,
	}
}
