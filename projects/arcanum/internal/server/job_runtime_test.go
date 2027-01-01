package server

import (
	"testing"

	"udit.ca/arcanum/internal/instructions"
	"udit.ca/arcanum/internal/jobs"
)

func TestSetupSaysWhatRunsJobs(t *testing.T) {
	a := newJobsAPI(t)
	off := false
	for name, tt := range map[string]struct {
		enabled *bool
		broken  bool
		want    instructions.JobRuntimeState
	}{
		"runs": {want: instructions.JobRuntimeState{Installed: true, Supported: true, Running: true, Version: "4.0.5"}},
		"does not run": {
			broken: true, want: instructions.JobRuntimeState{Installed: true, Supported: true, Version: "4.0.5"},
		},
		"switched off": {
			enabled: &off,
			want: instructions.JobRuntimeState{
				Installed: true, Supported: true, Running: true, Off: true, Version: "4.0.5", Reason: jobs.ErrSwitchedOff.Error(),
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			a.cfg.Jobs.Enabled, a.queue.broken = tt.enabled, tt.broken
			if got := a.setupJobRuntime().Look(t.Context()); got != tt.want {
				t.Errorf("state = %+v, want %+v", got, tt.want)
			}
		})
	}
}
