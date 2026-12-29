package cmd

import (
	"context"
	"errors"
	"testing"

	"udit.ca/arcanum/internal/updater"
)

func TestRunUpdate(t *testing.T) {
	const (
		target = "1.2.4"
		latest = ""
	)
	failure := errors.New("boom")

	testCases := []struct {
		name         string
		target       string
		updateErr    error
		wantErr      error
		wantRestarts int
	}{
		{name: "version installed once", target: target, updateErr: updater.ErrUpdateApplied},
		{name: "version already installed", target: target, updateErr: updater.ErrAlreadyInstalled},
		{name: "version skipped", target: target},
		{name: "version fails", target: target, updateErr: failure, wantErr: failure},
		{name: "latest installed", target: latest, updateErr: updater.ErrUpdateApplied, wantRestarts: 1},
		{name: "latest already installed", target: latest},
		{name: "latest fails", target: latest, updateErr: failure, wantErr: failure},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			originalForce, originalForceVersion, originalRestart := forceUpdate, forceUpdateToVersion, restartCLI
			t.Cleanup(func() {
				forceUpdate, forceUpdateToVersion, restartCLI = originalForce, originalForceVersion, originalRestart
			})

			restarts := 0
			restartCLI = func() { restarts++ }
			forceUpdate = func(context.Context, string) (string, error) { return target, testCase.updateErr }
			forceUpdateToVersion = func(_ context.Context, _, _ string) (string, error) { return target, testCase.updateErr }

			if err := runUpdate(t.Context(), testCase.target); !errors.Is(err, testCase.wantErr) {
				t.Fatalf("runUpdate(%q) error = %v, want %v", testCase.target, err, testCase.wantErr)
			}
			if restarts != testCase.wantRestarts {
				t.Fatalf("restarts = %d, want %d", restarts, testCase.wantRestarts)
			}
		})
	}
}
