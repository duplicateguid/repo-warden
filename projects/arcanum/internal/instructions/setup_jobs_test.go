package instructions

import (
	"context"
	"testing"
)

func TestSetupSaysHowTheJobRuntimeIs(t *testing.T) {
	const version, reason = "4.0.1", "pueue 3.4.1 is too old"
	for _, tt := range []struct {
		name  string
		state JobRuntimeState
		want  SetupRow
	}{
		{"not installed", JobRuntimeState{}, missingRow(pueueName, pueueName, detailNotFound, installPueue)},
		{
			"not supported", JobRuntimeState{Installed: true, Version: "3.4.1", Reason: reason},
			missingRow(pueueName, pueueName, reason, installPueue),
		},
		{
			"switched off", JobRuntimeState{Installed: true, Supported: true, Off: true, Running: true, Version: version},
			presentRow(pueueName, pueueName, "4.0.1, switched off in Settings"),
		},
		{
			"running", JobRuntimeState{Installed: true, Supported: true, Running: true, Version: version},
			presentRow(pueueName, pueueName, "4.0.1, ready"),
		},
		{
			"broken", JobRuntimeState{Installed: true, Supported: true, Version: version, Reason: "no socket"},
			presentRow(pueueName, pueueName, "4.0.1, no socket"),
		},
		// It asks for nothing: the first job starts it.
		{
			"not started", JobRuntimeState{Installed: true, Supported: true, Version: version},
			presentRow(pueueName, pueueName, "4.0.1, starts with the first job"),
		},
		{"no version", JobRuntimeState{Installed: true, Supported: true, Running: true}, presentRow(pueueName, pueueName, "ready")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := SetupOptions{Jobs: &JobRuntime{Look: func(context.Context) JobRuntimeState { return tt.state }}}
			got := opts.pueuePart(t.Context())
			if got.SetupRow != tt.want || got.plan != nil {
				t.Errorf("part = %+v, want %+v without a plan", got, tt.want)
			}
		})
	}
}
